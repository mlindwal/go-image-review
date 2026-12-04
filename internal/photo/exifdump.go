package photo

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/rwcarlsen/goexif/exif"
	"github.com/rwcarlsen/goexif/tiff"
)

// ExifRow is one line of the full EXIF sheet.
type ExifRow struct {
	Group string // "File", "Location" or "EXIF"
	Name  string // human readable, e.g. "Exposure Time"
	Value string
}

// AllExif lists everything known about a photo: basic file facts, the GPS
// position if any, then every EXIF tag in alphabetical order.
func AllExif(path string) []ExifRow {
	rows := fileRows(path)

	f, err := os.Open(path)
	if err != nil {
		return rows
	}
	defer f.Close()
	x, err := exif.Decode(f)
	if err != nil {
		return rows
	}

	if lat, long, err := x.LatLong(); err == nil && !math.IsNaN(lat) {
		rows = append(rows, ExifRow{"Location", "Position", formatLatLong(lat, long)})
	}

	var tags []ExifRow
	x.Walk(walkFunc(func(name exif.FieldName, tag *tiff.Tag) error {
		if strings.HasPrefix(string(name), "ThumbJPEG") || strings.HasSuffix(string(name), "IFDPointer") {
			return nil // file offsets, meaningless to people
		}
		tags = append(tags, ExifRow{"EXIF", spaced(string(name)), formatTag(name, tag)})
		return nil
	}))
	sort.Slice(tags, func(i, j int) bool { return tags[i].Name < tags[j].Name })
	return append(rows, tags...)
}

type walkFunc func(exif.FieldName, *tiff.Tag) error

func (w walkFunc) Walk(name exif.FieldName, tag *tiff.Tag) error { return w(name, tag) }

func fileRows(path string) []ExifRow {
	rows := []ExifRow{{"File", "Name", filepath.Base(path)}}
	f, err := os.Open(path)
	if err != nil {
		return rows
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil {
		rows = append(rows,
			ExifRow{"File", "Size", humanBytes(info.Size())},
			ExifRow{"File", "Modified", info.ModTime().Format("2006-01-02 15:04:05")})
	}
	if cfg, format, err := image.DecodeConfig(f); err == nil {
		mp := float64(cfg.Width*cfg.Height) / 1e6
		rows = append(rows,
			ExifRow{"File", "Dimensions", fmt.Sprintf("%d × %d  (%.1f MP)", cfg.Width, cfg.Height, mp)},
			ExifRow{"File", "Format", strings.ToUpper(format)})
	}
	return rows
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

func formatLatLong(lat, long float64) string {
	ns, ew := "N", "E"
	if lat < 0 {
		ns, lat = "S", -lat
	}
	if long < 0 {
		ew, long = "W", -long
	}
	return fmt.Sprintf("%.5f° %s, %.5f° %s", lat, ns, long, ew)
}

// spaced turns "ExposureBiasValue" into "Exposure Bias Value", keeping
// acronyms such as "ISO" and "GPS" together.
func spaced(name string) string {
	r := []rune(name)
	var b strings.Builder
	for i, c := range r {
		if i > 0 && unicode.IsUpper(c) &&
			(unicode.IsLower(r[i-1]) || (i+1 < len(r) && unicode.IsLower(r[i+1]) && unicode.IsUpper(r[i-1]))) {
			b.WriteByte(' ')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// Friendly names for the enumerated values people most often look up.
var exifEnums = map[exif.FieldName]map[int]string{
	exif.Orientation: {1: "Normal", 2: "Mirrored", 3: "Rotated 180°", 4: "Mirrored vertically",
		5: "Mirrored, rotated 90° CCW", 6: "Rotated 90° CW", 7: "Mirrored, rotated 90° CW", 8: "Rotated 90° CCW"},
	exif.ExposureProgram: {0: "Not defined", 1: "Manual", 2: "Program", 3: "Aperture priority",
		4: "Shutter priority", 5: "Creative", 6: "Action", 7: "Portrait", 8: "Landscape"},
	exif.MeteringMode: {0: "Unknown", 1: "Average", 2: "Center-weighted", 3: "Spot", 4: "Multi-spot",
		5: "Multi-segment", 6: "Partial", 255: "Other"},
	exif.ExposureMode:     {0: "Auto", 1: "Manual", 2: "Auto bracket"},
	exif.WhiteBalance:     {0: "Auto", 1: "Manual"},
	exif.SceneCaptureType: {0: "Standard", 1: "Landscape", 2: "Portrait", 3: "Night"},
	exif.ColorSpace:       {1: "sRGB", 65535: "Uncalibrated"},
	exif.ResolutionUnit:   {1: "None", 2: "inches", 3: "cm"},
	exif.LightSource: {0: "Unknown", 1: "Daylight", 2: "Fluorescent", 3: "Tungsten", 4: "Flash",
		9: "Fine weather", 10: "Cloudy", 11: "Shade", 255: "Other"},
}

func formatTag(name exif.FieldName, t *tiff.Tag) string {
	switch t.Format() {
	case tiff.StringVal:
		s, _ := t.StringVal()
		s = strings.TrimSpace(strings.TrimRight(s, "\x00"))
		if strings.HasPrefix(string(name), "DateTime") && len(s) >= 10 && s[4] == ':' && s[7] == ':' {
			s = s[:4] + "-" + s[5:7] + "-" + s[8:] // EXIF writes dates as 2026:10:25
		}
		return s

	case tiff.IntVal:
		if t.Count == 1 {
			v, _ := t.Int(0)
			if name == exif.Flash {
				if v&1 == 1 {
					return "Fired"
				}
				return "Did not fire"
			}
			if label, ok := exifEnums[name][v]; ok {
				return label
			}
		}
		return joinValues(t, func(i int) string { v, _ := t.Int64(i); return strconv.FormatInt(v, 10) })

	case tiff.RatVal:
		return joinValues(t, func(i int) string { return formatRat(t, i) })

	case tiff.FloatVal:
		return joinValues(t, func(i int) string { v, _ := t.Float(i); return strconv.FormatFloat(v, 'g', 6, 64) })
	}

	// Undefined bytes: often short ASCII such as ExifVersion "0232".
	if name == exif.MakerNote {
		return fmt.Sprintf("%d bytes of camera-specific data", len(t.Val))
	}
	if len(t.Val) <= 32 && isPrintable(t.Val) {
		return strings.TrimRight(string(t.Val), "\x00 ")
	}
	return fmt.Sprintf("%d bytes", len(t.Val))
}

func joinValues(t *tiff.Tag, format func(int) string) string {
	if t.Count > 16 {
		return fmt.Sprintf("%d values", t.Count)
	}
	parts := make([]string, t.Count)
	for i := range parts {
		parts[i] = format(i)
	}
	return strings.Join(parts, ", ")
}

// formatRat shows whole numbers plainly, fractions of one as "1/250", and
// anything else as a decimal ("2.8" rather than "28/10").
func formatRat(t *tiff.Tag, i int) string {
	num, den, err := t.Rat2(i)
	switch {
	case err != nil || den == 0:
		return "–"
	case num%den == 0:
		return strconv.FormatInt(num/den, 10)
	case num > 0 && num < den && den%num == 0:
		return fmt.Sprintf("1/%d", den/num)
	}
	return strconv.FormatFloat(float64(num)/float64(den), 'g', 4, 64)
}

func isPrintable(b []byte) bool {
	for _, c := range b {
		if c != 0 && (c < 0x20 || c > 0x7e) {
			return false
		}
	}
	return true
}
