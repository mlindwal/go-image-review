package library

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func touch(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenLibraryGroupsSidecars(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "IMG_0002.JPG", "IMG_0001.CR3", "IMG_0001.JPG", "IMG_0001.xmp",
		"IMG_0003.CR3", "notes.txt", ".hidden.jpg")

	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(lib.Photos) != 2 {
		t.Fatalf("got %d photos, want 2", len(lib.Photos))
	}
	if p := lib.Photos[0]; p.Name != "IMG_0001.JPG" || len(p.Sidecars) != 2 {
		t.Errorf("first photo = %+v, want IMG_0001.JPG with 2 sidecars", p)
	}
	if lib.Photos[1].Name != "IMG_0002.JPG" {
		t.Errorf("second photo = %s", lib.Photos[1].Name)
	}
	if lib.RawOnly != 1 {
		t.Errorf("RawOnly = %d, want 1", lib.RawOnly)
	}
}

func TestDecisionsPersist(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg", "b.jpg")

	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lib.Photos[0].Mark = Pick
	lib.Photos[1].Rating = 4
	if err := lib.Save(); err != nil {
		t.Fatal(err)
	}

	lib, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if lib.Photos[0].Mark != Pick || lib.Photos[1].Rating != 4 {
		t.Errorf("decisions not restored: %+v %+v", lib.Photos[0], lib.Photos[1])
	}
}

func TestMoveRejects(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg", "a.nef", "b.jpg")

	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lib.Photos[0].Mark = Reject
	moved, err := lib.Transfer(Reject, false)
	if err != nil || moved != 1 {
		t.Fatalf("Transfer = %d, %v", moved, err)
	}
	for _, n := range []string{"a.jpg", "a.nef"} {
		if _, err := os.Stat(filepath.Join(dir, rejectDir, n)); err != nil {
			t.Errorf("%s not in %s: %v", n, rejectDir, err)
		}
	}
	if len(lib.Photos) != 1 || lib.Photos[0].Name != "b.jpg" {
		t.Errorf("remaining photos = %+v", lib.Photos)
	}

	// The _rejected folder is not itself listed when reopening.
	lib, err = Open(dir)
	if err != nil || len(lib.Photos) != 1 {
		t.Errorf("reopen: %d photos, %v", len(lib.Photos), err)
	}
}

func TestMoveRejectsDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg")
	os.Mkdir(filepath.Join(dir, rejectDir), 0o755)
	touch(t, filepath.Join(dir, rejectDir), "a.jpg")

	lib, _ := Open(dir)
	lib.Photos[0].Mark = Reject
	if moved, err := lib.Transfer(Reject, false); err == nil || moved != 0 {
		t.Errorf("Transfer = %d, %v; want refusal", moved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.jpg")); err != nil {
		t.Errorf("original was moved despite conflict: %v", err)
	}
}

func TestMovePicks(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg", "a.cr3", "b.jpg")

	lib, _ := Open(dir)
	lib.Photos[0].Mark = Pick
	if n, err := lib.Transfer(Pick, false); err != nil || n != 1 {
		t.Fatalf("Transfer = %d, %v", n, err)
	}
	for _, n := range []string{"a.jpg", "a.cr3"} {
		if _, err := os.Stat(filepath.Join(dir, pickDir, n)); err != nil {
			t.Errorf("%s not in %s: %v", n, pickDir, err)
		}
	}
	if len(lib.Photos) != 1 {
		t.Errorf("moved pick still listed: %+v", lib.Photos)
	}
}

func TestCopyPicksLeavesOriginals(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg", "a.cr3", "b.jpg")
	old := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	os.Chtimes(filepath.Join(dir, "a.jpg"), old, old)

	lib, _ := Open(dir)
	lib.Photos[0].Mark = Pick
	if n, err := lib.Transfer(Pick, true); err != nil || n != 1 {
		t.Fatalf("Transfer = %d, %v", n, err)
	}
	for _, n := range []string{"a.jpg", "a.cr3"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("original %s gone: %v", n, err)
		}
	}
	copied, err := os.Stat(filepath.Join(dir, pickDir, "a.jpg"))
	if err != nil || !copied.ModTime().Equal(old) {
		t.Errorf("copy missing or lost its time: %v %v", copied, err)
	}

	// The photo stays in the library, still picked, after a reopen.
	lib, _ = Open(dir)
	if len(lib.Photos) != 2 || lib.Photos[0].Mark != Pick {
		t.Fatalf("library after copy: %+v", lib.Photos)
	}

	// Copying again after picking more only adds the new photo.
	lib.Photos[1].Mark = Pick
	if n, err := lib.Transfer(Pick, true); err != nil || n != 2 {
		t.Fatalf("second Transfer = %d, %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(dir, pickDir, "b.jpg")); err != nil {
		t.Error(err)
	}
}

func TestCopyRefusesDifferentExistingFile(t *testing.T) {
	dir := t.TempDir()
	touch(t, dir, "a.jpg")
	os.Mkdir(filepath.Join(dir, pickDir), 0o755)
	os.WriteFile(filepath.Join(dir, pickDir, "a.jpg"), []byte("something else"), 0o644)

	lib, _ := Open(dir)
	lib.Photos[0].Mark = Pick
	if n, err := lib.Transfer(Pick, true); err == nil || n != 0 {
		t.Errorf("Transfer = %d, %v; want refusal", n, err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, pickDir, "a.jpg")); string(data) != "something else" {
		t.Error("existing file was overwritten")
	}
}
