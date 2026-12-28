package ui

// The pixel work for aiGlow, kept free of Fyne so it is easy to test.

import (
	"image"
	"image/color"
	"math"
)

const (
	glowLine  = 2.0 // the line's width, just outside the photo's edge, in canvas units
	glowOut   = 7   // how far the line and its faint glow reach beyond the photo
	glowIn    = 1   // the strips overlap the photo this much, for clean edges
	glowSteps = 8   // alpha table entries per canvas unit
)

// glowStops is the colour wheel: a saturated rainbow, a little brighter than
// pure hues so it reads as light rather than paint.
var glowStops = []color.NRGBA{
	{R: 0x4d, G: 0x7c, B: 0xff, A: 0xff}, // blue
	{R: 0x9b, G: 0x5c, B: 0xff, A: 0xff}, // violet
	{R: 0xff, G: 0x4f, B: 0xd8, A: 0xff}, // magenta
	{R: 0xff, G: 0x6b, B: 0x6b, A: 0xff}, // coral
	{R: 0xff, G: 0xa5, B: 0x3d, A: 0xff}, // orange
	{R: 0xff, G: 0xe1, B: 0x4d, A: 0xff}, // yellow
	{R: 0x4b, G: 0xe3, B: 0x7a, A: 0xff}, // green
	{R: 0x3c, G: 0xd7, B: 0xff, A: 0xff}, // cyan
}

// glowWheel is glowStops blended into a smooth, looping lookup table.
var glowWheel = func() [512]color.NRGBA {
	var wheel [512]color.NRGBA
	n := len(glowStops)
	for i := range wheel {
		f := float64(i) / float64(len(wheel)) * float64(n)
		a, b := glowStops[int(f)%n], glowStops[(int(f)+1)%n]
		k := f - math.Floor(f)
		k = k * k * (3 - 2*k) // ease between stops so they don't band
		mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*k + 0.5) }
		wheel[i] = color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 0xff}
	}
	return wheel
}()

// glowAlpha tabulates the line's opacity against the distance from the
// photo's edge (negative inside it): a solid line just outside the photo,
// never over it, then a faint glow dying away within a few units. Everything
// is scaled by level as it fades in and out. buf is reused.
func glowAlpha(buf []float64, level float64) []float64 {
	n := (glowOut + glowIn) * glowSteps
	if len(buf) != n {
		buf = make([]float64, n)
	}
	level = level * level * (3 - 2*level)
	const glow = 0.3 // the glow's opacity where it leaves the line
	for i := range buf {
		d := float64(i)/glowSteps - glowIn
		var a float64
		switch {
		case d < 0: // the photo itself
			a = 0
		case d <= glowLine:
			a = 1
		case d <= glowLine+0.5: // soften the line's outer edge
			a = 1 - (1-glow)*(d-glowLine)/0.5
		default:
			a = glow * math.Exp(-(d-glowLine-0.5)/1.6) * math.Min(1, (glowOut-d)/1.5)
		}
		buf[i] = math.Max(0, a) * level
	}
	return buf
}

// drawGlow paints the line into img, whose top-left pixel sits at (ox, oy)
// in canvas units with each pixel sx by sy units. frame is the photo's
// rectangle (x0, y0, x1, y1). Colour comes from the angle around the photo's
// centre, so the rainbow wraps around the frame and flows with phase, and a
// brighter sheen travels round the frame a little faster, which is what
// reads as "working".
func drawGlow(img *image.NRGBA, ox, oy, sx, sy float64, frame [4]float64, phase float64, alpha []float64) {
	x0, y0, x1, y1 := frame[0], frame[1], frame[2], frame[3]
	cx, cy := (x0+x1)/2, (y0+y1)/2
	// Stretch the angle to the photo's shape so the colours move evenly
	// along a wide frame instead of racing round the short sides.
	aspect := (x1 - x0) / math.Max(1, y1-y0)
	sheen := math.Mod(phase*3, 1) // where the sheen is, as a fraction of a turn
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for py := 0; py < h; py++ {
		gy := oy + (float64(py)+0.5)*sy
		row := img.Pix[py*img.Stride : py*img.Stride+w*4]
		for px := 0; px < w; px++ {
			gx := ox + (float64(px)+0.5)*sx
			i := int((edgeDistance(gx, gy, x0, y0, x1, y1) + glowIn) * glowSteps)
			p := row[px*4 : px*4+4 : px*4+4]
			if i < 0 || i >= len(alpha) || alpha[i] < 0.004 {
				p[3] = 0
				continue
			}
			at := fastAtan2((gy-cy)*aspect, gx-cx) / (2 * math.Pi) // -0.5 to 0.5
			turn := at + phase
			c := glowWheel[int((turn-math.Floor(turn))*float64(len(glowWheel)))%len(glowWheel)]
			if dist := math.Abs(math.Mod(at-sheen+1.5, 1) - 0.5); dist < sheenWidth {
				k := 1 - dist/sheenWidth
				c = sheenMix(c, 0.55*k*k)
			}
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, uint8(math.Min(1, alpha[i])*255+0.5)
		}
	}
}

const sheenWidth = 0.07 // half the sheen's length, as a fraction of a turn

// sheenMix lightens c towards white by t.
func sheenMix(c color.NRGBA, t float64) color.NRGBA {
	m := func(v uint8) uint8 { return uint8(float64(v) + (255-float64(v))*t + 0.5) }
	return color.NRGBA{R: m(c.R), G: m(c.G), B: m(c.B), A: c.A}
}

// fastAtan2 is math.Atan2 to within about 0.1°, several times faster;
// plenty for picking a colour.
func fastAtan2(y, x float64) float64 {
	ax, ay := math.Abs(x), math.Abs(y)
	if ax == 0 && ay == 0 {
		return 0
	}
	a := min(ax, ay) / max(ax, ay)
	s := a * a
	r := ((-0.0464964749*s+0.15931422)*s-0.327622764)*s*a + a
	if ay > ax {
		r = math.Pi/2 - r
	}
	if x < 0 {
		r = math.Pi - r
	}
	if y < 0 {
		r = -r
	}
	return r
}

// edgeDistance is how far (x, y) lies outside the rectangle, or minus how
// far inside it. Outside a corner it is the distance to the corner, which
// rounds the glow there.
func edgeDistance(x, y, x0, y0, x1, y1 float64) float64 {
	dx := max(x0-x, x-x1, 0)
	dy := max(y0-y, y-y1, 0)
	if dx > 0 || dy > 0 {
		return math.Sqrt(dx*dx + dy*dy)
	}
	return -min(x-x0, x1-x, y-y0, y1-y)
}
