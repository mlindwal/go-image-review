package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/mlindwal/go-image-review/internal/library"
	"github.com/mlindwal/go-image-review/internal/llm"
	"github.com/mlindwal/go-image-review/internal/photo"
)

// The AI review asks a vision model running on the user's own machine (via
// Ollama, LM Studio or similar) for a first pass over the photos the user
// hasn't decided on yet. Its picks, rejects and ratings are applied but
// flagged as the AI's until the user confirms or changes them.

const (
	prefAIURL      = "aiServerURL"
	prefAIModel    = "aiModel"
	prefAIGuidance = "aiGuidance"

	aiPhotoTimeout = 5 * time.Minute // generous: the first request also loads the model
	aiMaxStreak    = 3               // consecutive model failures before giving up
)

// aiRun is an AI review in progress. Its counters are only touched on the UI
// goroutine.
type aiRun struct {
	cancel context.CancelFunc
	lib    *library.Library
	total  int
	done   int
	picks  int
	reject int
	failed int
}

// aiTargets are the photos the AI may review: those the user hasn't marked or
// rated, skipping ones the AI has seen before unless redo is set.
func (r *reviewer) aiTargets(redo bool) []*library.Photo {
	if r.lib == nil {
		return nil
	}
	var out []*library.Photo
	for _, p := range r.lib.Photos {
		if !p.Decided() && (p.AI == nil || redo) {
			out = append(out, p)
		}
	}
	return out
}

func (r *reviewer) aiButtonTapped() {
	if r.ai != nil {
		r.stopAIReview()
		return
	}
	r.showAIDialog()
}

func (r *reviewer) updateAIButton() {
	if r.aiBtn == nil {
		return
	}
	if r.ai == nil {
		r.aiBtn.SetText("AI review")
		r.aiBtn.SetIcon(tinted(iconSparkle, theme.ColorNamePrimary))
	} else {
		r.aiBtn.SetText(fmt.Sprintf("Stop AI  %d/%d", r.ai.done, r.ai.total))
		r.aiBtn.SetIcon(theme.MediaStopIcon())
	}
	r.toolbar.Refresh() // the label changed width
}

