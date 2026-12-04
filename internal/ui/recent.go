package ui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/mlindwal/go-image-review/internal/library"
)

// recentFolder is a folder the user has reviewed before.
type recentFolder struct {
	Dir    string    `json:"dir"`
	Last   string    `json:"last,omitempty"` // photo on screen when the folder was left
	Opened time.Time `json:"opened"`
}

const (
	prefRecent    = "recentFolders"
	maxRecent     = 8 // remembered, and listed in the Open Recent menu
	maxRecentRows = 6 // shown on the welcome screen
)

// withRecent moves dir to the front of list (adding it if new), keeping its
// resume position, and drops the oldest entries beyond maxRecent.
func withRecent(list []recentFolder, dir string, now time.Time) []recentFolder {
	out := []recentFolder{{Dir: dir, Opened: now}}
	for _, f := range list {
		if f.Dir == dir {
			out[0].Last = f.Last
			continue
		}
		out = append(out, f)
	}
	return out[:min(len(out), maxRecent)]
}

func withoutRecent(list []recentFolder, dir string) []recentFolder {
	var out []recentFolder
	for _, f := range list {
		if f.Dir != dir {
			out = append(out, f)
		}
	}
	return out
}

func (r *reviewer) recent() []recentFolder {
	var list []recentFolder
	if s := fyne.CurrentApp().Preferences().String(prefRecent); s != "" {
		_ = json.Unmarshal([]byte(s), &list) // a corrupt list just starts afresh
	}
	return list
}

func (r *reviewer) setRecent(list []recentFolder) {
	data, _ := json.Marshal(list)
	fyne.CurrentApp().Preferences().SetString(prefRecent, string(data))
}

// recentChanged updates everything that lists recent folders.
func (r *reviewer) recentChanged() {
	r.updateRecentMenu()
	if r.lib == nil {
		r.showWelcome()
	}
}

func (r *reviewer) forgetFolder(dir string) {
	r.setRecent(withoutRecent(r.recent(), dir))
	r.recentChanged()
}

// resumePoint returns the photo to reopen dir at, if it is still there.
func (r *reviewer) resumePoint(lib *library.Library) *library.Photo {
	for _, f := range r.recent() {
		if f.Dir != lib.Dir || f.Last == "" {
			continue
		}
		for _, p := range lib.Photos {
			if p.Name == f.Last {
				return p
			}
		}
	}
	return nil
}

// rememberPosition records the photo on screen so reopening the folder
// resumes there. Saving is debounced: Fyne writes the preferences file on
// every change, and holding an arrow key would rewrite it constantly.
func (r *reviewer) rememberPosition(name string) {
	r.pendingPos = &recentFolder{Dir: r.lib.Dir, Last: name}
	if r.posTimer != nil {
		r.posTimer.Stop()
	}
	r.posTimer = time.AfterFunc(700*time.Millisecond, func() { fyne.Do(r.flushPosition) })
}

// flushPosition saves a pending position immediately.
func (r *reviewer) flushPosition() {
	pos := r.pendingPos
	if pos == nil {
		return
	}
	r.pendingPos = nil
	if r.posTimer != nil {
		r.posTimer.Stop()
	}
	list := r.recent()
	for i := range list {
		if list[i].Dir == pos.Dir && list[i].Last != pos.Last {
			list[i].Last = pos.Last
			r.setRecent(list)
		}
	}
}

// ---- menu --------------------------------------------------------------------

func (r *reviewer) setupMenu() {
	open := fyne.NewMenuItem("Open Folder…", r.chooseDir)
	open.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyO, Modifier: fyne.KeyModifierShortcutDefault}
	r.recentMenu = fyne.NewMenuItem("Open Recent", nil)
	r.closeMenu = fyne.NewMenuItem("Close Folder", r.closeFolder)
	r.closeMenu.Shortcut = &desktop.CustomShortcut{KeyName: fyne.KeyW,
		Modifier: fyne.KeyModifierShortcutDefault | fyne.KeyModifierShift}
	r.closeMenu.Disabled = true

	r.mainMenu = fyne.NewMainMenu(fyne.NewMenu("File", open, r.recentMenu, fyne.NewMenuItemSeparator(), r.closeMenu))
	r.updateRecentMenu()
	r.win.SetMainMenu(r.mainMenu)
}

