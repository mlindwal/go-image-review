package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// btnKind is a button's role, which decides how it looks.
type btnKind int

const (
	btnNormal     btnKind = iota // raised grey
	btnPrimary                   // amber: the one main action in a view or dialog
	btnQuiet                     // no chrome until hovered: icons in bars, secondary actions
	btnTintPick                  // a green wash: acting on picks
	btnTintReject                // a red wash: acting on rejects
	btnTintAI                    // an amber wash: the AI review
	btnPickOn                    // solid green: this photo is a pick
	btnRejectOn                  // solid red: this photo is a reject
	btnSegment                   // an unselected option in a segmented control
	btnSegmentOn                 // the selected option
)

const (
	btnHeight = 32
	btnRadius = 8
	btnIcon   = 16
	btnGap    = 6 // between icon and text
	btnText   = 13
)

// pushButton is the app's button. It draws a hairline border, a faint
// highlight along its top edge and hover and pressed states, and can show a
// quieter second label (a count, a progress) after its text. It never takes
// keyboard focus, so the single-key shortcuts keep working after a click.
type pushButton struct {
	widget.DisableableWidget
	Text     string
	Detail   string // shown after Text in a quieter colour
	Icon     fyne.Resource
	Kind     btnKind
	Height   float32 // 0 means btnHeight
	OnTapped func()

	hovered, pressed bool
}

func newButton(text string, icon fyne.Resource, kind btnKind, tapped func()) *pushButton {
	b := &pushButton{Text: text, Icon: icon, Kind: kind, OnTapped: tapped}
	b.ExtendBaseWidget(b)
	return b
}

func (b *pushButton) SetText(s string) {
	if s != b.Text {
		b.Text = s
		b.Refresh()
	}
}

func (b *pushButton) SetDetail(s string) {
	if s != b.Detail {
		b.Detail = s
		b.Refresh()
	}
}

func (b *pushButton) SetIcon(res fyne.Resource) {
	b.Icon = res
	b.Refresh()
}

func (b *pushButton) SetKind(k btnKind) {
	if k != b.Kind {
		b.Kind = k
		b.Refresh()
	}
}

func (b *pushButton) Tapped(*fyne.PointEvent) {
	if !b.Disabled() && b.OnTapped != nil {
		b.OnTapped()
	}
}

func (b *pushButton) MouseIn(*desktop.MouseEvent)    { b.hovered = true; b.Refresh() }
func (b *pushButton) MouseMoved(*desktop.MouseEvent) {}
func (b *pushButton) MouseOut()                      { b.hovered, b.pressed = false, false; b.Refresh() }
func (b *pushButton) MouseDown(*desktop.MouseEvent)  { b.pressed = true; b.Refresh() }
func (b *pushButton) MouseUp(*desktop.MouseEvent)    { b.pressed = false; b.Refresh() }

func (b *pushButton) Cursor() desktop.Cursor {
	if b.Disabled() {
		return desktop.DefaultCursor
	}
	return desktop.PointerCursor
}

func (b *pushButton) height() float32 {
	if b.Height > 0 {
		return b.Height
	}
	return btnHeight
}

func (b *pushButton) padX() float32 {
	if b.Kind == btnSegment || b.Kind == btnSegmentOn {
		return 11
	}
	return 13
}

// btnLook is how a button is drawn in its current state.
type btnLook struct {
	fill, stroke  color.Color
	text, detail  color.Color
	shine         bool // a faint highlight along the top edge
	onColour      bool // drawn on a coloured fill: icons go dark
	disabledIcons bool
}

var (
	colOnColour = rgb(0x17, 0x15, 0x11) // text and icons on amber, green or red
	white       = func(a uint8) color.Color { return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: a} }
)

// mix blends c towards to by t (0-1).
func mix(c, to color.NRGBA, t float64) color.NRGBA {
	m := func(a, b uint8) uint8 { return uint8(float64(a) + (float64(b)-float64(a))*t + 0.5) }
	return color.NRGBA{R: m(c.R, to.R), G: m(c.G, to.G), B: m(c.B, to.B), A: m(c.A, to.A)}
}