// showAIDialog sets up and starts a review: server, model, the
// photographer's notes, and which photos to include.
func (r *reviewer) showAIDialog() {
	if r.lib == nil {
		return
	}
	prefs := fyne.CurrentApp().Preferences()

	server := widget.NewEntry()
	server.SetText(prefs.StringWithFallback(prefAIURL, llm.DefaultURL))
	model := widget.NewSelectEntry(nil)
	model.SetPlaceHolder("A vision model, e.g. gemma3:12b or qwen2.5vl:7b")
	model.SetText(prefs.String(prefAIModel))
	status := widget.NewLabel("")
	status.Wrapping = fyne.TextWrapWord
	status.Importance = widget.LowImportance

	guidance := widget.NewMultiLineEntry()
	guidance.SetPlaceHolder("Optional: what matters for this shoot, e.g. “wedding: prefer open eyes and natural smiles”")
	guidance.SetText(prefs.String(prefAIGuidance))
	guidance.Wrapping = fyne.TextWrapWord
	guidance.SetMinRowsVisible(3)

	seen := 0 // photos the AI could redo
	for _, p := range r.lib.Photos {
		if !p.Decided() && p.AI != nil {
			seen++
		}
	}
	decided := 0
	for _, p := range r.lib.Photos {
		if p.Decided() {
			decided++
		}
	}
	var update func()
	redo := widget.NewCheck(fmt.Sprintf("Also redo the %d photo%s the AI has reviewed before", seen, plural(seen)),
		func(bool) { update() })
	if seen == 0 {
		redo.Hide()
	}
	note := "The model rates each photo 1–5 and picks it to keep or rejects it. " +
		"Its decisions are marked AI until you confirm or change them, and nothing is moved."
	if decided > 0 {
		verb := "are"
		if decided == 1 {
			verb = "is"
		}
		note += fmt.Sprintf(" The %d photo%s you've marked or rated yourself %s left alone.",
			decided, plural(decided), verb)
	}
	scope := widget.NewLabel(note)
	scope.Wrapping = fyne.TextWrapWord

	var d *dialog.CustomDialog
	start := widget.NewButtonWithIcon("", tinted(iconSparkle, theme.ColorNameForegroundOnPrimary), nil)
	start.Importance = widget.HighImportance
	update = func() {
		n := len(r.aiTargets(redo.Checked))
		start.SetText(fmt.Sprintf("Review %d photo%s", n, plural(n)))
		if n == 0 || strings.TrimSpace(model.Text) == "" || strings.TrimSpace(server.Text) == "" {
			start.Disable()
		} else {
			start.Enable()
		}
	}
	model.OnChanged = func(string) { update() }
	server.OnChanged = func(string) { update() }

	// Ask the server which models it has, so the user can pick from a list.
	fetches := 0
	fetch := func() {
		fetches++
		gen, url := fetches, strings.TrimSpace(server.Text)
		status.SetText("Looking for models…")
		status.Importance = widget.LowImportance
		go func() {
			models, err := (&llm.Client{BaseURL: url}).Models(context.Background())
			fyne.Do(func() {
				if gen != fetches {
					return
				}
				switch {
				case err != nil:
					status.Importance = widget.DangerImportance
					status.SetText(err.Error())
				case len(models) == 0:
					status.SetText("The server has no models yet. Download a vision model first, e.g. ollama pull gemma3")
				default:
					model.SetOptions(models)
					if model.Text == "" {
						model.SetText(llm.GuessVisionModel(models))
					}
					status.SetText(fmt.Sprintf("%d model%s on this server. Choose one that can see images.",
						len(models), plural(len(models))))
				}
				update()
			})
		}()
	}
	server.OnSubmitted = func(string) { fetch() }
	refresh := widget.NewButtonWithIcon("", theme.ViewRefreshIcon(), fetch)
	refresh.Importance = widget.LowImportance

	start.OnTapped = func() {
		c := &llm.Client{
			BaseURL:  strings.TrimSpace(server.Text),
			Model:    strings.TrimSpace(model.Text),
			Guidance: strings.TrimSpace(guidance.Text),
		}
		prefs.SetString(prefAIURL, c.BaseURL)
		prefs.SetString(prefAIModel, c.Model)
		prefs.SetString(prefAIGuidance, c.Guidance)
		targets := r.aiTargets(redo.Checked)
		d.Hide()
		r.startAIReview(c, targets)
	}

	label := func(s string) fyne.CanvasObject {
		return container.New(layout.NewCustomPaddedLayout(8, 0, 0, 0), text(s, colMuted, 11, true))
	}
	hint := text("Ollama: "+llm.DefaultURL+"   ·   LM Studio: http://localhost:1234/v1", colMuted, 11, false)
	width := canvas.NewRectangle(color.Transparent)
	width.SetMinSize(fyne.NewSize(540, 0))
	form := container.NewVBox(
		width,
		label("SERVER"), container.NewBorder(nil, nil, nil, refresh, server), hint,
		label("MODEL"), model, status,
		label("NOTES FOR THIS SHOOT"), guidance,
		widget.NewSeparator(), scope, redo,
	)

	buttons := []fyne.CanvasObject{}
	if n := r.lib.CountByAI(library.Unmarked); n > 0 {
		undo := widget.NewButton(fmt.Sprintf("Undo %d unchecked", n), func() {
			d.Hide()
			r.confirmClearAI()
		})
		undo.Importance = widget.LowImportance
		buttons = append(buttons, undo)
	}
	buttons = append(buttons, widget.NewButton("Cancel", func() { d.Hide() }), start)

	d = dialog.NewCustomWithoutButtons("AI review", form, r.win)
	d.SetButtons(buttons)
	d.SetOnClosed(func() { r.win.Canvas().Unfocus() })
	update()
	d.Show()
	fetch()
}

// startAIReview reviews targets one at a time in the background (a local
// model handles one image at a time anyway), applying each verdict as it
// arrives so the user can watch, browse and correct along the way.
func (r *reviewer) startAIReview(c *llm.Client, targets []*library.Photo) {
	if r.lib == nil || len(targets) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &aiRun{cancel: cancel, lib: r.lib, total: len(targets)}
	r.ai = run
	r.updateAIButton()
	r.toast.show(fmt.Sprintf("AI review started with %s", c.Model))

	paths := make([]string, len(targets))
	for i, p := range targets {
		paths[i] = filepath.Join(r.lib.Dir, p.Name)
	}
	go func() {
		defer cancel()
		var fatal error
		reviewed, streak := 0, 0
		for i, path := range paths {
			if ctx.Err() != nil {
				break
			}
			v, modelErr, err := reviewOne(ctx, c, path)
			if ctx.Err() != nil {
				break
			}
			p := targets[i]
			fyne.Do(func() { r.applyAI(run, p, v, err, c.Model) })
			switch {
			case err == nil:
				reviewed++
				streak = 0
			case modelErr:
				streak++
				// The first photo failing, or several in a row, means the
				// server or model is the problem, not the photo.
				if reviewed == 0 || streak >= aiMaxStreak {
					fatal = err
				}
			}
			if fatal != nil {
				break
			}
		}
		fyne.Do(func() { r.finishAIReview(run, fatal) })
	}()
}

