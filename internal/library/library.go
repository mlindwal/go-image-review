// Package library tracks the photos in a folder and the decisions made about them.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Mark is the review decision for a photo.
type Mark int

const (
	Unmarked Mark = iota
	Pick
	Reject
)

func (m Mark) String() string {
	switch m {
	case Pick:
		return "PICK"
	case Reject:
		return "REJECT"
	}
	return ""
}

const (
	stateFile = ".image-review.json" // decisions, stored inside the reviewed folder
	pickDir   = "_picks"
	rejectDir = "_rejected"
)

// DestDir is the subfolder that photos with mark m are moved or copied into.
func DestDir(m Mark) string {
	if m == Pick {
		return pickDir
	}
	return rejectDir
}

// displayExts are the formats we can decode, in order of preference when a
// shot exists in several of them.
var displayExts = []string{".jpg", ".jpeg", ".png"}

var rawExts = map[string]bool{
	".arw": true, ".cr2": true, ".cr3": true, ".dng": true, ".nef": true,
	".nrw": true, ".orf": true, ".pef": true, ".raf": true, ".rw2": true,
	".srw": true, ".x3f": true,
}

// Photo is one shot: a displayable image plus any files sharing its name
// (RAW, XMP, ...), which travel with it when it is moved.
type Photo struct {
	Name     string
	Sidecars []string
	Mark     Mark
	Rating   int // 0-5

	AI   *AIReview // the local model's last verdict, if it has seen the photo
	ByAI bool      // Mark and Rating came from AI and the user hasn't touched them since
}

// AIReview is a local vision model's first opinion of a photo.
type AIReview struct {
	Rating int    `json:"rating"`
	Keep   bool   `json:"keep"`
	Reason string `json:"reason,omitempty"`
	Model  string `json:"model,omitempty"`
}

func (p *Photo) Files() []string {
	return append([]string{p.Name}, p.Sidecars...)
}

// Decided reports whether the user has marked or rated the photo themselves.
// The AI review leaves such photos alone.
func (p *Photo) Decided() bool {
	return !p.ByAI && (p.Mark != Unmarked || p.Rating != 0)
}

// ApplyAI records the model's verdict and adopts it as the photo's mark and
// rating, flagged as the AI's until the user confirms or changes them.
func (p *Photo) ApplyAI(v AIReview) {
	p.AI = &v
	p.Rating = max(1, min(5, v.Rating))
	p.Mark = Reject
	if v.Keep {
		p.Mark = Pick
	}
	p.ByAI = true
}

type Library struct {
	Dir     string
	Photos  []*Photo
	RawOnly int // shots with only a RAW file, which we cannot display
}

type savedState struct {
	Mark   Mark      `json:"mark,omitempty"`
	Rating int       `json:"rating,omitempty"`
	AI     *AIReview `json:"ai,omitempty"`
	ByAI   bool      `json:"byAI,omitempty"`
}

// Open scans dir (non-recursively) and restores earlier decisions.
func Open(dir string) (*Library, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	groups := map[string][]string{}
	var stems []string
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || strings.HasPrefix(name, ".") {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
		if _, ok := groups[stem]; !ok {
			stems = append(stems, stem)
		}
		groups[stem] = append(groups[stem], name)
	}
	sort.Strings(stems)

	lib := &Library{Dir: dir}
	for _, stem := range stems {
		files := groups[stem]
		primary := pickPrimary(files)
		if primary == "" {
			for _, f := range files {
				if rawExts[strings.ToLower(filepath.Ext(f))] {
					lib.RawOnly++
					break
				}
			}
			continue
		}
		p := &Photo{Name: primary}
		for _, f := range files {
			if f != primary {
				p.Sidecars = append(p.Sidecars, f)
			}
		}
		lib.Photos = append(lib.Photos, p)
	}

	if err := lib.load(); err != nil {
		return nil, err
	}
	return lib, nil
}

func pickPrimary(files []string) string {
	for _, ext := range displayExts {
		for _, f := range files {
			if strings.EqualFold(filepath.Ext(f), ext) {
				return f
			}
		}
	}
	return ""
}

