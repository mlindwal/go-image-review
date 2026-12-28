package ui

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

// The UI typeface is Fira Sans (SIL Open Font License 1.1, see fonts/OFL.txt):
// a compact, slightly technical sans with clear figures for exposure data.
// Regular is for text, Medium for button labels and SemiBold for anything
// bold.

//go:embed fonts/FiraSans-Regular.ttf
var fontRegularData []byte

//go:embed fonts/FiraSans-Medium.ttf
var fontMediumData []byte

//go:embed fonts/FiraSans-SemiBold.ttf
var fontSemiBoldData []byte

var (
	fontRegular  = fyne.NewStaticResource("FiraSans-Regular.ttf", fontRegularData)
	fontMedium   = fyne.NewStaticResource("FiraSans-Medium.ttf", fontMediumData)
	fontSemiBold = fyne.NewStaticResource("FiraSans-SemiBold.ttf", fontSemiBoldData)
)
