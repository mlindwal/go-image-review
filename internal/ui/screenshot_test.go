package ui

import (
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/mlindwal/go-image-review/internal/library"
)

// TestScreenshots renders the main UI states to PNG files for visual review:
//
//	make screenshots PHOTOS=~/Pictures/some-shoot
//
// Use your own photos (or CC0 ones): the images end up in the README.
func TestScreenshots(t *testing.T) {
	out, photos := os.Getenv("SCREENSHOT_DIR"), os.Getenv("PHOTOS_DIR")
	if out == "" || photos == "" {
		t.Skip("set SCREENSHOT_DIR and PHOTOS_DIR to render screenshots")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	// Work on a copy so the review state file never lands in the fixtures.
	dir := t.TempDir()
	entries, err := os.ReadDir(photos)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Type().IsRegular() && e.Name()[0] != '.' {
			copyFixture(t, filepath.Join(photos, e.Name()), filepath.Join(dir, e.Name()))
		}
	}

	a := test.NewTempApp(t)
	a.Settings().SetTheme(reviewTheme{})
	w := a.NewWindow("Image Review")
	w.SetPadded(false)
	r := newReviewer(w)
	w.SetContent(r.layout())
	w.Resize(fyne.NewSize(1440, 900))

	shot := func(name string) {
		time.Sleep(1500 * time.Millisecond) // let background decodes and animations settle
		f, err := os.Create(filepath.Join(out, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, w.Canvas().Capture()); err != nil {
			t.Fatal(err)
		}
	}
	dismiss := func() {
		if top := w.Canvas().Overlays().Top(); top != nil {
			w.Canvas().Overlays().Remove(top)
		}
	}

	shot("1-welcome")
	r.openDir(dir)
	r.step(1)
	shot("2-review")

	r.setMark(library.Pick)
	r.rate(4)
	r.setMark(library.Reject)
	r.setMark(library.Pick)
	r.step(-1)
	shot("3-marked")

	// Freeze the mark animation and a toast part-way through (the test
	// driver otherwise jumps straight to the end of every animation).
	r.setMark(library.Reject)
	r.flash.anim.Tick(0.2)
	r.toast.show("Moved 3 photos to _rejected/")
	r.toast.anim.Tick(0.4)
	shot("7-feedback")
	r.setMark(library.Unmarked)
	r.step(-1)

	r.setCopyMode(true)
	shot("8-copy-mode")
	r.confirmTransfer(library.Pick)
	shot("9-copy-confirm")
	dismiss()
	r.setCopyMode(false)

	r.showExif()
	shot("10-exif")
	dismiss()
	r.win.Canvas().Unfocus()

	r.showHelp()
	shot("4-help")
	dismiss()

	r.typedRune('z')
	shot("5-zoom")
	r.typedKey(&fyne.KeyEvent{Name: fyne.KeyEscape})

	r.setFilter(showUnmarked)
	for len(r.view) > 0 {
		r.setMark([]library.Mark{library.Pick, library.Reject}[len(r.view)%2])
	}
	shot("6-done")
	dismiss()

	// Pretend a local model has reviewed a few photos.
	for i, p := range r.lib.Photos[:min(3, len(r.lib.Photos))] {
		p.ApplyAI(library.AIReview{Rating: 4 - i, Keep: i < 2, Reason: "Sharp eyes, soft background"})
	}
	r.setFilter(showAI)
	shot("12-ai-check")
	r.showAIDialog() // no server in tests: shows how it explains that
	shot("13-ai-dialog")
	dismiss()
	r.setFilter(showAll)

	// An AI review in progress, following along, with the glow fully faded in.
	run := &aiRun{cancel: func() {}, lib: r.lib, targets: r.lib.Photos, follow: true, total: len(r.lib.Photos)}
	r.ai = run
	r.aiStarted(run, len(r.lib.Photos)-1)
	time.Sleep(1500 * time.Millisecond) // let the photo load so the glow fits it
	r.glow.level = 1
	r.glow.redraw()
	shot("14-ai-following")
	r.stopAIReview()

	// Best first, two to four stars.
	r.setSort(sortBest)
	r.setRatingRange(2, 4)
	shot("15-sorted-filtered")
	r.setRatingRange(0, 0)
	r.setSort(sortName)

	// Back to the welcome screen, with this folder and an unplugged card listed.
	r.setRecent(append(r.recent(), recentFolder{Dir: "/Volumes/SD_CARD/DCIM/100MSDCF", Opened: time.Now().Add(-50 * time.Hour)}))
	r.closeFolder()
	shot("11-welcome-recent")
}

func copyFixture(t *testing.T, from, to string) {
	t.Helper()
	src, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
}
