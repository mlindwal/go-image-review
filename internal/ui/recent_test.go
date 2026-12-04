package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/mlindwal/go-image-review/internal/library"
)

func TestWithRecent(t *testing.T) {
	now := time.Now()
	list := []recentFolder{{Dir: "/a", Last: "a1.jpg"}, {Dir: "/b", Last: "b7.jpg"}}

	list = withRecent(list, "/b", now)
	if list[0].Dir != "/b" || list[0].Last != "b7.jpg" || !list[0].Opened.Equal(now) || len(list) != 2 {
		t.Errorf("reopening /b: %+v", list)
	}

	for i := range 10 {
		list = withRecent(list, fmt.Sprintf("/new%d", i), now)
	}
	if len(list) != maxRecent || list[0].Dir != "/new9" {
		t.Errorf("after many opens: %d entries, first %s", len(list), list[0].Dir)
	}

	if got := withoutRecent([]recentFolder{{Dir: "/a"}, {Dir: "/b"}}, "/a"); len(got) != 1 || got[0].Dir != "/b" {
		t.Errorf("withoutRecent = %+v", got)
	}
}

func TestResumePosition(t *testing.T) {
	test.NewTempApp(t)
	dir := t.TempDir()
	for _, n := range []string{"a.jpg", "b.jpg", "c.jpg"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := library.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	r := newReviewer(test.NewWindow(nil))
	r.setRecent(withRecent(nil, dir, time.Now()))
	if p := r.resumePoint(lib); p != nil {
		t.Errorf("fresh folder resumes at %s", p.Name)
	}

	r.lib = lib
	r.rememberPosition("b.jpg")
	r.rememberPosition("c.jpg") // only the last one counts
	r.flushPosition()
	if p := r.resumePoint(lib); p == nil || p.Name != "c.jpg" {
		t.Errorf("resume point = %v, want c.jpg", p)
	}

	// A photo that has since been moved away is ignored.
	os.Remove(filepath.Join(dir, "c.jpg"))
	lib, _ = library.Open(dir)
	if p := r.resumePoint(lib); p != nil {
		t.Errorf("resumes at missing photo %s", p.Name)
	}
}

func TestHumanSince(t *testing.T) {
	now := time.Date(2026, 10, 25, 12, 0, 0, 0, time.UTC)
	for ago, want := range map[time.Duration]string{
		10 * time.Second:    "just now",
		5 * time.Minute:     "5 min ago",
		3 * time.Hour:       "3 h ago",
		30 * time.Hour:      "yesterday",
		4 * 24 * time.Hour:  "4 days ago",
		90 * 24 * time.Hour: "27 Jul 2026",
	} {
		if got := humanSince(now.Add(-ago), now); got != want {
			t.Errorf("humanSince(-%v) = %q, want %q", ago, got, want)
		}
	}
}

func TestShortenMiddle(t *testing.T) {
	if got := shortenMiddle("~/Pictures/shoot", 60); got != "~/Pictures/shoot" {
		t.Errorf("short path changed: %q", got)
	}
	got := shortenMiddle("/Volumes/SD_CARD/DCIM/100MSDCF/some/very/deep/folder/structure/2026", 30)
	if len([]rune(got)) != 30 || got[:5] != "/Volu" || got[len(got)-4:] != "2026" {
		t.Errorf("shortenMiddle = %q", got)
	}
}
