// Package ui is the Fyne desktop interface: filmstrip, viewer, dock and dialogs.
package ui

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/mlindwal/go-image-review/internal/library"
	"github.com/mlindwal/go-image-review/internal/photo"
)

type filter int

const (
	showAll filter = iota
	showUnmarked
	showPicks
	showRejects
	showAI      // AI decisions the user hasn't checked yet
	showSimilar // photos that look like others: bursts, retakes, copies
)

var filterNames = []string{"All", "Unmarked", "Picks", "Rejects", "By AI", "Similar"}

var shortcuts = []struct {
	keys []string
	desc string
}{
	{[]string{"←", "→"}, "Previous / next photo"},
	{[]string{"Home", "End"}, "First / last photo"},
	{[]string{"P"}, "Pick and move on"},
	{[]string{"X"}, "Reject and move on"},
	{[]string{"U"}, "Clear the mark"},
	{[]string{"1–5"}, "Star rating (0 clears it)"},
	{[]string{"Z"}, "Zoom to 100% (or double-click a spot)"},
	{[]string{"Esc"}, "Back to fit"},
	{[]string{"I"}, "Show / hide the info dock"},
	{[]string{"E"}, "All EXIF data for this photo"},
	{[]string{"F"}, "Follow the AI review as it runs"},
	{[]string{"?"}, "This list"},
}

const prefCopyMode = "copyMode"

type reviewer struct {
	win     fyne.Window
	lib     *library.Library
	preview *photo.Loader // screen-sized images for normal viewing
	full    *photo.Loader // full resolution for zoom
	thumbs  *photo.ThumbLoader

	filter    filter
	view      []*library.Photo // photos passing the current filter
	index     map[*library.Photo]int
	cur       int // index into view
	zoomed    bool
	zoomFocus fyne.Position // point (0-1 on each axis) kept centred when zoomed
	dockShown bool
	copyMode  bool // copy picks/rejects out instead of moving them
	version   string
	ai        *aiRun // the AI review in progress (see ai.go)

	// filmstrip order and rating filter (see sort.go)
	sort         sortMode
	minStars     int                          // show only photos rated at least this
	maxStars     int                          // and at most this; 0 for no limit
	ratingAtMost bool                         // the star row sets maxStars rather than minStars
	dates        map[*library.Photo]time.Time // capture dates, for sorting by date
	datesLib     *library.Library             // the folder dates belongs to

	// similar photos in the open folder (see similar.go)
	similar    map[*library.Photo]similarity // nil until they have been looked for
	similarLib *library.Library              // the folder similar belongs to

	// recent folders (see recent.go)
	mainMenu   *fyne.MainMenu
	recentMenu *fyne.MenuItem
	closeMenu  *fyne.MenuItem
	posTimer   *time.Timer
	pendingPos *recentFolder
	gen        int // bumped on every navigation so stale loads are dropped

	// chrome
	root          *fyne.Container
	toolbar       *fyne.Container
	body          *fyne.Container
	pane          fyne.CanvasObject
	footer        *fyne.Container
	title         *canvas.Text
	subtitle      *canvas.Text
	segment       fyne.CanvasObject
	filterBtns    []*pushButton
	modeBtns      []*pushButton // Move | Copy
	picksBtn      *pushButton
	rejectsBtn    *pushButton
	aiBtn         *pushButton
	sortBtn       *pushButton
	ratingModeBtn *pushButton // ≥ or ≤
	ratingBar     *starBar
	actions       fyne.CanvasObject
	progress      *progressBar
	position      *canvas.Text
	list          *widget.List

	// viewer
	overlay    *fyne.Container
	imageArea  *fyne.Container
	fitImg     *canvas.Image
	prevImg    *canvas.Image // previous photo, fading out on top of fitImg
	fadeKick   *canvas.Rectangle
	fade       *fyne.Animation
	fullImg    *canvas.Image
	zoomScroll *container.Scroll
	zoomPill   fyne.CanvasObject
	viewerMsg  *canvas.Text
	msgBox     *fyne.Container
	badge      fyne.CanvasObject
	badgeBg    *canvas.Rectangle
	badgeIcon  *canvas.Image
	badgeText  *canvas.Text
	flash      *flash
	toast      *toast
	glow       *aiGlow    // rainbow frame while the AI looks at this photo
	insets     [4]float32 // the image area's current padding: top, bottom, left, right

	// dock
	dock         fyne.CanvasObject
	rejectBtn    *pushButton
	pickBtn      *pushButton
	stars        *starBar
	dockName     *canvas.Text
	dockChips    *fyne.Container
	dockExposure *canvas.Text
	dockGear     *canvas.Text
	dockAI       *canvas.Text // the AI's verdict and reason
	dockAIRow    *fyne.Container
	followBox    *widget.Check // Follow along, while an AI review runs
}

// Run opens the main window, showing dir unless it is empty, and blocks
// until the app quits. version is shown in the shortcuts sheet.
func Run(a fyne.App, dir, version string) {
	a.Settings().SetTheme(reviewTheme{})
	w := a.NewWindow("Image Review")
	w.SetPadded(false)
	w.Resize(fyne.NewSize(1440, 920))

	r := newReviewer(w)
	r.version = version
	w.SetContent(r.layout())
	r.setupMenu()
	a.Lifecycle().SetOnStopped(r.flushPosition)
	if dir != "" {
		r.openDir(dir)
	}
	w.ShowAndRun()
}

func newReviewer(w fyne.Window) *reviewer {
	return &reviewer{
		win:       w,
		preview:   photo.NewLoader(2560, 8),
		full:      photo.NewLoader(0, 2),
		thumbs:    photo.NewThumbLoader(),
		index:     map[*library.Photo]int{},
		zoomFocus: fyne.NewPos(0.5, 0.5),
		dockShown: true,
		copyMode:  fyne.CurrentApp().Preferences().Bool(prefCopyMode),
		sort:      loadSortMode(),
	}
}