func (r *reviewer) updateRecentMenu() {
	if r.mainMenu == nil {
		return
	}
	recent := r.recent()
	names := map[string]int{}
	for _, f := range recent {
		names[filepath.Base(f.Dir)]++
	}
	var items []*fyne.MenuItem
	for _, f := range recent {
		label := filepath.Base(f.Dir)
		if names[label] > 1 {
			label = tildePath(f.Dir) // two folders called "100MSDCF" need telling apart
		}
		dir := f.Dir
		items = append(items, fyne.NewMenuItem(label, func() { r.openDir(dir) }))
	}
	if len(items) == 0 {
		none := fyne.NewMenuItem("No Recent Folders", nil)
		none.Disabled = true
		items = append(items, none)
	} else {
		items = append(items, fyne.NewMenuItemSeparator(), fyne.NewMenuItem("Clear Menu", func() {
			r.setRecent(nil)
			r.recentChanged()
		}))
	}
	r.recentMenu.ChildMenu = fyne.NewMenu("", items...)
	r.closeMenu.Disabled = r.lib == nil
	r.mainMenu.Refresh()
}

// ---- welcome screen list -----------------------------------------------------

func (r *reviewer) buildRecentList() fyne.CanvasObject {
	recent := r.recent()
	if len(recent) == 0 {
		return nil
	}
	header := text("RECENT", colMuted, 11, true)
	rows := container.New(layout.NewCustomPaddedVBoxLayout(4))
	for _, f := range recent[:min(len(recent), maxRecentRows)] {
		rows.Add(r.newRecentRow(f))
	}
	width := canvas.NewRectangle(color.Transparent)
	width.SetMinSize(fyne.NewSize(600, 0))
	return container.NewStack(width, container.NewVBox(
		container.New(layout.NewCustomPaddedLayout(0, 0, 12, 0), header), rows))
}

// recentRow is one clickable folder in the welcome screen's recent list.
type recentRow struct {
	widget.BaseWidget
	onTap    func()
	bg       *canvas.Rectangle
	content  fyne.CanvasObject
	thumb    *canvas.Image
	name     *canvas.Text
	detail   *canvas.Text
	status   *canvas.Text
	progress *progressBar
	missing  bool
}

func (r *reviewer) newRecentRow(f recentFolder) *recentRow {
	row := &recentRow{
		bg:       roundedRect(color.Transparent, 10),
		thumb:    canvas.NewImageFromImage(nil),
		name:     text(filepath.Base(f.Dir), colText, 14, true),
		detail:   text(shortenMiddle(tildePath(f.Dir), 60)+"  ·  "+humanSince(f.Opened, time.Now()), colMuted, 11, false),
		status:   text("", colMuted, 11, false),
		progress: newProgressBar(),
	}
	row.onTap = func() {
		if row.missing {
			r.confirmForgetMissing(f.Dir)
			return
		}
		r.openDir(f.Dir)
	}
	row.thumb.FillMode = canvas.ImageFillCover
	row.thumb.CornerRadius = 6
	row.thumb.Hide() // until it has an image; the well behind shows meanwhile
	row.thumb.SetMinSize(fyne.NewSize(72, 48))
	well := roundedRect(colRaised, 6)
	well.SetMinSize(fyne.NewSize(72, 48))
	folder := canvas.NewImageFromResource(theme.NewColoredResource(theme.FolderIcon(), theme.ColorNamePlaceHolder))
	folder.SetMinSize(fyne.NewSquareSize(20))
	row.status.Alignment = fyne.TextAlignTrailing
	barWidth := canvas.NewRectangle(color.Transparent)
	barWidth.SetMinSize(fyne.NewSize(150, 0))

	forget := widget.NewButtonWithIcon("", theme.CancelIcon(), func() { r.forgetFolder(f.Dir) })
	forget.Importance = widget.LowImportance

	labels := container.New(layout.NewCustomPaddedVBoxLayout(2), row.name, row.detail)
	right := container.New(layout.NewCustomPaddedVBoxLayout(6), row.status, container.NewStack(barWidth, row.progress))
	row.content = container.NewBorder(nil, nil,
		container.NewCenter(container.NewStack(well, container.NewCenter(folder), row.thumb)),
		container.NewHBox(container.NewCenter(right), container.NewCenter(forget)),
		container.New(layout.NewCustomPaddedLayout(0, 0, 12, 0), container.NewVBox(layout.NewSpacer(), labels, layout.NewSpacer())))
	row.ExtendBaseWidget(row)

	// Reading the folder can be slow (or hang on a disconnected network
	// drive), so fill in the details in the background.
	go func() {
		lib, err := library.Open(f.Dir)
		fyne.Do(func() { r.fillRecentRow(row, f, lib, err) })
	}()
	return row
}