func (l *Library) load() error {
	data, err := os.ReadFile(filepath.Join(l.Dir, stateFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var state map[string]savedState
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("reading %s: %w", stateFile, err)
	}
	for _, p := range l.Photos {
		if s, ok := state[p.Name]; ok {
			p.Mark, p.Rating, p.AI, p.ByAI = s.Mark, s.Rating, s.AI, s.ByAI
		}
	}
	return nil
}

// Save writes all decisions atomically to the state file.
func (l *Library) Save() error {
	state := map[string]savedState{}
	for _, p := range l.Photos {
		if p.Mark != Unmarked || p.Rating != 0 || p.AI != nil {
			state[p.Name] = savedState{p.Mark, p.Rating, p.AI, p.ByAI}
		}
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(l.Dir, stateFile+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(l.Dir, stateFile))
}

// Count returns how many photos carry mark m.
func (l *Library) Count(m Mark) int {
	n := 0
	for _, p := range l.Photos {
		if p.Mark == m {
			n++
		}
	}
	return n
}

// Counts tallies the decisions made so far.
func (l *Library) Counts() (picks, rejects, unmarked int) {
	for _, p := range l.Photos {
		switch p.Mark {
		case Pick:
			picks++
		case Reject:
			rejects++
		default:
			unmarked++
		}
	}
	return
}

// CountByAI returns how many photos carry a mark from the AI review that the
// user hasn't confirmed, and how many of those have mark m (any mark if m is
// Unmarked).
func (l *Library) CountByAI(m Mark) int {
	n := 0
	for _, p := range l.Photos {
		if p.ByAI && (m == Unmarked || p.Mark == m) {
			n++
		}
	}
	return n
}

// ClearAI undoes the AI review's unconfirmed decisions: those photos go back
// to unmarked and unrated, and forget the verdict. It returns how many.
func (l *Library) ClearAI() int {
	n := 0
	for _, p := range l.Photos {
		if p.ByAI {
			p.Mark, p.Rating, p.AI, p.ByAI = Unmarked, 0, nil, false
			n++
		}
	}
	return n
}

// Transfer moves (or, with copy set, copies) every photo marked m, with its
// sidecars, into the mark's subfolder. Nothing is deleted or overwritten. Moved
// photos leave the library; copied ones stay, marks and all. It stops at the
// first error and reports how many photos were transferred before it.
func (l *Library) Transfer(m Mark, copy bool) (int, error) {
	dst := filepath.Join(l.Dir, DestDir(m))
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, err
	}
	done := 0
	var firstErr error
	kept := l.Photos[:0]
	for _, p := range l.Photos {
		if p.Mark != m || firstErr != nil {
			kept = append(kept, p)
			continue
		}
		var err error
		if copy {
			err = copyFiles(l.Dir, dst, p.Files())
		} else {
			err = moveFiles(l.Dir, dst, p.Files())
		}
		if err != nil {
			firstErr = err
			kept = append(kept, p)
			continue
		}
		done++
		if copy {
			kept = append(kept, p)
		}
	}
	l.Photos = kept
	if err := l.Save(); err != nil && firstErr == nil {
		firstErr = err
	}
	return done, firstErr
}

func moveFiles(srcDir, dstDir string, names []string) error {
	for _, name := range names {
		to := filepath.Join(dstDir, name)
		if _, err := os.Lstat(to); err == nil {
			return fmt.Errorf("not moving %s: %s already exists", name, to)
		}
		if err := os.Rename(filepath.Join(srcDir, name), to); err != nil {
			return err
		}
	}
	return nil
}

func copyFiles(srcDir, dstDir string, names []string) error {
	for _, name := range names {
		if err := copyFile(filepath.Join(srcDir, name), filepath.Join(dstDir, name)); err != nil {
			return err
		}
	}
	return nil
}

// copyFile copies src to dst, keeping its modification time. If dst already
// holds an earlier copy of src (same size and time) it is left alone, so
// copying again after picking more photos only adds the new ones.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if existing, err := os.Stat(dst); err == nil {
		// Allow 2s of slack for FAT/exFAT memory cards' coarse timestamps.
		if existing.Size() == info.Size() && existing.ModTime().Sub(info.ModTime()).Abs() < 2*time.Second {
			return nil
		}
		return fmt.Errorf("not copying %s: a different file with that name is already in %s",
			filepath.Base(src), filepath.Dir(dst))
	}

	// Write to a temporary name first so an interrupted copy never looks complete.
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".partial-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(tmp, in)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp.Name(), info.Mode().Perm())
	}
	if err == nil {
		err = os.Chtimes(tmp.Name(), info.ModTime(), info.ModTime())
	}
	if err == nil {
		err = os.Rename(tmp.Name(), dst)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}