func (r *reviewer) layout() fyne.CanvasObject {
	r.flash = newFlash()
	r.toast = newToast()
	r.progress = newProgressBar()
	r.toolbar = r.buildToolbar()
	r.footer = r.buildFooter()

	r.list = widget.NewList(
		func() int { return len(r.view) },
		func() fyne.CanvasObject { return newThumbItem() },
		func(id widget.ListItemID, o fyne.CanvasObject) {
			p := r.view[id]
			img := r.thumbs.Get(r.path(p), func() { fyne.Do(func() { r.refreshPhoto(p) }) })
			o.(*thumbItem).set(p, img, r.ai != nil && r.ai.current == p, r.similar[p])
		},
	)
	r.list.HideSeparators = true
	r.list.OnSelected = func(id widget.ListItemID) {
		// The list grabs focus when clicked; give it back to the window so
		// the keyboard shortcuts keep working.
		r.win.Canvas().Unfocus()
		if id != r.cur {
			r.pauseFollow()
			r.cur = id
			r.show()
		}
	}
	edge := canvas.NewRectangle(colBorder)
	edge.SetMinSize(fyne.NewSize(1, 0))
	sidebar := container.NewBorder(nil, nil, nil, edge, container.NewStack(canvas.NewRectangle(colSurface),
		container.NewBorder(r.buildFilmstripBar(), nil, nil, nil, r.list)))
	r.pane = container.NewBorder(nil, nil, sidebar, nil, r.buildViewer())

	r.body = container.NewStack()
	r.showWelcome()
	r.segment.Hide()
	r.actions.Hide()
	r.footer.Hide()

	r.win.Canvas().SetOnTypedKey(r.typedKey)
	r.win.Canvas().SetOnTypedRune(r.typedRune)
	r.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if len(uris) == 0 {
			return
		}
		path := uris[0].Path()
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			path = filepath.Dir(path)
		}
		r.openDir(path)
	})

	top := container.New(layout.NewCustomPaddedVBoxLayout(0), r.toolbar, r.progress)
	r.root = container.NewBorder(top, r.footer, nil, nil, r.body)
	return r.root
}

func (r *reviewer) buildToolbar() *fyne.Container {
	logo := canvas.NewImageFromResource(tinted(iconAperture, theme.ColorNamePrimary))
	logo.SetMinSize(fyne.NewSquareSize(26))
	r.title = text("Image Review", colText, 14, true)
	r.subtitle = text("Cull a shoot in minutes", colMuted, 11, false)
	open := newButton("", theme.FolderOpenIcon(), btnQuiet, r.chooseDir)
	left := container.NewHBox(
		container.NewCenter(logo),
		container.NewCenter(container.New(layout.NewCustomPaddedVBoxLayout(1), r.title, r.subtitle)),
		container.NewCenter(open),
	)

	var segs []fyne.CanvasObject
	for i := range filterNames {
		f := filter(i)
		b := newButton(filterNames[i], nil, btnSegment, func() { r.setFilter(f) })
		b.Height = 28
		r.filterBtns = append(r.filterBtns, b)
		segs = append(segs, b)
	}
	r.segment = panel(container.New(layout.NewCustomPaddedHBoxLayout(2), segs...), colBg, 10, 3, 3)

	var modes []fyne.CanvasObject
	for i, name := range []string{"Move", "Copy"} {
		copy := i == 1
		b := newButton(name, nil, btnSegment, func() { r.setCopyMode(copy) })
		b.Height = 28
		r.modeBtns = append(r.modeBtns, b)
		modes = append(modes, b)
	}
	modeSeg := panel(container.New(layout.NewCustomPaddedHBoxLayout(2), modes...), colBg, 10, 3, 3)
	r.picksBtn = newButton("", tinted(iconCheck, theme.ColorNameSuccess), btnTintPick, func() { r.confirmTransfer(library.Pick) })
	r.rejectsBtn = newButton("", tinted(iconCross, theme.ColorNameError), btnTintReject, func() { r.confirmTransfer(library.Reject) })
	r.aiBtn = newButton("AI review", tinted(iconSparkle, theme.ColorNamePrimary), btnTintAI, r.aiButtonTapped)
	r.actions = container.NewHBox(container.NewCenter(r.aiBtn), container.NewCenter(modeSeg),
		container.NewCenter(r.picksBtn), container.NewCenter(r.rejectsBtn))

	help := newButton("", theme.HelpIcon(), btnQuiet, r.showHelp)
	right := container.NewHBox(r.actions, container.NewCenter(help))

	bar := container.NewBorder(nil, nil, left, right, container.NewCenter(r.segment))
	return container.NewStack(canvas.NewRectangle(colSurface),
		container.New(layout.NewCustomPaddedLayout(8, 8, 14, 10), bar))
}

func (r *reviewer) buildFooter() *fyne.Container {
	hint := func(desc string, keys ...string) fyne.CanvasObject {
		var objs []fyne.CanvasObject
		for _, k := range keys {
			objs = append(objs, keycap(k))
		}
		objs = append(objs, container.NewCenter(text(desc, colMuted, 11, false)))
		return container.New(layout.NewCustomPaddedHBoxLayout(4), objs...)
	}
	hints := container.New(layout.NewCustomPaddedHBoxLayout(18),
		hint("browse", "←", "→"), hint("pick", "P"), hint("reject", "X"),
		hint("rate", "1–5"), hint("zoom", "Z"), hint("EXIF", "E"), hint("all shortcuts", "?"))
	r.position = text("", colMuted, 11, false)

	line := canvas.NewRectangle(colBorder)
	line.SetMinSize(fyne.NewSize(0, 1))
	bar := container.NewStack(canvas.NewRectangle(colSurface), container.New(layout.NewCustomPaddedLayout(6, 6, 14, 14),
		container.NewBorder(nil, nil, hints, container.NewCenter(r.position))))
	return container.New(layout.NewCustomPaddedVBoxLayout(0), line, bar)
}

// buildFilmstripBar is the bar above the filmstrip: the rating filter on the
// left, the sort order on the right.
func (r *reviewer) buildFilmstripBar() fyne.CanvasObject {
	r.ratingModeBtn = newButton("≥", nil, btnQuiet, r.toggleRatingMode)
	r.ratingModeBtn.Height = 28
	r.ratingBar = newStarBar(13, r.setRatingStars)
	r.updateRatingControls()
	r.sortBtn = newButton(sortLabel(r.sort), tinted(iconSort, theme.ColorNameForeground), btnQuiet, r.showSortMenu)
	r.sortBtn.Height = 28
	bar := container.NewBorder(nil, nil,
		container.New(layout.NewCustomPaddedHBoxLayout(4), r.ratingModeBtn, container.NewCenter(r.ratingBar)),
		r.sortBtn)
	line := canvas.NewRectangle(colBorder)
	line.SetMinSize(fyne.NewSize(0, 1))
	return container.New(layout.NewCustomPaddedVBoxLayout(0),
		container.New(layout.NewCustomPaddedLayout(6, 6, 12, 4), bar), line)
}

