package ui

import (
	"image"
	"math"
	"testing"
)

func TestEdgeDistance(t *testing.T) {
	tests := []struct{ x, y, want float64 }{
		{50, 50, -40}, // centre of a 100x80 frame at (0, 10)
		{-5, 50, 5},   // left of it
		{0, 50, 0},    // on the edge
		{2, 50, -2},   // just inside
		{-3, 6, 5},    // outside the top-left corner: 3-4-5
		{103, 94, 5},  // outside the bottom-right corner
		{50, 12.5, -2.5},
	}
	for _, tt := range tests {
		if got := edgeDistance(tt.x, tt.y, 0, 10, 100, 90); got != tt.want {
			t.Errorf("edgeDistance(%v, %v) = %v, want %v", tt.x, tt.y, got, tt.want)
		}
	}
}

func TestDrawGlow(t *testing.T) {
	// A 200x100 photo at (50, 50); paint the whole area around it.
	frame := [4]float64{50, 50, 250, 150}
	img := image.NewNRGBA(image.Rect(0, 0, 300, 200))
	drawGlow(img, 0, 0, 1, 1, frame, 0, glowAlpha(nil, 1))

	a := func(x, y int) uint8 { return img.NRGBAAt(x, y).A }
	if a(48, 100) != 255 || a(150, 48) != 255 || a(251, 100) != 255 {
		t.Errorf("the line just outside the edge should be opaque: %d, %d, %d", a(48, 100), a(150, 48), a(251, 100))
	}
	if a(50, 100) != 0 || a(150, 50) != 0 || a(150, 100) != 0 {
		t.Error("the line must not cover the photo")
	}
	if a(44, 100) == 0 || a(44, 100) >= a(46, 100) || a(46, 100) == 255 {
		t.Errorf("the glow should fade outwards: %d at 3.5 units, %d at 5.5", a(46, 100), a(44, 100))
	}
	if a(50-glowOut-1, 100) != 0 || a(0, 0) != 0 {
		t.Error("nothing should be drawn beyond the glow")
	}
	if img.NRGBAAt(48, 100) == img.NRGBAAt(251, 100) {
		t.Error("opposite sides should have different colours")
	}

	faded := image.NewNRGBA(img.Rect)
	drawGlow(faded, 0, 0, 1, 1, frame, 0, glowAlpha(nil, 0.5))
	if fa := faded.NRGBAAt(48, 100).A; fa == 0 || fa == 255 {
		t.Errorf("half faded in should be partly transparent, alpha %d", fa)
	}
}

func TestFastAtan2(t *testing.T) {
	for i := 0; i < 3600; i++ {
		angle := float64(i)/3600*2*math.Pi - math.Pi
		for _, r := range []float64{0.01, 1, 900} {
			y, x := r*math.Sin(angle), r*math.Cos(angle)
			if d := math.Abs(fastAtan2(y, x) - math.Atan2(y, x)); d > 0.002 && d < 2*math.Pi-0.002 {
				t.Fatalf("fastAtan2(%v, %v) is off by %v rad", y, x, d)
			}
		}
	}
}

// BenchmarkGlowFrame paints the four strips of one frame around a photo as
// large as the viewer gets on a big screen, at 2x (Retina) resolution.
func BenchmarkGlowFrame(b *testing.B) {
	const x, y, w, h = 60.0, 60.0, 1500.0, 1000.0
	o, in := float64(glowOut), float64(glowIn)
	strips := [][4]float64{
		{x - o, y - o, w + 2*o, o + in},
		{x - o, y + h - in, w + 2*o, o + in},
		{x - o, y + in, o + in, h - 2*in},
		{x + w - in, y + in, o + in, h - 2*in},
	}
	var imgs []*image.NRGBA
	for _, s := range strips {
		imgs = append(imgs, image.NewNRGBA(image.Rect(0, 0, int(2*s[2]), int(2*s[3]))))
	}
	alpha := glowAlpha(nil, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for j, s := range strips {
			drawGlow(imgs[j], s[0], s[1], 0.5, 0.5, [4]float64{x, y, x + w, y + h}, float64(i)/100, alpha)
		}
	}
}
