package ui

import (
	"image"
	"math"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// aiGlow is the animated line around the photo while the AI is looking at
// it: a crisp rainbow line hugging the frame with a faint glow, its colours
// flowing round the photo and a brighter sheen travelling along it.
//
// It is drawn as four thin raster strips along the edges, at the screen's
// full resolution so the line stays sharp, and each frame only repaints
// those strips. The pixel work is in glow_paint.go.
type aiGlow struct {
	layer  *fyne.Container
	strips [4]*canvas.Raster // top, bottom, left, right
	bufs   [4]*image.NRGBA
	frame  func() (fyne.Position, fyne.Size, bool) // where the photo is drawn

	on        bool
	pos       fyne.Position // the photo's rectangle, in layer coordinates
	size      fyne.Size
	level     float64 // 0-1 as it fades in and out
	phase     float64 // 0-1 around the colour wheel
	alpha     []float64
	anim      *fyne.Animation
	lastTick  time.Time
	lastPaint time.Time
}

const (
	glowTurn  = 6 * time.Second        // one trip of the colours around the photo
	glowFade  = 400 * time.Millisecond // fading in or out
	glowFrame = 33 * time.Millisecond  // ~30 fps is plenty for a slow shimmer
)

func newAIGlow(frame func() (fyne.Position, fyne.Size, bool)) *aiGlow {
	g := &aiGlow{frame: frame}
	objs := make([]fyne.CanvasObject, len(g.strips))
	for i := range g.strips {
		g.strips[i] = canvas.NewRaster(func(w, h int) image.Image { return g.paint(i, w, h) })
		g.strips[i].Hide()
		objs[i] = g.strips[i]
	}
	g.layer = container.NewWithoutLayout(objs...)
	return g
}

// set turns the glow on or off. It fades rather than snapping.
func (g *aiGlow) set(on bool) {
	if on == g.on {
		return
	}
	g.on = on
	if on && g.anim == nil {
		g.lastTick = time.Now()
		g.anim = fyne.NewAnimation(time.Second, func(float32) { g.tick() })
		g.anim.RepeatCount = fyne.AnimationRepeatForever
		g.anim.Curve = fyne.AnimationLinear
		g.anim.Start()
	}
}

func (g *aiGlow) tick() {
	now := time.Now()
	dt := now.Sub(g.lastTick).Seconds()
	g.lastTick = now
	g.phase = math.Mod(g.phase+dt/glowTurn.Seconds(), 1)
	step := dt / glowFade.Seconds()
	if g.on {
		g.level = math.Min(1, g.level+step)
	} else {
		g.level = math.Max(0, g.level-step)
	}
	if g.level == 0 && !g.on {
		if g.anim != nil {
			g.anim.Stop()
			g.anim = nil
		}
		g.hide()
		return
	}
	if now.Sub(g.lastPaint) < glowFrame {
		return
	}
	g.lastPaint = now
	g.redraw()
}

// redraw places the strips around the photo, which may have moved (a new
// photo, a resized window, the dock shown or hidden), and repaints them.
func (g *aiGlow) redraw() {
	pos, size, ok := g.frame()
	if !ok || size.Width < 4*glowIn || size.Height < 4*glowIn {
		g.hide()
		return
	}
	g.pos, g.size = pos, size
	x, y, w, h := pos.X, pos.Y, size.Width, size.Height
	const o, in = float32(glowOut), float32(glowIn)
	rects := [4][4]float32{
		{x - o, y - o, w + 2*o, o + in},        // top, corners included
		{x - o, y + h - in, w + 2*o, o + in},   // bottom, corners included
		{x - o, y + in, o + in, h - 2*in},      // left
		{x + w - in, y + in, o + in, h - 2*in}, // right
	}
	g.alpha = glowAlpha(g.alpha, g.level)
	for i, rc := range rects {
		s := g.strips[i]
		s.Move(fyne.NewPos(rc[0], rc[1]))
		s.Resize(fyne.NewSize(rc[2], rc[3]))
		s.Show()
		s.Refresh()
	}
}

func (g *aiGlow) hide() {
	for _, s := range g.strips {
		s.Hide()
	}
}

// paint renders one strip, w by h pixels, reusing its buffer between frames.
func (g *aiGlow) paint(i, w, h int) image.Image {
	s := g.strips[i]
	spos, ssize := s.Position(), s.Size()
	w, h = max(1, w), max(1, h)
	img := g.bufs[i]
	if img == nil || img.Rect.Dx() != w || img.Rect.Dy() != h {
		img = image.NewNRGBA(image.Rect(0, 0, w, h))
		g.bufs[i] = img
	}
	if len(g.alpha) > 0 {
		x0, y0 := float64(g.pos.X), float64(g.pos.Y)
		drawGlow(img, float64(spos.X), float64(spos.Y),
			float64(ssize.Width)/float64(w), float64(ssize.Height)/float64(h),
			[4]float64{x0, y0, x0 + float64(g.size.Width), y0 + float64(g.size.Height)},
			g.phase, g.alpha)
	}
	return img
}
