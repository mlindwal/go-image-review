package ui

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/mlindwal/go-image-review/internal/library"
)

var (
	resStarOn  = tinted(iconStar, theme.ColorNamePrimary)
	resStarOff = tinted(iconStarOutline, theme.ColorNamePlaceHolder)
)

// text makes a canvas.Text in one call.
func text(s string, c color.Color, size float32, bold bool) *canvas.Text {
	t := canvas.NewText(s, c)
	t.TextSize = size
	t.TextStyle.Bold = bold
	return t
}

func roundedRect(fill color.Color, radius float32) *canvas.Rectangle {
	r := canvas.NewRectangle(fill)
	r.CornerRadius = radius
	return r
}

// panel puts content on a rounded, optionally outlined background.
func panel(content fyne.CanvasObject, fill color.Color, radius, padV, padH float32) *fyne.Container {
	bg := roundedRect(fill, radius)
	bg.StrokeColor = colBorder
	bg.StrokeWidth = 1
	return container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(padV, padV, padH, padH), content))
}

// keycap draws a key like a little physical key, for hints and help.
func keycap(label string) fyne.CanvasObject {
	t := text(label, colText, 11, true)
	bg := roundedRect(colRaised, 5)
	bg.StrokeColor = rgb(0x57, 0x57, 0x57)
	bg.StrokeWidth = 1
	return container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(1, 2, 6, 6), container.NewCenter(t)))
}

// ---- star rating -------------------------------------------------------

// starBar shows a 0-5 rating. Hovering previews a rating; clicking sets it,
// and clicking the current rating again clears it.
type starBar struct {
	widget.BaseWidget
	OnChanged func(int)
	size      float32
	rating    int
	hover     int
	stars     [5]*canvas.Image
}