func (r *reviewer) buildWelcome() fyne.CanvasObject {
	logo := canvas.NewImageFromResource(tinted(iconAperture, theme.ColorNamePrimary))
	logo.SetMinSize(fyne.NewSquareSize(92))
	title := text("Drop a folder of photos here", colText, 26, true)
	title.Alignment = fyne.TextAlignCenter
	sub := text("or open one to start culling. Your picks are saved as you go.", colMuted, 14, false)
	sub.Alignment = fyne.TextAlignCenter
	open := newButton("Open folder", theme.FolderOpenIcon(), btnPrimary, r.chooseDir)
	open.Height = 38

	gap := func(h float32) fyne.CanvasObject {
		s := canvas.NewRectangle(color.Transparent)
		s.SetMinSize(fyne.NewSize(0, h))
		return s
	}
	col := container.NewVBox(container.NewCenter(logo), gap(14), title, sub, gap(18), container.NewCenter(open))
	if recent := r.buildRecentList(); recent != nil {
		logo.SetMinSize(fyne.NewSquareSize(64))
		col.Add(gap(36))
		col.Add(recent)
	}
	return container.NewStack(canvas.NewRectangle(colViewer), container.NewCenter(col))
}

func (r *reviewer) showWelcome() {
	r.body.Objects = []fyne.CanvasObject{r.buildWelcome()}
	r.body.Refresh()
}

func (r *reviewer) buildViewer() fyne.CanvasObject {
	r.dock = r.buildDock() // first: the image insets depend on its height
	r.fitImg = canvas.NewImageFromImage(nil)
	r.fitImg.FillMode = canvas.ImageFillContain
	r.prevImg = canvas.NewImageFromImage(nil)
	r.prevImg.FillMode = canvas.ImageFillContain
	r.prevImg.Hide()
	r.fadeKick = canvas.NewRectangle(color.Transparent)
	fitTap := newTapArea(r.zoomAt, nil)
	r.insets = r.imageInsets()
	r.imageArea = container.New(paddedLayout(r.insets), r.fitImg, r.prevImg, r.fadeKick, fitTap)

	r.fullImg = canvas.NewImageFromImage(nil)
	r.fullImg.FillMode = canvas.ImageFillStretch
	r.fullImg.ScaleMode = canvas.ImageScalePixels
	zoomTap := newTapArea(func(fyne.Position) { r.setZoom(false) }, r.pan)
	r.zoomScroll = container.NewScroll(container.NewStack(canvas.NewRectangle(colViewer), r.fullImg, zoomTap))
	r.zoomScroll.Hide()

	r.viewerMsg = text("", colMuted, 15, false)
	r.viewerMsg.Alignment = fyne.TextAlignCenter
	r.msgBox = container.NewCenter(r.viewerMsg)

	r.badgeBg = roundedRect(colPick, 13)
	r.badgeIcon = canvas.NewImageFromResource(nil)
	r.badgeIcon.SetMinSize(fyne.NewSquareSize(13))
	r.badgeText = text("", rgb(0x14, 0x12, 0x0e), 12, true)
	r.badge = container.NewStack(r.badgeBg, container.New(layout.NewCustomPaddedLayout(5, 5, 10, 13),
		container.New(layout.NewCustomPaddedHBoxLayout(6), container.NewCenter(r.badgeIcon), r.badgeText)))
	r.badge.Hide()

	zoomIcon := canvas.NewImageFromResource(theme.NewThemedResource(theme.ZoomInIcon()))
	zoomIcon.SetMinSize(fyne.NewSquareSize(16))
	r.zoomPill = panel(container.NewHBox(
		container.NewCenter(zoomIcon),
		container.NewCenter(text("100%", colText, 12, true)),
		container.NewCenter(text("drag to pan  ·  double-click or Esc to fit", colMuted, 11, false)),
	), withAlpha(colBg, 0xe8), 15, 4, 12)
	r.zoomPill.Hide()

	r.glow = newAIGlow(r.photoFrame)

	top := container.NewHBox(r.badge, layout.NewSpacer(), r.zoomPill)
	bottom := container.NewHBox(layout.NewSpacer(), r.dock, layout.NewSpacer())
	r.overlay = container.New(r.overlayLayout(), container.NewBorder(top, bottom, nil, nil))

	return container.NewStack(
		canvas.NewRectangle(colViewer),
		r.imageArea,
		r.glow.layer,
		r.zoomScroll,
		r.msgBox,
		r.flash.layer,
		r.overlay,
		r.toast.layer,
	)
}

// imageInsets keeps the photo clear of the dock, so it never covers the
// frame, with room all round for the AI review's line (glowOut).
func (r *reviewer) imageInsets() [4]float32 {
	edge := float32(12)
	bottom := edge
	if r.dock != nil && r.dockShown {
		bottom = r.dock.MinSize().Height + 16 + max(16, edge)
	}
	return [4]float32{edge, bottom, edge, edge}
}

func paddedLayout(in [4]float32) fyne.Layout {
	return layout.NewCustomPaddedLayout(in[0], in[1], in[2], in[3])
}

// overlayLayout keeps the badges inside the photo's margin.
func (r *reviewer) overlayLayout() fyne.Layout {
	edge := r.insets[0] + 4
	return layout.NewCustomPaddedLayout(edge, 16, edge, edge)
}

// relayoutImage re-applies imageInsets if they changed.
func (r *reviewer) relayoutImage() {
	in := r.imageInsets()
	if in == r.insets || r.imageArea == nil {
		return
	}
	r.insets = in
	r.imageArea.Layout = paddedLayout(in)
	relayout(r.imageArea)
	r.overlay.Layout = r.overlayLayout()
	relayout(r.overlay)
}