func (r *reviewer) fillRecentRow(row *recentRow, f recentFolder, lib *library.Library, err error) {
	if err != nil {
		row.missing = true
		row.status.Text = "Not available"
		row.status.Color = colReject
		row.name.Color = colMuted
		row.progress.Hide()
		row.Refresh()
		return
	}
	picks, rejects, unmarked := lib.Counts()
	total := len(lib.Photos)
	switch {
	case total == 0:
		row.status.Text = "No photos"
	case unmarked == total:
		row.status.Text = fmt.Sprintf("%d photos, not started", total)
	case unmarked == 0:
		row.status.Text = fmt.Sprintf("All %d reviewed", total)
	default:
		row.status.Text = fmt.Sprintf("%d of %d reviewed", total-unmarked, total)
	}
	row.progress.Set(picks, rejects, total)

	cover := r.resumePoint(lib)
	if cover == nil && total > 0 {
		cover = lib.Photos[0]
	}
	if cover != nil {
		path := filepath.Join(lib.Dir, cover.Name)
		var setThumb func()
		setThumb = func() {
			if img := r.thumbs.Get(path, func() { fyne.Do(setThumb) }); img != nil {
				row.thumb.Image = img
				row.thumb.Show()
				row.thumb.Refresh()
			}
		}
		setThumb()
	}
	row.Refresh()
}

func (r *reviewer) confirmForgetMissing(dir string) {
	d := dialog.NewConfirm("Folder not available",
		fmt.Sprintf("%s can't be opened.\nIs the memory card or drive connected?", tildePath(dir)),
		func(remove bool) {
			if remove {
				r.forgetFolder(dir)
			}
		}, r.win)
	d.SetConfirmText("Remove from list")
	d.SetDismissText("Keep")
	d.Show()
}

func (row *recentRow) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(row.bg,
		container.New(layout.NewCustomPaddedLayout(8, 8, 8, 4), row.content)))
}

func (row *recentRow) Tapped(*fyne.PointEvent) { row.onTap() }

func (row *recentRow) MouseIn(*desktop.MouseEvent) {
	row.bg.FillColor = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x0d}
	row.bg.Refresh()
}

func (row *recentRow) MouseMoved(*desktop.MouseEvent) {}

func (row *recentRow) MouseOut() {
	row.bg.FillColor = color.Transparent
	row.bg.Refresh()
}

func (row *recentRow) Cursor() desktop.Cursor { return desktop.PointerCursor }

// tildePath shortens paths under the home folder to "~/…".
func tildePath(dir string) string {
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(dir, home+string(filepath.Separator)) {
		return "~" + dir[len(home):]
	}
	return dir
}

// humanSince describes when t was, relative to now, the way people say it.
func humanSince(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return ""
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	case d < 48*time.Hour:
		return "yesterday"
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%d days ago", int(d.Hours()/24))
	}
	return t.Format("2 Jan 2006")
}

// shortenMiddle keeps the start and end of a long path: "~/Pictures/…/100MSDCF".
func shortenMiddle(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	head := (max - 1) / 2
	return string(r[:head]) + "…" + string(r[len(r)-(max-1-head):])
}
