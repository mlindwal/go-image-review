package photo

import (
	"bytes"

	"github.com/disintegration/imaging"
)

// ReviewSize is the longest edge of the copy sent to the AI model: enough
// to judge focus and expression without slowing a local model to a crawl.
const ReviewSize = 1024

// ReviewJPEG returns the photo upright, scaled to fit ReviewSize and encoded
// as JPEG, ready to send to a vision model.
func ReviewJPEG(path string) ([]byte, error) {
	decodeSlots <- struct{}{}
	defer func() { <-decodeSlots }()

	img, err := imaging.Open(path, imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	if b := img.Bounds(); b.Dx() > ReviewSize || b.Dy() > ReviewSize {
		img = imaging.Fit(img, ReviewSize, ReviewSize, imaging.Lanczos)
	}
	var buf bytes.Buffer
	if err := imaging.Encode(&buf, img, imaging.JPEG, imaging.JPEGQuality(88)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