func (r *reviewer) buildDock() fyne.CanvasObject {
	r.rejectBtn = newButton("", tinted(iconCross, theme.ColorNameError), btnNormal, func() { r.toggleMark(library.Reject) })
	r.pickBtn = newButton("", tinted(iconCheck, theme.ColorNameSuccess), btnNormal, func() { r.toggleMark(library.Pick) })
	r.rejectBtn.Height, r.pickBtn.Height = 36, 36
	r.stars = newStarBar(18, r.rate)

	r.dockName = text("", colText, 13, true)
	r.dockChips = container.New(layout.NewCustomPaddedHBoxLayout(4))
	r.dockExposure = text("", colText, 12, false)
	r.dockGear = text("", colMuted, 11, false)
	r.dockAI = text("", colAccent, 11, false)
	aiIcon := canvas.NewImageFromResource(tinted(iconSparkle, theme.ColorNamePrimary))
	aiIcon.SetMinSize(fyne.NewSquareSize(12))
	r.followBox = widget.NewCheck("Follow along", r.setFollow)
	r.followBox.Hide()
	// Hold the line at the checkbox's height so the dock doesn't change
	// size when a review starts or ends.
	strut := canvas.NewRectangle(color.Transparent)
	strut.SetMinSize(fyne.NewSize(0, r.followBox.MinSize().Height))
	r.dockAIRow = container.New(layout.NewCustomPaddedHBoxLayout(5),
		strut, container.NewCenter(aiIcon), container.NewCenter(r.dockAI), layout.NewSpacer(), r.followBox)
	r.dockAIRow.Hide()
	minWidth := canvas.NewRectangle(color.Transparent)
	minWidth.SetMinSize(fyne.NewSize(380, 0))
	info := container.NewStack(minWidth, container.New(layout.NewCustomPaddedVBoxLayout(3),
		container.NewHBox(r.dockName, container.NewCenter(r.dockChips)), r.dockExposure, r.dockGear, r.dockAIRow))

	vsep := func() fyne.CanvasObject {
		sep := canvas.NewRectangle(colBorder)
		sep.SetMinSize(fyne.NewSize(1, 40))
		return container.NewCenter(sep)
	}
	actions := container.New(layout.NewCustomPaddedHBoxLayout(10),
		r.rejectBtn, container.NewCenter(r.stars), r.pickBtn)
	exifBtn := newButton("All EXIF", theme.InfoIcon(), btnQuiet, r.showExif)
	content := container.New(layout.NewCustomPaddedHBoxLayout(16),
		container.NewCenter(actions), vsep(), info, vsep(), container.NewCenter(exifBtn))
	return panel(content, withAlpha(colSurface, 0xf4), 16, 10, 14)
}

func chip(s string) fyne.CanvasObject {
	return panel(text(s, colMuted, 9, true), colRaised, 4, 1, 5)
}

// ---- input -----------------------------------------------------------------

func (r *reviewer) typedKey(ev *fyne.KeyEvent) {
	switch ev.Name {
	case fyne.KeyRight, fyne.KeyDown, fyne.KeySpace:
		r.step(1)
	case fyne.KeyLeft, fyne.KeyUp:
		r.step(-1)
	case fyne.KeyHome:
		r.step(-len(r.view))
	case fyne.KeyEnd:
		r.step(len(r.view))
	case fyne.KeyEscape:
		r.setZoom(false)
	}
}

func (r *reviewer) typedRune(ch rune) {
	switch unicode.ToLower(ch) {
	case 'p':
		r.setMark(library.Pick)
	case 'x':
		r.setMark(library.Reject)
	case 'u':
		r.setMark(library.Unmarked)
	case 'z':
		r.zoomFocus = fyne.NewPos(0.5, 0.5)
		r.setZoom(!r.zoomed)
	case 'i':
		r.toggleDock()
	case 'e':
		r.showExif()
	case 'f':
		r.toggleFollow()
	case '?':
		r.showHelp()
	case '0', '1', '2', '3', '4', '5':
		r.rate(int(ch - '0'))
	}
}

// ---- folder ----------------------------------------------------------------

func (r *reviewer) chooseDir() {
	d := dialog.NewFolderOpen(func(u fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, r.win)
			return
		}
		if u != nil {
			r.openDir(u.Path())
		}
	}, r.win)
	d.Resize(fyne.NewSize(900, 600))
	d.Show()
}

func (r *reviewer) openDir(dir string) {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs // recent folders must not depend on the working directory
	}
	lib, err := library.Open(dir)
	if err != nil {
		dialog.ShowError(err, r.win)
		return
	}
	r.flushPosition() // of the folder being left
	r.stopAIReview()
	resume := r.resumePoint(lib)
	r.setRecent(withRecent(r.recent(), dir, time.Now()))
	r.lib = lib
	r.updateRecentMenu()
	r.cur = 0
	r.minStars, r.maxStars = 0, 0 // each folder starts with every photo showing
	r.updateRatingControls()
	r.setZoom(false)
	r.win.SetTitle("Image Review — " + dir)
	r.title.Text = filepath.Base(dir)
	r.title.Refresh()
	r.body.Objects = []fyne.CanvasObject{r.pane}
	r.body.Refresh()
	r.segment.Show()
	r.actions.Show()
	r.footer.Show()
	relayout(r.root)
	r.updateCounts()
	r.rebuildView(resume, false)
	r.findSimilar()
	switch {
	case lib.RawOnly > 0:
		r.toast.show(fmt.Sprintf("%d RAW-only shot(s) skipped: no JPEG to preview", lib.RawOnly))
	case r.cur > 0:
		r.toast.show("Picking up where you left off")
	}
}

// closeFolder returns to the welcome screen and its list of recent folders.
func (r *reviewer) closeFolder() {
	if r.lib == nil {
		return
	}
	r.flushPosition()
	r.stopAIReview()
	r.setZoom(false)
	r.lib, r.view, r.index, r.cur = nil, nil, map[*library.Photo]int{}, 0
	r.list.Refresh()
	r.show() // clears the viewer and drops any loads still in flight
	r.win.SetTitle("Image Review")
	r.title.Text = "Image Review"
	r.title.Refresh()
	r.subtitle.Text = "Cull a shoot in minutes"
	r.subtitle.Refresh()
	r.progress.Set(0, 0, 0)
	r.segment.Hide()
	r.actions.Hide()
	r.footer.Hide()
	relayout(r.root)
	r.updateRecentMenu()
	r.showWelcome()
}

func (r *reviewer) path(p *library.Photo) string { return filepath.Join(r.lib.Dir, p.Name) }

func (r *reviewer) current() *library.Photo {
	if r.cur < 0 || r.cur >= len(r.view) {
		return nil
	}
	return r.view[r.cur]
}

func (r *reviewer) matches(p *library.Photo) bool {
	if !r.inRatingRange(p) {
		return false
	}
	switch r.filter {
	case showUnmarked:
		return p.Mark == library.Unmarked
	case showPicks:
		return p.Mark == library.Pick
	case showRejects:
		return p.Mark == library.Reject
	case showAI:
		return p.ByAI
	case showSimilar:
		_, ok := r.similar[p]
		return ok
	}
	return true
}

func (r *reviewer) setFilter(f filter) {
	r.filter = f
	r.updateCounts()
	r.rebuildView(r.current(), false)
}

// rebuildView reapplies the filter and moves the cursor to anchor (or the
// photo after it when advance is set). If anchor dropped out of the view the
// cursor keeps its index, which now points at the following photo.
func (r *reviewer) rebuildView(anchor *library.Photo, advance bool) {
	if r.lib == nil {
		return
	}
	r.view = nil
	for _, p := range r.lib.Photos {
		if r.matches(p) {
			r.view = append(r.view, p)
		}
	}
	r.sortView()
	r.index = make(map[*library.Photo]int, len(r.view))
	for i, p := range r.view {
		r.index[p] = i
	}
	if i, ok := r.index[anchor]; ok {
		r.cur = i
		if advance {
			r.cur++
		}
	}
	r.cur = max(0, min(r.cur, len(r.view)-1))
	r.list.Refresh()
	r.show()
	r.revealInList(r.cur)
}

