package dupes

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// scene draws a test picture: a few soft blobs on a gradient, shifted by
// (dx, dy) pixels, brightened by gain and with some noise, like a burst
// frame of the same subject.
func scene(seed uint64, w, h int, dx, dy, gain float64, noise float64) *image.RGBA {
	rng := rand.New(rand.NewPCG(seed, 1))
	type blob struct{ x, y, r, v float64 }
	var blobs []blob
	for range 6 {
		blobs = append(blobs, blob{rng.Float64() * float64(w), rng.Float64() * float64(h),
			float64(w) * (0.08 + 0.15*rng.Float64()), 60 + 140*rng.Float64()})
	}
	slope := rng.Float64()*2 - 1
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	n := rand.New(rand.NewPCG(seed+99, uint64(dx*7+dy*13+gain*100)))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)-dx, float64(y)-dy
			v := 90 + 50*slope*fx/float64(w) + 40*fy/float64(h)
			for _, b := range blobs {
				d := math.Hypot(fx-b.x, fy-b.y) / b.r
				v += b.v * math.Exp(-d*d)
			}
			v = v*gain + noise*(n.Float64()*2-1)
			c := uint8(max(0, min(255, v)))
			img.Set(x, y, color.RGBA{c, uint8(max(0, min(255, v*0.9))), uint8(max(0, min(255, v*0.8))), 255})
		}
	}
	return img
}

// letterbox puts img in the middle of a black frame, as camera thumbnails
// of 3:2 photos in a 4:3 box do.
func letterbox(img image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range out.Pix {
		if i%4 == 3 {
			out.Pix[i] = 255
		}
	}
	b := img.Bounds()
	ox, oy := (w-b.Dx())/2, (h-b.Dy())/2
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			out.Set(ox+x, oy+y, img.At(x, y))
		}
	}
	return out
}

func TestHashTellsShotsApart(t *testing.T) {
	base := HashImage(scene(1, 160, 106, 0, 0, 1, 0))
	burst := []Hash{
		HashImage(scene(1, 160, 106, 2, 1, 1, 4)),     // camera moved a little
		HashImage(scene(1, 160, 106, -1, 2, 1.08, 6)), // and the exposure changed
		HashImage(letterbox(scene(1, 160, 106, 1, 0, 1, 3), 160, 120)),
	}
	for i, h := range burst {
		if d := Distance(base, h); d > MaxDistance {
			t.Errorf("burst frame %d is %d bits away, want at most %d", i, d, MaxDistance)
		}
	}
	for seed := uint64(2); seed < 12; seed++ {
		if d := Distance(base, HashImage(scene(seed, 160, 106, 0, 0, 1, 0))); d <= MaxDistance {
			t.Errorf("a different scene (seed %d) is only %d bits away", seed, d)
		}
	}
}

func TestGroup(t *testing.T) {
	t0 := time.Date(2026, 9, 16, 10, 0, 0, 0, time.UTC)
	a := HashImage(scene(1, 160, 106, 0, 0, 1, 0))
	a2 := HashImage(scene(1, 160, 106, 2, 1, 1, 4))
	b := HashImage(scene(5, 160, 106, 0, 0, 1, 0))
	items := []Item{
		{a, t0, 100},                       // 0: a burst...
		{a2, t0.Add(1 * time.Second), 101}, // 1: ...of two frames
		{b, t0.Add(30 * time.Second), 200}, // 2: something else
		{a2, t0.Add(time.Hour), 102},       // 3: the same view an hour later: not a duplicate
		{b, t0.Add(30 * time.Second), 200}, // 4: an identical copy of 2
		{a, time.Time{}, 300},              // 5: undated, matching 0: only compared with undated photos
		{a, time.Time{}, 301},              // 6: an undated near-copy of 5
	}
	asked := 0
	sets := Group(items, func(i, j int) bool {
		asked++
		return (i == 2 && j == 4) || (i == 4 && j == 2)
	})
	want := []struct {
		members, copies []int
	}{
		{[]int{5, 6}, nil}, // undated photos sort first
		{[]int{0, 1}, nil},
		{[]int{2, 4}, []int{2, 4}},
	}
	if len(sets) != len(want) {
		t.Fatalf("got %d sets, want %d: %+v", len(sets), len(want), sets)
	}
	for i, w := range want {
		got := sets[i]
		if len(got.Members) != len(w.members) || len(got.Copies) != len(w.copies) {
			t.Errorf("set %d = %+v, want %v with copies %v", i, got, w.members, w.copies)
			continue
		}
		for k := range w.members {
			if got.Members[k] != w.members[k] {
				t.Errorf("set %d = %+v, want %v", i, got, w.members)
				break
			}
		}
	}
	if asked != 1 {
		t.Errorf("compared file contents %d times, want only for the one same-size pair", asked)
	}
}

func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	big := make([]byte, 200<<10) // spans several read buffers
	for i := range big {
		big[i] = byte(i * 7)
	}
	other := append([]byte(nil), big...)
	other[len(other)-1]++
	a, b, c := write("a", big), write("b", big), write("c", other)
	short := write("d", big[:1000])
	if !SameFile(a, b) {
		t.Error("identical files reported different")
	}
	if SameFile(a, c) || SameFile(a, short) || SameFile(short, a) {
		t.Error("different files reported identical")
	}
	if SameFile(a, filepath.Join(dir, "missing")) {
		t.Error("a missing file reported identical")
	}
}