// reviewOne asks the model about one photo. modelErr tells a failure of the
// server or model apart from a photo that can't be read.
func reviewOne(ctx context.Context, c *llm.Client, path string) (v llm.Verdict, modelErr bool, err error) {
	data, err := photo.ReviewJPEG(path)
	if err != nil {
		return v, false, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	ctx, cancel := context.WithTimeout(ctx, aiPhotoTimeout)
	defer cancel()
	v, err = c.Review(ctx, data)
	if errors.Is(err, context.DeadlineExceeded) {
		err = fmt.Errorf("the model took more than %v over %s", aiPhotoTimeout, filepath.Base(path))
	}
	return v, err != nil, err
}

// applyAI records one verdict, unless the review was stopped or the user
// decided on the photo while it was being reviewed.
func (r *reviewer) applyAI(run *aiRun, p *library.Photo, v llm.Verdict, err error, model string) {
	if r.ai != run || r.lib != run.lib {
		return
	}
	run.done++
	defer r.updateAIButton()
	if err != nil {
		run.failed++
		return
	}
	if p.Decided() {
		return
	}
	_, inView := r.index[p]
	p.ApplyAI(library.AIReview{Rating: v.Rating, Keep: v.Keep, Reason: v.Reason, Model: model})
	if v.Keep {
		run.picks++
	} else {
		run.reject++
	}
	r.save()
	r.updateCounts()
	r.refreshPhoto(p)
	cur := r.current()
	if p == cur {
		r.updateDock(p)
	} else if inView != r.matches(p) {
		// It joined or left the filtered view; keep the user on their photo.
		r.rebuildView(cur, false)
	}
}

func (r *reviewer) stopAIReview() {
	run := r.ai
	if run == nil {
		return
	}
	run.cancel()
	r.ai = nil
	r.updateAIButton()
	if run.lib == r.lib {
		r.toast.show(fmt.Sprintf("AI review stopped after %d of %d photos", run.done, run.total))
	}
}

func (r *reviewer) finishAIReview(run *aiRun, fatal error) {
	if r.ai != run {
		return // stopped, or the folder was closed
	}
	r.ai = nil
	r.updateAIButton()
	if fatal != nil {
		err := fmt.Errorf("AI review stopped: %w", fatal)
		if run.picks+run.reject > 0 {
			err = fmt.Errorf("AI review stopped after %d of %d photos: %w", run.done, run.total, fatal)
		}
		dialog.ShowError(err, r.win)
		return
	}

	summary := fmt.Sprintf("The AI picked %d and rejected %d of %d photo%s.",
		run.picks, run.reject, run.total, plural(run.total))
	if run.failed > 0 {
		summary += fmt.Sprintf(" %d couldn't be reviewed.", run.failed)
	}
	if run.picks+run.reject == 0 {
		dialog.ShowInformation("AI review finished", summary, r.win)
		return
	}
	body := widget.NewLabel(summary + "\n\nIts decisions are marked AI until you check them: " +
		"P or X agrees or overrules, and 1–5 changes the rating. The By AI filter lists the ones left to check.")
	body.Wrapping = fyne.TextWrapWord
	width := canvas.NewRectangle(color.Transparent)
	width.SetMinSize(fyne.NewSize(440, 0))

	var d *dialog.CustomDialog
	check := widget.NewButton("Check AI decisions", func() {
		d.Hide()
		r.setFilter(showAI)
	})
	check.Importance = widget.HighImportance
	d = dialog.NewCustomWithoutButtons("AI review finished", container.NewVBox(width, body), r.win)
	d.SetButtons([]fyne.CanvasObject{widget.NewButton("Not now", func() { d.Hide() }), check})
	d.Show()
}

func (r *reviewer) confirmClearAI() {
	n := r.lib.CountByAI(library.Unmarked)
	if n == 0 {
		return
	}
	msg := fmt.Sprintf("Clear the marks and ratings the AI gave %d photo%s you haven't checked yet?\n\n"+
		"Photos you've confirmed or changed keep their decisions.", n, plural(n))
	d := dialog.NewConfirm("Undo AI decisions", msg, func(ok bool) {
		if !ok {
			return
		}
		r.stopAIReview()
		n := r.lib.ClearAI()
		r.save()
		r.updateCounts()
		r.rebuildView(r.current(), false)
		r.toast.show(fmt.Sprintf("Undid %d AI decision%s", n, plural(n)))
	}, r.win)
	d.SetConfirmText("Undo AI decisions")
	d.Show()
}

// aiSummary describes the model's verdict for the dock.
func aiSummary(a *library.AIReview) string {
	verdict := "reject"
	if a.Keep {
		verdict = "keep"
	}
	s := fmt.Sprintf("AI: %s, %d/5", verdict, a.Rating)
	if a.Reason != "" {
		s += "  —  " + a.Reason
	}
	return s
}