// revealInList scrolls the filmstrip so photo i sits near the middle with
// its neighbours in view. Selecting it only scrolls it to the nearest edge,
// so a filmstrip that is being followed (or re-sorted, or filtered) would
// otherwise keep the current photo pinned to the edge with the next ones out
// of sight. Scrolling to the photos k either side of it brings them all in.
func (r *reviewer) revealInList(i int) {
	n, height := len(r.view), r.list.Size().Height
	if i < 0 || i >= n || height <= 0 {
		return
	}
	perView := int(height / (thumbPad + thumbH + 26 + theme.Padding()))
	k := max(0, (perView-1)/2)
	r.list.ScrollTo(max(0, i-k))
	r.list.ScrollTo(min(n-1, i+k))
}

func (r *reviewer) refreshPhoto(p *library.Photo) {
	if i, ok := r.index[p]; ok {
		r.list.RefreshItem(i)
	}
}

func (r *reviewer) updateCounts() {
	if r.lib == nil {
		return
	}
	picks, rejects, unmarked := r.lib.Counts()
	total := len(r.lib.Photos)
	byAI := r.lib.CountByAI(library.Unmarked)
	var shown [6]int // what each filter shows, with the rating filter applied
	for _, p := range r.lib.Photos {
		if !r.inRatingRange(p) {
			continue
		}
		shown[showAll]++
		switch p.Mark {
		case library.Unmarked:
			shown[showUnmarked]++
		case library.Pick:
			shown[showPicks]++
		case library.Reject:
			shown[showRejects]++
		}
		if p.ByAI {
			shown[showAI]++
		}
		if _, ok := r.similar[p]; ok {
			shown[showSimilar]++
		}
	}
	for i, n := range shown {
		b := r.filterBtns[i]
		b.Detail = fmt.Sprint(n)
		b.Kind = btnSegment
		if filter(i) == r.filter {
			b.Kind = btnSegmentOn
		}
		// By AI and Similar are only there while they have something to show.
		if (filter(i) == showAI && byAI == 0 || filter(i) == showSimilar && len(r.similar) == 0) && r.filter != filter(i) {
			b.Hide()
		} else {
			b.Show()
		}
		b.Refresh()
	}
	r.progress.Set(picks, rejects, total)
	r.subtitle.Text = fmt.Sprintf("%d photos  ·  %d reviewed", total, total-unmarked)
	if byAI > 0 {
		r.subtitle.Text += fmt.Sprintf("  ·  %d by AI to check", byAI)
	}
	r.subtitle.Refresh()
	for i, b := range r.modeBtns {
		if (i == 1) == r.copyMode {
			b.SetKind(btnSegmentOn)
		} else {
			b.SetKind(btnSegment)
		}
	}
	r.setTransferButton(r.picksBtn, library.Pick, picks)
	r.setTransferButton(r.rejectsBtn, library.Reject, rejects)
	r.toolbar.Refresh() // button labels changed width
}

// relayout re-runs a container's layout without refreshing its children,
// for when something inside was shown or hidden.
func relayout(c *fyne.Container) {
	c.Layout.Layout(c.Objects, c.Size())
}

func (r *reviewer) setTransferButton(b *pushButton, m library.Mark, n int) {
	b.SetText(r.transferLabel(m, n))
	if n == 0 {
		b.Disable()
	} else {
		b.Enable()
	}
}

// transferLabel is the button text, e.g. "Move 3 picks" or "Copy 1 reject".
func (r *reviewer) transferLabel(m library.Mark, n int) string {
	noun := "pick"
	if m == library.Reject {
		noun = "reject"
	}
	return fmt.Sprintf("%s %d %s%s", r.verb(), n, noun, plural(n))
}

func (r *reviewer) verb() string {
	if r.copyMode {
		return "Copy"
	}
	return "Move"
}