func newStarBar(size float32, onChanged func(int)) *starBar {
	s := &starBar{size: size, OnChanged: onChanged}
	for i := range s.stars {
		s.stars[i] = canvas.NewImageFromResource(resStarOff)
		s.stars[i].SetMinSize(fyne.NewSquareSize(size))
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *starBar) SetRating(n int) {
	s.rating = n
	s.Refresh()
}

func (s *starBar) CreateRenderer() fyne.WidgetRenderer {
	objs := make([]fyne.CanvasObject, len(s.stars))
	for i, st := range s.stars {
		objs[i] = st
	}
	return &starRenderer{s: s, row: container.New(layout.NewCustomPaddedHBoxLayout(s.size/5), objs...)}
}

func (s *starBar) starAt(x float32) int {
	n := int(x/(s.Size().Width/5)) + 1
	return max(1, min(n, 5))
}

func (s *starBar) Tapped(e *fyne.PointEvent) {
	n := s.starAt(e.Position.X)
	if n == s.rating {
		n = 0
	}
	if s.OnChanged != nil {
		s.OnChanged(n)
	}
}

func (s *starBar) MouseIn(e *desktop.MouseEvent)    { s.MouseMoved(e) }
func (s *starBar) MouseMoved(e *desktop.MouseEvent) { s.hover = s.starAt(e.Position.X); s.Refresh() }
func (s *starBar) MouseOut()                        { s.hover = 0; s.Refresh() }
func (s *starBar) Cursor() desktop.Cursor           { return desktop.PointerCursor }

type starRenderer struct {
	s   *starBar
	row *fyne.Container
}

func (r *starRenderer) Layout(size fyne.Size)        { r.row.Resize(size) }
func (r *starRenderer) MinSize() fyne.Size           { return r.row.MinSize() }
func (r *starRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{r.row} }
func (r *starRenderer) Destroy()                     {}
func (r *starRenderer) Refresh() {
	shown := r.s.rating
	if r.s.hover > 0 {
		shown = r.s.hover
	}
	for i, st := range r.s.stars {
		res := resStarOff
		if i < shown {
			res = resStarOn
		}
		if st.Resource != res {
			st.Resource = res
			st.Refresh()
		}
	}
}

// ---- filmstrip item ------------------------------------------------------

const (
	thumbW   = 168
	thumbH   = 112
	thumbPad = 10
)

// thumbItem is one card in the filmstrip: the thumbnail at its true aspect
// ratio, a ring and corner badge for the mark, and the name and rating below.
type thumbItem struct {
	widget.BaseWidget
	img       *canvas.Image
	ring      *canvas.Rectangle
	well      *canvas.Rectangle // placeholder while the thumbnail loads
	badgeBg   *canvas.Circle
	badgeIcon *canvas.Image
	aiBg      *canvas.Circle // marks a decision the AI made and the user hasn't checked
	aiIcon    *canvas.Image
	simBg     *canvas.Rectangle // the similar-photos badge, bottom left
	simIcon   *canvas.Image
	simText   *canvas.Text
	name      *canvas.Text
	stars     [5]*canvas.Image
}

func newThumbItem() *thumbItem {
	t := &thumbItem{
		img:       canvas.NewImageFromImage(nil),
		ring:      roundedRect(color.Transparent, 8),
		well:      roundedRect(colRaised, 6),
		badgeBg:   canvas.NewCircle(colPick),
		badgeIcon: canvas.NewImageFromResource(nil),
		aiBg:      canvas.NewCircle(withAlpha(colBg, 0xd8)),
		aiIcon:    canvas.NewImageFromResource(tinted(iconSparkle, theme.ColorNamePrimary)),
		simBg:     roundedRect(withAlpha(colBg, 0xd8), 6),
		simIcon:   canvas.NewImageFromResource(tinted(iconStack, theme.ColorNameForeground)),
		simText:   text("", colText, 10, true),
		name:      text("", colMuted, 11, false),
	}
	t.img.FillMode = canvas.ImageFillStretch
	t.img.CornerRadius = 6
	t.ring.StrokeWidth = 2
	for i := range t.stars {
		t.stars[i] = canvas.NewImageFromResource(resStarOn)
	}
	t.ExtendBaseWidget(t)
	return t
}

// set shows photo p; reviewing marks it as the one the AI is looking at,
// and sim is its group of similar photos, if any.
func (t *thumbItem) set(p *library.Photo, thumb image.Image, reviewing bool, sim similarity) {
	t.img.Image = thumb
	t.name.Text = p.Name
	t.img.Translucency = 0
	t.name.Color = colMuted
	t.ring.StrokeColor = color.Transparent
	t.badgeBg.Hidden, t.badgeIcon.Hidden = true, true
	t.aiBg.Hidden, t.aiIcon.Hidden = !p.ByAI && !reviewing, !p.ByAI && !reviewing
	t.simBg.Hidden, t.simIcon.Hidden, t.simText.Hidden = sim.size == 0, sim.size == 0, sim.size == 0
	if sim.copy {
		t.simBg.FillColor, t.simText.Text, t.simText.Color = colReject, "COPY", colOnColour
		t.simIcon.Hidden = true
	} else {
		t.simBg.FillColor, t.simText.Text, t.simText.Color = withAlpha(colBg, 0xd8), strconv.Itoa(sim.size), colText
	}
	switch p.Mark {
	case library.Pick:
		t.ring.StrokeColor = colPick
		t.badgeBg.FillColor = colPick
		t.badgeIcon.Resource = tinted(iconCheck, theme.ColorNameForegroundOnSuccess)
		t.badgeBg.Hidden, t.badgeIcon.Hidden = false, false
		t.name.Color = colText
	case library.Reject:
		t.img.Translucency = 0.6
		t.badgeBg.FillColor = colReject
		t.badgeIcon.Resource = tinted(iconCross, theme.ColorNameForegroundOnError)
		t.badgeBg.Hidden, t.badgeIcon.Hidden = false, false
	}
	if reviewing {
		t.ring.StrokeColor = colAccent
	}
	for i, s := range t.stars {
		s.Hidden = i >= p.Rating
	}
	t.Refresh()
}

func (t *thumbItem) CreateRenderer() fyne.WidgetRenderer {
	objs := []fyne.CanvasObject{t.well, t.img, t.ring, t.badgeBg, t.badgeIcon, t.aiBg, t.aiIcon,
		t.simBg, t.simIcon, t.simText, t.name}
	for _, s := range t.stars {
		objs = append(objs, s)
	}
	return &thumbRenderer{t: t, objs: objs}
}

type thumbRenderer struct {
	t    *thumbItem
	objs []fyne.CanvasObject
}

func (r *thumbRenderer) MinSize() fyne.Size {
	return fyne.NewSize(thumbW+2*thumbPad, thumbPad+thumbH+26)
}

func (r *thumbRenderer) Layout(size fyne.Size) {
	t := r.t
	box := fyne.NewSize(size.Width-2*thumbPad, thumbH)
	origin := fyne.NewPos(thumbPad, thumbPad)

	// Fit the image to its real aspect ratio so the rounded corners and the
	// mark ring hug the photo rather than a letterbox.
	fit := box
	if t.img.Image != nil {
		b := t.img.Image.Bounds()
		scale := min(box.Width/float32(b.Dx()), box.Height/float32(b.Dy()))
		fit = fyne.NewSize(float32(b.Dx())*scale, float32(b.Dy())*scale)
	}
	pos := origin.AddXY((box.Width-fit.Width)/2, (box.Height-fit.Height)/2)
	t.well.Move(pos)
	t.well.Resize(fit)
	t.img.Move(pos)
	t.img.Resize(fit)
	t.ring.Move(pos.SubtractXY(3, 3))
	t.ring.Resize(fit.AddWidthHeight(6, 6))

	badge := float32(18)
	bpos := pos.AddXY(fit.Width-badge-5, 5)
	t.badgeBg.Move(bpos)
	t.badgeBg.Resize(fyne.NewSquareSize(badge))
	t.badgeIcon.Move(bpos.AddXY(4, 4))
	t.badgeIcon.Resize(fyne.NewSquareSize(badge - 8))
	apos := pos.AddXY(5, 5)
	t.aiBg.Move(apos)
	t.aiBg.Resize(fyne.NewSquareSize(badge))
	t.aiIcon.Move(apos.AddXY(3, 3))
	t.aiIcon.Resize(fyne.NewSquareSize(badge - 6))

	// The similar badge: a stack icon and the group's size, or COPY.
	ts := t.simText.MinSize()
	cw, ch := ts.Width+10, float32(16)
	if !t.simIcon.Hidden {
		cw += 15
	}
	cpos := pos.AddXY(5, fit.Height-ch-5)
	t.simBg.Move(cpos)
	t.simBg.Resize(fyne.NewSize(cw, ch))
	x := cpos.X + 5
	if !t.simIcon.Hidden {
		t.simIcon.Move(fyne.NewPos(x, cpos.Y+2))
		t.simIcon.Resize(fyne.NewSquareSize(12))
		x += 15
	}
	t.simText.Move(fyne.NewPos(x, cpos.Y+(ch-ts.Height)/2))
	t.simText.Resize(ts)

	captionY := float32(thumbPad + thumbH + 6)
	t.name.Move(fyne.NewPos(thumbPad+2, captionY))
	t.name.Resize(t.name.MinSize())
	star := float32(10)
	for i, s := range t.stars {
		s.Move(fyne.NewPos(size.Width-thumbPad-2-float32(5-i)*(star+2), captionY+3))
		s.Resize(fyne.NewSquareSize(star))
	}
}

func (r *thumbRenderer) Refresh() {
	r.Layout(r.t.Size())
	for _, o := range r.objs {
		o.Refresh()
	}
}

func (r *thumbRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *thumbRenderer) Destroy()                     {}

// ---- progress --------------------------------------------------------------

// progressBar is a thin bar showing how much of the folder is picked (green)
// and rejected (red).
type progressBar struct {
	widget.BaseWidget
	picks, rejects, total int
	track, pick, reject   *canvas.Rectangle
}

func newProgressBar() *progressBar {
	p := &progressBar{
		track:  canvas.NewRectangle(colSurface),
		pick:   canvas.NewRectangle(colPick),
		reject: canvas.NewRectangle(colReject),
	}
	p.ExtendBaseWidget(p)
	return p
}

func (p *progressBar) Set(picks, rejects, total int) {
	p.picks, p.rejects, p.total = picks, rejects, total
	p.Refresh()
}

func (p *progressBar) CreateRenderer() fyne.WidgetRenderer { return &progressRenderer{p} }

type progressRenderer struct{ p *progressBar }

func (r *progressRenderer) MinSize() fyne.Size { return fyne.NewSize(0, 3) }
func (r *progressRenderer) Layout(size fyne.Size) {
	p := r.p
	p.track.Resize(size)
	if p.total == 0 {
		p.pick.Resize(fyne.Size{})
		p.reject.Resize(fyne.Size{})
		return
	}
	unit := size.Width / float32(p.total)
	p.pick.Resize(fyne.NewSize(unit*float32(p.picks), size.Height))
	p.reject.Move(fyne.NewPos(unit*float32(p.picks), 0))
	p.reject.Resize(fyne.NewSize(unit*float32(p.rejects), size.Height))
}
func (r *progressRenderer) Refresh() {
	r.Layout(r.p.Size())
	canvas.Refresh(r.p)
}
func (r *progressRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.p.track, r.p.pick, r.p.reject}
}
func (r *progressRenderer) Destroy() {}

