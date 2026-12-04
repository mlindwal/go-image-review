package photo

import "testing"

func TestSpaced(t *testing.T) {
	for in, want := range map[string]string{
		"ExposureBiasValue": "Exposure Bias Value",
		"ISOSpeedRatings":   "ISO Speed Ratings",
		"GPSLatitude":       "GPS Latitude",
		"FNumber":           "F Number",
		"Model":             "Model",
	} {
		if got := spaced(in); got != want {
			t.Errorf("spaced(%q) = %q, want %q", in, got, want)
		}
	}
}