func (r *reviewer) setCopyMode(on bool) {
	if on == r.copyMode {
		return
	}
	r.copyMode = on
	fyne.CurrentApp().Preferences().SetBool(prefCopyMode, on)
	r.updateCounts()
	if on {
		r.toast.show("Copy mode: the original folder stays untouched")
	} else {
		r.toast.show("Move mode: photos leave the folder when you move them")
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ---- decisions -------------------------------------------------------------

func (r *reviewer) step(delta int) {
	if len(r.view) == 0 {
		return
	}
	r.pauseFollow()
	next := max(0, min(r.cur+delta, len(r.view)-1))
	if next != r.cur {
		r.cur = next
		r.show()
	}
}

// toggleMark is used by the dock buttons: clicking an active mark clears it.
func (r *reviewer) toggleMark(m library.Mark) {
	if p := r.current(); p != nil && p.Mark == m {
		m = library.Unmarked
	}
	r.setMark(m)
}

// setMark records a decision; picks and rejects move on to the next photo.
func (r *reviewer) setMark(m library.Mark) {
	p := r.current()
	if p == nil {
		return
	}
	_, _, before := r.lib.Counts()
	aiBefore := r.lib.CountByAI(library.Unmarked)
	p.Mark = m
	p.ByAI = false // the user has checked it
	r.save()
	r.flashMark(m)
	r.updateCounts()
	r.rebuildView(p, m != library.Unmarked)
	if _, _, after := r.lib.Counts(); before > 0 && after == 0 {
		r.celebrate()
	} else if aiBefore > 0 && r.lib.CountByAI(library.Unmarked) == 0 && r.ai == nil {
		r.toast.show("All AI decisions checked")
	}
}

// flashMark pops the big check or cross over the photo.
func (r *reviewer) flashMark(m library.Mark) {
	switch m {
	case library.Pick:
		r.flash.play(tinted(iconCheck, theme.ColorNameForegroundOnSuccess), colPick)
	case library.Reject:
		r.flash.play(tinted(iconCross, theme.ColorNameForegroundOnError), colReject)
	}
}

func (r *reviewer) rate(n int) {
	p := r.current()
	if p == nil {
		return
	}
	p.Rating = n
	wasAI := p.ByAI
	p.ByAI = false // the user has checked it
	r.save()
	r.stars.SetRating(n)
	r.refreshPhoto(p)
	if wasAI {
		// It stays in the By AI view until the user moves on, so they can
		// still pick or reject it.
		r.updateCounts()
		r.updateDock(p)
	}
}

func (r *reviewer) save() {
	if err := r.lib.Save(); err != nil {
		dialog.ShowError(err, r.win)
	}
}

// ---- display ---------------------------------------------------------------

// show displays the current photo, loading it in the background.
func (r *reviewer) show() {
	r.gen++
	p := r.current()
	r.updateDock(p)
	r.updateAIGlow()
	if p == nil {
		if r.fade != nil {
			r.fade.Stop()
		}
		r.fitImg.Image, r.prevImg.Image, r.fullImg.Image = nil, nil, nil
		r.prevImg.Hide()
		r.fitImg.Refresh()
		r.zoomScroll.Hide()
		r.list.UnselectAll()
		r.position.Text = ""
		r.position.Refresh()
		switch {
		case r.lib == nil:
			r.viewerMsg.Text = ""
		case len(r.lib.Photos) == 0:
			r.viewerMsg.Text = "No JPEG or PNG photos in this folder."
		case r.minStars > 0 || r.maxStars > 0:
			r.viewerMsg.Text = fmt.Sprintf("No %s rated %s. Change the rating filter above the filmstrip to show more.",
				[]string{"photos", "unmarked photos", "picks", "rejects", "AI decisions to check", "similar photos"}[r.filter],
				ratingRangeText(r.minStars, r.maxStars))
		case r.filter == showUnmarked:
			r.viewerMsg.Text = "Nothing left to review. Nice work!"
		case r.filter == showSimilar && r.similar == nil:
			r.viewerMsg.Text = "Looking for similar photos…"
		case r.filter == showSimilar:
			r.viewerMsg.Text = "No similar photos in this folder."
		case r.filter == showAI:
			r.viewerMsg.Text = "No AI decisions left to check."
		default:
			r.viewerMsg.Text = "No " + strings.ToLower(filterNames[r.filter]) + " yet."
		}
		r.viewerMsg.Show()
		r.msgBox.Refresh()
		r.footer.Refresh()
		return
	}
	r.viewerMsg.Hide()
	r.rememberPosition(p.Name)
	r.list.Select(r.cur)
	r.position.Text = fmt.Sprintf("%d of %d", r.cur+1, len(r.view))
	r.footer.Refresh()

	loader, target := r.preview, r.fitImg
	if r.zoomed {
		loader, target = r.full, r.fullImg
	}
	gen, path := r.gen, r.path(p)
	go func() {
		res := loader.Get(path)
		upgraded := loader == r.preview && res.Img != nil && r.thumbs.Upgrade(path, res.Img)
		fyne.Do(func() {
			if upgraded {
				r.refreshPhoto(p)
			}
			if gen != r.gen {
				return
			}
			if res.Err != nil {
				target.Image = nil
				target.Refresh()
				r.viewerMsg.Text = "Can't open this file: " + res.Err.Error()
				r.viewerMsg.Show()
				r.msgBox.Refresh()
				return
			}
			r.updateInfo(res.Info)
			if target == r.fullImg {
				r.fullImg.Image = res.Img
				r.zoomScroll.Show()
				r.showFullSize()
				r.fullImg.Refresh()
			} else {
				r.crossfade(res.Img)
			}
		})
	}()

	// Warm the cache in the likely direction of travel.
	for _, d := range []int{1, -1, 2} {
		if i := r.cur + d; i >= 0 && i < len(r.view) {
			r.preview.Prefetch(r.path(r.view[i]))
		}
	}
}

// crossfade swaps in img while the previous photo fades out on top of it.
func (r *reviewer) crossfade(img image.Image) {
	if r.fade != nil {
		r.fade.Stop()
	}
	old := r.fitImg.Image
	r.fitImg.Image = img
	r.fitImg.Refresh()
	if old == nil || old == img {
		r.prevImg.Hide()
		return
	}
	r.prevImg.Image = old
	r.prevImg.Translucency = 0
	r.prevImg.Show()
	r.prevImg.Refresh()
	r.fade = fyne.NewAnimation(170*time.Millisecond, func(t float32) {
		// Only the alpha changes, and that is applied at draw time. Refreshing
		// the image itself would discard its texture and re-upload a large
		// bitmap every frame, so a tiny proxy asks the canvas to repaint.
		r.prevImg.Translucency = float64(t)
		r.fadeKick.Refresh()
		if t >= 1 {
			r.prevImg.Hide()
			r.prevImg.Image = nil
		}
	})
	r.fade.Curve = fyne.AnimationEaseOut
	r.fade.Start()
}

func (r *reviewer) updateDock(p *library.Photo) {
	if p == nil {
		r.dock.Hide()
		r.badge.Hide()
		return
	}
	if r.dockShown {
		r.dock.Show()
	}
	r.dockName.Text = p.Name
	r.dockName.Refresh()
	r.dockChips.Objects = nil
	for _, s := range p.Sidecars {
		r.dockChips.Add(chip(strings.TrimPrefix(strings.ToUpper(filepath.Ext(s)), ".")))
	}
	if c := r.similarChip(p); c != nil {
		r.dockChips.Add(c)
	}
	r.dockChips.Refresh()
	r.stars.SetRating(p.Rating)

	pickKind, rejectKind := btnNormal, btnNormal
	prefix := ""
	if p.ByAI {
		prefix = "AI "
	}
	switch p.Mark {
	case library.Pick:
		pickKind = btnPickOn
		r.showBadge(colPick, iconCheck, theme.ColorNameForegroundOnSuccess, prefix+"PICK")
	case library.Reject:
		rejectKind = btnRejectOn
		r.showBadge(colReject, iconCross, theme.ColorNameForegroundOnError, prefix+"REJECT")
	default:
		r.badge.Hide()
	}
	r.updateDockAI(p)
	r.pickBtn.SetKind(pickKind)
	r.rejectBtn.SetKind(rejectKind)
	r.overlay.Refresh()
}

// updateDockAI shows what the AI makes of the photo under the camera data.
// The line is there for every photo while the AI is in use, so the dock
// keeps its height (and the photo its size) from one photo to the next.
func (r *reviewer) updateDockAI(p *library.Photo) {
	switch {
	case r.ai != nil && r.ai.current == p:
		r.dockAI.Text, r.dockAI.Color = "AI is looking at this photo…", colAccent
	case p.AI != nil:
		r.dockAI.Text, r.dockAI.Color = aiSummary(p.AI), colAccent
	default:
		r.dockAI.Text, r.dockAI.Color = "Not reviewed by AI yet", colMuted
	}
	r.dockAI.Refresh()
	if r.aiLayout() {
		r.dockAIRow.Show()
	} else {
		r.dockAIRow.Hide()
	}
	if r.ai != nil {
		r.followBox.Checked = r.ai.follow // not SetChecked, which would call setFollow
		r.followBox.Show()
		r.followBox.Refresh()
	} else {
		r.followBox.Hide()
	}
	r.relayoutImage()
}

func (r *reviewer) showBadge(c color.NRGBA, icon fyne.Resource, fg fyne.ThemeColorName, label string) {
	r.badgeBg.FillColor = c
	r.badgeIcon.Resource = tinted(icon, fg)
	r.badgeText.Text = label
	r.badge.Show()
	r.badge.Refresh()
}

func (r *reviewer) updateInfo(info photo.Info) {
	r.dockExposure.Text = strings.Join(info.Exposure, "    ")
	r.dockGear.Text = strings.Join(nonEmpty(info.Gear, info.Date), "    ·    ")
	if r.dockExposure.Text == "" && r.dockGear.Text == "" {
		r.dockGear.Text = "No camera data"
	}
	r.overlay.Refresh() // the dock's size follows its text
}

func nonEmpty(ss ...string) []string {
	var out []string
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (r *reviewer) toggleDock() {
	if r.current() == nil {
		return
	}
	r.dockShown = !r.dockShown
	if r.dockShown {
		r.dock.Show()
	} else {
		r.dock.Hide()
	}
	r.relayoutImage()
}

// ---- zoom ------------------------------------------------------------------

// photoFrame is where the fitted photo is drawn, relative to the viewer.
func (r *reviewer) photoFrame() (fyne.Position, fyne.Size, bool) {
	img := r.fitImg.Image
	if img == nil || r.zoomed {
		return fyne.Position{}, fyne.Size{}, false
	}
	b, box := img.Bounds(), r.fitImg.Size()
	if b.Dx() == 0 || b.Dy() == 0 || box.Width <= 0 || box.Height <= 0 {
		return fyne.Position{}, fyne.Size{}, false
	}
	scale := min(box.Width/float32(b.Dx()), box.Height/float32(b.Dy()))
	size := fyne.NewSize(float32(b.Dx())*scale, float32(b.Dy())*scale)
	pos := r.imageArea.Position().Add(r.fitImg.Position()).
		AddXY((box.Width-size.Width)/2, (box.Height-size.Height)/2)
	return pos, size, true
}

// zoomAt zooms to 100% centred on pos, a point in the fitted view.
func (r *reviewer) zoomAt(pos fyne.Position) {
	img := r.fitImg.Image
	if img == nil {
		return
	}
	b, box := img.Bounds(), r.fitImg.Size()
	scale := min(box.Width/float32(b.Dx()), box.Height/float32(b.Dy()))
	w, h := float32(b.Dx())*scale, float32(b.Dy())*scale
	r.zoomFocus = fyne.NewPos(
		max(0, min(1, (pos.X-(box.Width-w)/2)/w)),
		max(0, min(1, (pos.Y-(box.Height-h)/2)/h)))
	r.setZoom(true)
}

func (r *reviewer) setZoom(on bool) {
	if on == r.zoomed || (on && r.current() == nil) {
		return
	}
	r.zoomed = on
	if on {
		r.zoomPill.Show() // the scroll view appears once the full image is decoded
	} else {
		r.zoomPill.Hide()
		r.zoomScroll.Hide()
		r.fullImg.Image = nil
		r.zoomFocus = fyne.NewPos(0.5, 0.5)
	}
	r.show() // also lays out the overlay
}

// showFullSize sizes the zoomed image so one image pixel is one screen pixel
// (accounting for HiDPI displays) and centres it on the zoom focus. The focus
// is kept when moving between photos, which makes comparing the sharpness of
// a burst easy.
func (r *reviewer) showFullSize() {
	px, _ := r.win.Canvas().PixelCoordinateForPosition(fyne.NewPos(100, 0))
	pxPerUnit := float32(px) / 100
	if pxPerUnit <= 0 {
		pxPerUnit = 1
	}
	b := r.fullImg.Image.Bounds()
	size := fyne.NewSize(float32(b.Dx())/pxPerUnit, float32(b.Dy())/pxPerUnit)
	r.fullImg.SetMinSize(size)
	r.zoomScroll.Refresh()

	vp := r.zoomScroll.Size()
	r.zoomScroll.Offset = fyne.NewPos(
		max(0, min(size.Width*r.zoomFocus.X-vp.Width/2, size.Width-vp.Width)),
		max(0, min(size.Height*r.zoomFocus.Y-vp.Height/2, size.Height-vp.Height)))
	r.zoomScroll.Refresh()
}

func (r *reviewer) pan(d fyne.Delta) {
	content, vp := r.fullImg.MinSize(), r.zoomScroll.Size()
	off := r.zoomScroll.Offset
	off.X = max(0, min(off.X-d.DX, content.Width-vp.Width))
	off.Y = max(0, min(off.Y-d.DY, content.Height-vp.Height))
	r.zoomScroll.Offset = off
	r.zoomScroll.Refresh()
	if content.Width > 0 && content.Height > 0 {
		r.zoomFocus = fyne.NewPos((off.X+vp.Width/2)/content.Width, (off.Y+vp.Height/2)/content.Height)
	}
}

// ---- dialogs ---------------------------------------------------------------

func (r *reviewer) showHelp() {
	form := container.New(layout.NewFormLayout())
	for _, s := range shortcuts {
		var caps []fyne.CanvasObject
		for _, k := range s.keys {
			caps = append(caps, keycap(k))
		}
		form.Add(container.NewHBox(layout.NewSpacer(), container.New(layout.NewCustomPaddedHBoxLayout(4), caps...)))
		form.Add(text(s.desc, colText, 13, false))
	}
	note := text("Picks and rejects go to _picks/ and _rejected/ with their RAW files. Nothing is ever deleted.", colMuted, 11, false)
	about := text("Image Review "+r.version+"  ·  github.com/mlindwal/go-image-review", colMuted, 11, false)
	dialog.NewCustom("Keyboard shortcuts", "Got it", container.NewVBox(form, widget.NewSeparator(), note, about), r.win).Show()
}

func (r *reviewer) celebrate() {
	picks, rejects, _ := r.lib.Counts()
	circle := canvas.NewCircle(colPick)
	size := canvas.NewRectangle(color.Transparent)
	size.SetMinSize(fyne.NewSquareSize(72))
	check := canvas.NewImageFromResource(tinted(iconCheck, theme.ColorNameForegroundOnSuccess))
	check.SetMinSize(fyne.NewSquareSize(36))
	title := text("All caught up!", colText, 20, true)
	title.Alignment = fyne.TextAlignCenter
	sub := text(fmt.Sprintf("You reviewed all %d photos: %d pick%s and %d reject%s.",
		len(r.lib.Photos), picks, plural(picks), rejects, plural(rejects)), colMuted, 13, false)
	sub.Alignment = fyne.TextAlignCenter
	content := container.NewVBox(container.NewCenter(container.NewStack(size, circle, container.NewCenter(check))), title, sub)

	// Offer the natural next steps right here, in the current move/copy mode.
	var d *dialog.CustomDialog
	buttons := []fyne.CanvasObject{newButton("Not now", nil, btnNormal, func() { d.Hide() })}
	offer := func(m library.Mark, n int, icon fyne.Resource) {
		if n > 0 {
			buttons = append(buttons, newButton(r.transferLabel(m, n), icon, btnNormal, func() {
				d.Hide()
				r.transfer(m)
			}))
		}
	}
	offer(library.Pick, picks, tinted(iconCheck, theme.ColorNameSuccess))
	offer(library.Reject, rejects, tinted(iconCross, theme.ColorNameError))
	if len(buttons) > 1 {
		buttons[len(buttons)-1].(*pushButton).Kind = btnPrimary
	}
	d = dialog.NewCustomWithoutButtons("Review complete", content, r.win)
	d.SetButtons(buttons)
	d.Show()
}

func (r *reviewer) confirmTransfer(m library.Mark) {
	if r.lib == nil {
		return
	}
	n := r.lib.Count(m)
	if n == 0 {
		return
	}
	adjective := "picked"
	if m == library.Reject {
		adjective = "rejected"
	}
	what := fmt.Sprintf("%d %s photo%s", n, adjective, plural(n))
	where := fmt.Sprintf("%s/ inside %s", library.DestDir(m), filepath.Base(r.lib.Dir))
	if n == 1 {
		what += " and its"
	} else {
		what += " and their"
	}
	var msg string
	if r.copyMode {
		msg = fmt.Sprintf("Copy %s RAW/sidecar files\ninto %s?\n\n"+
			"The originals stay where they are. Photos copied earlier are skipped.", what, where)
	} else {
		msg = fmt.Sprintf("Move %s RAW/sidecar files\ninto %s?\n\n"+
			"Nothing is deleted; you can move them back at any time.", what, where)
	}
	if k := r.lib.CountByAI(m); k > 0 {
		verb := "were"
		if k == 1 {
			verb = "was"
		}
		msg += fmt.Sprintf("\n\n%d of them %s chosen by the AI and not checked yet.", k, verb)
	}
	d := dialog.NewConfirm(r.transferLabel(m, n), msg, func(ok bool) {
		if ok {
			r.transfer(m)
		}
	}, r.win)
	d.SetConfirmText(r.transferLabel(m, n))
	d.SetDismissText("Cancel")
	d.Show()
}

func (r *reviewer) transfer(m library.Mark) {
	r.stopAIReview() // it would be reviewing files that are about to move
	n := r.lib.Count(m)
	done, err := r.lib.Transfer(m, r.copyMode)
	past := "Moved"
	if r.copyMode {
		past = "Copied"
	}
	if err != nil {
		dialog.ShowError(fmt.Errorf("%s %d of %d: %w", strings.ToLower(past), done, n, err), r.win)
	} else {
		r.toast.show(fmt.Sprintf("%s %d photo%s to %s/", past, done, plural(done), library.DestDir(m)))
	}
	r.updateCounts()
	r.rebuildView(r.current(), false)
}

// showExif opens a searchable sheet with every EXIF tag of the current photo.
func (r *reviewer) showExif() {
	p := r.current()
	if p == nil {
		return
	}
	rows := photo.AllExif(r.path(p))
	exifCount := 0
	for _, row := range rows {
		if row.Group == "EXIF" {
			exifCount++
		}
	}

	body := container.New(layout.NewCustomPaddedVBoxLayout(0))
	render := func(query string) {
		body.Objects = nil
		query = strings.ToLower(strings.TrimSpace(query))
		group := ""
		for _, row := range rows {
			if query != "" && !strings.Contains(strings.ToLower(row.Group+" "+row.Name+" "+row.Value), query) {
				continue
			}
			if row.Group != group {
				group = row.Group
				header := text(strings.ToUpper(group), colAccent, 10, true)
				body.Add(container.New(layout.NewCustomPaddedLayout(10, 0, theme.InnerPadding(), 0), header))
			}
			name := text(row.Name, colMuted, 13, false)
			nameCol := canvas.NewRectangle(color.Transparent)
			nameCol.SetMinSize(fyne.NewSize(190, 0))
			value := widget.NewLabel(row.Value)
			value.Selectable = true
			value.Wrapping = fyne.TextWrapWord
			left := container.NewStack(nameCol,
				container.New(layout.NewCustomPaddedLayout(theme.InnerPadding()-7, 0, theme.InnerPadding(), 0), name))
			body.Add(container.NewBorder(nil, nil, left, nil, value))
		}
		if len(body.Objects) == 0 {
			msg := "This photo has no EXIF data."
			if query != "" {
				msg = fmt.Sprintf("Nothing matches \"%s\".", query)
			}
			body.Add(container.NewCenter(text(msg, colMuted, 13, false)))
		}
		body.Refresh()
	}
	render("")

	search := widget.NewEntry()
	search.SetPlaceHolder(fmt.Sprintf("Filter %d tags… (try lens, iso or gps)", exifCount))
	search.OnChanged = render

	var d *dialog.CustomDialog
	copyAll := newButton("Copy all", theme.ContentCopyIcon(), btnNormal, func() {
		var b strings.Builder
		for _, row := range rows {
			fmt.Fprintf(&b, "%s\t%s\n", row.Name, row.Value)
		}
		fyne.CurrentApp().Clipboard().SetContent(b.String())
		r.toast.show("EXIF data copied to the clipboard")
	})
	done := newButton("Done", nil, btnPrimary, func() { d.Hide() })

	scroll := container.NewVScroll(body)
	content := container.NewBorder(container.New(layout.NewCustomPaddedLayout(0, 6, 0, 0), search), nil, nil, nil, scroll)
	d = dialog.NewCustomWithoutButtons(p.Name, content, r.win)
	d.SetButtons([]fyne.CanvasObject{copyAll, done})
	d.SetOnClosed(func() { r.win.Canvas().Unfocus() })
	d.Resize(fyne.NewSize(640, min(720, r.win.Canvas().Size().Height-80)))
	d.Show()
	r.win.Canvas().Focus(search)
}