// ---- interaction ---------------------------------------------------------

// tapArea is an invisible layer that reports double-taps and drags.
type tapArea struct {
	widget.BaseWidget
	onDoubleTap func(fyne.Position)
	onDrag      func(fyne.Delta)
}

func newTapArea(onDoubleTap func(fyne.Position), onDrag func(fyne.Delta)) *tapArea {
	t := &tapArea{onDoubleTap: onDoubleTap, onDrag: onDrag}
	t.ExtendBaseWidget(t)
	return t
}

func (t *tapArea) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(canvas.NewRectangle(color.Transparent))
}

func (t *tapArea) DoubleTapped(e *fyne.PointEvent) {
	if t.onDoubleTap != nil {
		t.onDoubleTap(e.Position)
	}
}

func (t *tapArea) Dragged(e *fyne.DragEvent) {
	if t.onDrag != nil {
		t.onDrag(e.Dragged)
	}
}

func (t *tapArea) DragEnd() {}

// ---- animated overlays ---------------------------------------------------

// flash pops a big check or cross over the photo when it is marked.
type flash struct {
	layer  *fyne.Container
	circle *canvas.Circle
	icon   *canvas.Image
	anim   *fyne.Animation
}

func newFlash() *flash {
	f := &flash{circle: canvas.NewCircle(color.Transparent), icon: canvas.NewImageFromResource(nil)}
	f.layer = container.NewWithoutLayout(f.circle, f.icon)
	f.circle.Hide()
	f.icon.Hide()
	return f
}

