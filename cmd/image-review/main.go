// Command image-review is a desktop app for culling camera photos: step
// through a folder, mark picks and rejects, rate, and check focus at 100%.
package main

import (
	"flag"
	"fmt"
	"runtime/debug"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"

	"github.com/mlindwal/go-image-review/internal/ui"
)

// appID identifies the app to the OS and keys its stored preferences, so it
// must not change between releases. Keep it in sync with APP_ID in the Makefile.
const appID = "io.github.mlindwal.go-image-review"

// version is set by `make build` via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(),
			"Usage: image-review [flags] [folder]\n\nReview and cull the photos in folder.\n\nFlags:\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *showVersion {
		fmt.Println("image-review", resolveVersion(nil))
		return
	}
	a := app.NewWithID(appID)
	ui.Run(a, flag.Arg(0), resolveVersion(a))
}

// resolveVersion finds the best available version: the one stamped by the
// Makefile, the module version from `go install ...@vX.Y.Z`, or the one
// `fyne package` embedded from FyneApp.toml.
func resolveVersion(a fyne.App) string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	if a != nil && a.Metadata().Version != "" {
		return "v" + a.Metadata().Version
	}
	return version
}
