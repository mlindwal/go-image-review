package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// The palette is deliberately neutral (no blue or warm cast in the greys) so
// it doesn't skew how the colours of a photo are perceived.
var (
	colBg      = rgb(0x15, 0x16, 0x19)
	colSurface = rgb(0x1b, 0x1d, 0x21)
	colRaised  = rgb(0x26, 0x29, 0x2e)
	colBorder  = rgb(0x2c, 0x2f, 0x35)
	colViewer  = rgb(0x0f, 0x10, 0x12)
	colText    = rgb(0xec, 0xed, 0xef)
	colMuted   = rgb(0x8b, 0x90, 0x99)
	colAccent  = rgb(0xf5, 0xb5, 0x44)
	colPick    = rgb(0x46, 0xd1, 0x7d)
	colReject  = rgb(0xff, 0x66, 0x66)
)

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 0xff} }

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// reviewTheme is always dark: photos are judged against a dark surround.
type reviewTheme struct{}

func (reviewTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	switch n {
	case theme.ColorNameBackground:
		return colBg
	case theme.ColorNameButton, theme.ColorNameInputBackground:
		return colRaised
	case theme.ColorNameDisabledButton, theme.ColorNameHeaderBackground:
		return colSurface
	case theme.ColorNameDisabled:
		return rgb(0x5a, 0x5e, 0x66)
	case theme.ColorNameForeground:
		return colText
	case theme.ColorNamePlaceHolder:
		return colMuted
	case theme.ColorNamePrimary, theme.ColorNameWarning, theme.ColorNameHyperlink:
		return colAccent
	case theme.ColorNameSuccess:
		return colPick
	case theme.ColorNameError:
		return colReject
	case theme.ColorNameForegroundOnPrimary, theme.ColorNameForegroundOnSuccess,
		theme.ColorNameForegroundOnError, theme.ColorNameForegroundOnWarning:
		return rgb(0x14, 0x12, 0x0e)
	case theme.ColorNameFocus:
		return withAlpha(colAccent, 0x66)
	case theme.ColorNameSelection:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x16}
	case theme.ColorNameHover:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x0d}
	case theme.ColorNamePressed:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x22}
	case theme.ColorNameInputBorder, theme.ColorNameSeparator:
		return colBorder
	case theme.ColorNameMenuBackground, theme.ColorNameOverlayBackground:
		return rgb(0x1f, 0x22, 0x26)
	case theme.ColorNameScrollBar:
		return color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x38}
	case theme.ColorNameShadow:
		return color.NRGBA{A: 0x99}
	}
	return theme.DefaultTheme().Color(n, theme.VariantDark)
}

func (reviewTheme) Font(s fyne.TextStyle) fyne.Resource { return theme.DefaultTheme().Font(s) }

func (reviewTheme) Icon(n fyne.ThemeIconName) fyne.Resource { return theme.DefaultTheme().Icon(n) }

func (reviewTheme) Size(n fyne.ThemeSizeName) float32 {
	switch n {
	case theme.SizeNameInputRadius, theme.SizeNameSelectionRadius, theme.SizeNameButtonRadius:
		return 8
	case theme.SizeNameDialogRadius, theme.SizeNamePopupRadius:
		return 14
	case theme.SizeNameScrollBarSmall:
		return 4
	}
	return theme.DefaultTheme().Size(n)
}

// Icons are filled black SVGs (Fyne recolours fills, not strokes); wrap them
// with tinted or theme.NewThemedResource to colour them. The paths come from
// Google's Material Design icons (Apache License 2.0), as do Fyne's own icons.
var (
	iconStar = svg("star", `<path fill="#000"
		d="M12 17.27L18.18 21l-1.64-7.03L22 9.24l-7.19-.61L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21z"/>`)
	iconStarOutline = svg("star-outline", `<path fill="#000"
		d="M22 9.24l-7.19-.62L12 2 9.19 8.63 2 9.24l5.46 4.73L5.82 21 12 17.27 18.18 21l-1.63-7.03L22 9.24zM12 15.4l-3.76 2.27 1-4.28-3.32-2.88 4.38-.38L12 6.1l1.71 4.04 4.38.38-3.32 2.88 1 4.28L12 15.4z"/>`)
	iconAperture = svg("aperture", `<path fill="#000"
		d="M9.4 10.5l4.77-8.26C13.47 2.09 12.75 2 12 2c-2.4 0-4.6.85-6.32 2.25l3.66 6.35.06-.1zM21.54 9c-.92-2.92-3.15-5.26-6-6.34L11.88 9h9.66zm.26 1h-7.49l.29.5 4.76 8.25C21 16.97 22 14.61 22 12c0-.69-.07-1.35-.2-2zM8.54 12l-3.9-6.75C3.010 7.03 2 9.39 2 12c0 .69.07 1.35.2 2h7.49l-1.15-2zm-6.08 3c.92 2.92 3.15 5.26 6 6.34L12.12 15H2.46zm11.27 0l-3.9 6.76c.7.15 1.42.24 2.17.24 2.4 0 4.6-.85 6.32-2.25l-3.66-6.35-.93 1.6z"/>`)
	iconCheck = svg("check", `<path fill="#000" d="M9 16.17L4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z"/>`)
	iconCross = svg("cross", `<path fill="#000"
		d="M19 6.41L17.59 5 12 10.59 6.41 5 5 6.41 10.59 12 5 17.59 6.41 19 12 13.41 17.59 19 19 17.59 13.41 12z"/>`)
	iconSparkle = svg("sparkle", `<path fill="#000"
		d="M19 9l1.25-2.75L23 5l-2.75-1.25L19 1l-1.25 2.75L15 5l2.75 1.25L19 9zm-7.5.5L9 4 6.5 9.5 1 12l5.5 2.5L9 20l2.5-5.5L17 12l-5.5-2.5zM19 15l-1.25 2.75L15 19l2.75 1.25L19 23l1.25-2.75L23 19l-2.75-1.25L19 15z"/>`)
)

func svg(name, body string) fyne.Resource {
	return fyne.NewStaticResource(name+".svg", []byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24">`+body+`</svg>`))
}

func tinted(res fyne.Resource, c fyne.ThemeColorName) fyne.Resource {
	return theme.NewColoredResource(res, c)
}