func (f *flash) play(icon fyne.Resource, c color.NRGBA) {
	if f.anim != nil {
		f.anim.Stop()
	}
	f.icon.Resource = icon
	f.anim = fyne.NewAnimation(420*time.Millisecond, func(t float32) {
		size := f.layer.Size()
		d := 84 + 40*t
		f.circle.Move(fyne.NewPos((size.Width-d)/2, (size.Height-d)/2))
		f.circle.Resize(fyne.NewSquareSize(d))
		f.circle.FillColor = withAlpha(c, uint8(0xe0*(1-t)))
		id := d * 0.45
		f.icon.Move(fyne.NewPos((size.Width-id)/2, (size.Height-id)/2))
		f.icon.Resize(fyne.NewSquareSize(id))
		f.icon.Translucency = float64(t)
		f.circle.Hidden, f.icon.Hidden = t >= 1, t >= 1
		f.circle.Refresh()
		f.icon.Refresh()
	})
	f.anim.Curve = fyne.AnimationEaseOut
	f.anim.Start()
}

// toast shows a short message that fades out by itself.
type toast struct {
	layer *fyne.Container
	box   *fyne.Container
	bg    *canvas.Rectangle
	msg   *canvas.Text
	anim  *fyne.Animation
}

func newToast() *toast {
	t := &toast{msg: text("", colText, 13, false), bg: roundedRect(colRaised, 18)}
	t.bg.StrokeColor = colBorder
	t.bg.StrokeWidth = 1
	t.box = container.NewStack(t.bg, container.New(layout.NewCustomPaddedLayout(9, 9, 18, 18), t.msg))
	t.layer = container.NewWithoutLayout(t.box)
	t.box.Hide()
	return t
}

func (t *toast) show(msg string) {
	if t.anim != nil {
		t.anim.Stop()
	}
	t.msg.Text = msg
	t.anim = fyne.NewAnimation(2600*time.Millisecond, func(p float32) {
		alpha := float32(1)
		switch {
		case p < 0.06:
			alpha = p / 0.06
		case p > 0.8:
			alpha = (1 - p) / 0.2
		}
		size, min := t.layer.Size(), t.box.MinSize()
		t.box.Resize(min)
		t.box.Move(fyne.NewPos((size.Width-min.Width)/2, size.Height-min.Height-112+8*(1-alpha)))
		t.bg.FillColor = withAlpha(colRaised, uint8(0xf0*alpha))
		t.bg.StrokeColor = withAlpha(colBorder, uint8(0xff*alpha))
		t.msg.Color = withAlpha(colText, uint8(0xff*alpha))
		t.box.Hidden = p >= 1
		t.box.Refresh()
	})
	t.anim.Curve = fyne.AnimationLinear
	t.anim.Start()
}