func (b *pushButton) look() btnLook {
	if b.Disabled() {
		stroke := color.Color(colRaised)
		if b.Kind == btnQuiet || b.Kind == btnSegment {
			stroke = color.Transparent
		}
		return btnLook{fill: color.Transparent, stroke: stroke, text: colDisabled, detail: colDisabled, disabledIcons: true}
	}
	// state picks a value for at rest, hovered and pressed.
	state := func(rest, hover, press color.Color) color.Color {
		switch {
		case b.pressed:
			return press
		case b.hovered:
			return hover
		}
		return rest
	}
	black := rgb(0, 0, 0)
	solid := func(c color.NRGBA) btnLook {
		return btnLook{
			fill:   state(c, mix(c, rgb(0xff, 0xff, 0xff), 0.12), mix(c, black, 0.12)),
			stroke: mix(c, rgb(0xff, 0xff, 0xff), 0.2),
			text:   colOnColour, detail: withAlpha(colOnColour, 0xa8),
			shine: true, onColour: true,
		}
	}
	tint := func(c color.NRGBA) btnLook {
		return btnLook{
			fill:   state(withAlpha(c, 0x24), withAlpha(c, 0x36), withAlpha(c, 0x18)),
			stroke: withAlpha(c, 0x66),
			text:   colText, detail: colMuted,
		}
	}
	switch b.Kind {
	case btnPrimary:
		return solid(colAccent)
	case btnPickOn:
		return solid(colPick)
	case btnRejectOn:
		return solid(colReject)
	case btnTintPick:
		return tint(colPick)
	case btnTintReject:
		return tint(colReject)
	case btnTintAI:
		return tint(colAccent)
	case btnQuiet:
		return btnLook{fill: state(color.Transparent, white(0x12), white(0x20)), stroke: color.Transparent,
			text: colText, detail: colMuted}
	case btnSegment:
		text := color.Color(colMuted)
		if b.hovered {
			text = colText
		}
		return btnLook{fill: state(color.Transparent, white(0x0d), white(0x18)), stroke: color.Transparent,
			text: text, detail: rgb(0x85, 0x85, 0x85)}
	case btnSegmentOn:
		return btnLook{fill: rgb(0x54, 0x54, 0x54), stroke: rgb(0x64, 0x64, 0x64),
			text: colText, detail: colMuted, shine: true}
	}
	return btnLook{ // btnNormal
		fill:   state(colButton, rgb(0x50, 0x50, 0x50), rgb(0x3c, 0x3c, 0x3c)),
		stroke: rgb(0x57, 0x57, 0x57),
		text:   colText, detail: colMuted, shine: !b.pressed,
	}
}

func (b *pushButton) CreateRenderer() fyne.WidgetRenderer {
	r := &buttonRenderer{
		b:      b,
		bg:     canvas.NewRectangle(color.Transparent),
		shine:  canvas.NewRectangle(color.Transparent),
		icon:   canvas.NewImageFromResource(nil),
		label:  canvas.NewText("", colText),
		detail: canvas.NewText("", colMuted),
	}
	r.bg.CornerRadius = btnRadius
	r.bg.StrokeWidth = 1
	r.icon.FillMode = canvas.ImageFillContain
	r.label.TextSize, r.detail.TextSize = btnText, btnText
	r.label.FontSource, r.detail.FontSource = fontMedium, fontRegular
	r.objs = []fyne.CanvasObject{r.bg, r.shine, r.icon, r.label, r.detail}
	r.Refresh()
	return r
}

type buttonRenderer struct {
	b      *pushButton
	bg     *canvas.Rectangle
	shine  *canvas.Rectangle
	icon   *canvas.Image
	label  *canvas.Text
	detail *canvas.Text
	objs   []fyne.CanvasObject
}

// contentWidth is the width of the icon and labels side by side.
func (r *buttonRenderer) contentWidth() float32 {
	b := r.b
	w := float32(0)
	add := func(x float32, gap float32) {
		if w > 0 {
			w += gap
		}
		w += x
	}
	if b.Icon != nil {
		add(btnIcon, 0)
	}
	if b.Text != "" {
		add(r.label.MinSize().Width, btnGap)
	}
	if b.Detail != "" {
		add(r.detail.MinSize().Width, 5)
	}
	return w
}

func (r *buttonRenderer) MinSize() fyne.Size {
	h := r.b.height()
	if r.b.Text == "" && r.b.Detail == "" {
		return fyne.NewSize(h, h) // a square icon button
	}
	return fyne.NewSize(r.contentWidth()+2*r.b.padX(), h)
}

func (r *buttonRenderer) Layout(size fyne.Size) {
	b := r.b
	r.bg.Move(fyne.NewPos(0, 0))
	r.bg.Resize(size)
	r.shine.Move(fyne.NewPos(btnRadius, 1))
	r.shine.Resize(fyne.NewSize(max(0, size.Width-2*btnRadius), 1))

	x := (size.Width - r.contentWidth()) / 2
	if b.Icon != nil {
		r.icon.Move(fyne.NewPos(x, (size.Height-btnIcon)/2))
		r.icon.Resize(fyne.NewSquareSize(btnIcon))
		x += btnIcon + btnGap
	}
	for _, t := range []*canvas.Text{r.label, r.detail} {
		if t.Text == "" {
			continue
		}
		ts := t.MinSize()
		t.Move(fyne.NewPos(x, (size.Height-ts.Height)/2))
		t.Resize(ts)
		x += ts.Width + 5
	}
}

func (r *buttonRenderer) Refresh() {
	b, l := r.b, r.b.look()
	r.bg.FillColor, r.bg.StrokeColor = l.fill, l.stroke
	r.shine.FillColor = color.Transparent
	if l.shine {
		r.shine.FillColor = white(0x1e)
	}
	r.label.Text, r.label.Color = b.Text, l.text
	r.detail.Text, r.detail.Color = b.Detail, l.detail
	r.icon.Hidden = b.Icon == nil
	switch {
	case b.Icon == nil:
	case l.disabledIcons:
		r.icon.Resource = theme.NewDisabledResource(b.Icon)
	case l.onColour:
		r.icon.Resource = theme.NewColoredResource(b.Icon, theme.ColorNameForegroundOnPrimary)
	default:
		r.icon.Resource = b.Icon
	}
	r.Layout(b.Size())
	for _, o := range r.objs {
		o.Refresh()
	}
}

func (r *buttonRenderer) Objects() []fyne.CanvasObject { return r.objs }
func (r *buttonRenderer) Destroy()                     {}
