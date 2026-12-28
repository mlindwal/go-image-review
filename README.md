# Image Review

[![CI](https://github.com/mlindwal/go-image-review/actions/workflows/ci.yml/badge.svg)](https://github.com/mlindwal/go-image-review/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

A fast, keyboard-driven desktop app for culling the photos from a shoot. Step
through a folder, pick the keepers, reject the rest, check focus at 100%, then
move or copy the results into their own folders. Written in Go with
[Fyne](https://fyne.io); runs on macOS, Linux and Windows.

<!-- Add a screenshot once you have one of your own photos:
     make screenshots PHOTOS=path/to/jpegs, then uncomment:
![Image Review](docs/screenshots/2-review.png)
-->

## Features

- **Filmstrip** of thumbnails: picks get a green ring, rejects are dimmed,
  and star ratings show under each one.
- **Pick, reject and rate** with single keys. Picking or rejecting moves
  straight on to the next photo.
- **Check focus at 100%**: double-click a spot to zoom in there, then drag to
  pan. The zoom position is kept as you move between photos, so you can
  compare a burst.
- **Filters** for all, unmarked, picks and rejects, with live counts and a
  progress bar, plus a star rating range (say, 3 stars or more, or 2 or
  less to go through the weaker ones).
- **Similar photos** are found by themselves: bursts and retakes of the same
  moment are grouped, and identical copies of a file are flagged, so you can
  keep the best of each.
- **Sort** by file name, capture date (newest or oldest first) or rating
  (highest or lowest first).
- **AI first pass** (optional): a vision model running on your own machine
  rates the photos you haven't got to yet and picks or rejects them. Its
  calls are flagged until you confirm or overrule them. See
  [AI review](#ai-review).
- **RAW + JPEG aware**: `IMG_0042.CR3` or `.xmp` files travel with
  `IMG_0042.JPG`.
- **Move or copy** picks to `_picks/` and rejects to `_rejected/`. Copy mode
  leaves the original folder untouched.
- **EXIF**: shutter, aperture, ISO, focal length, camera and lens in the dock,
  plus a searchable sheet with every tag.
- **Pick up where you left off**: recent folders are listed when the app
  starts and in **File → Open Recent**, with how far you got. Reopening one
  returns you to the photo you were on.
- **Safe by design**: nothing is ever deleted or overwritten, and decisions
  are saved as you go, so you can close the app and carry on later.

## Install

Download the app for your system from the
[latest release](https://github.com/mlindwal/go-image-review/releases/latest).

- **macOS**: unzip and move *Image Review* to Applications. The app isn't
  signed yet, so the first time, right-click it and choose **Open**.
- **Windows**: run `image-review-…-windows-amd64.exe`.
- **Linux**: extract the `.tar.xz` and run `sudo make install` inside it.

Or install from source with Go 1.26 or newer and a C compiler (see
[Building](#building)):

```sh
go install github.com/mlindwal/go-image-review/cmd/image-review@latest
```

## Usage

```sh
image-review ~/Pictures/2026-10-25-shoot
```

Or start the app and drop a folder onto the window, pick one from the recent
list, or use **File → Open Folder…** (⌘O / Ctrl+O). **File → Close Folder**
(⇧⌘W) returns to the recent list.

| Key                  | Action                                        |
|----------------------|-----------------------------------------------|
| → ↓ Space / ← ↑      | next / previous photo                         |
| Home / End           | first / last photo                            |
| P                    | pick, then go to the next photo               |
| X                    | reject, then go to the next photo             |
| U                    | clear the mark                                |
| 1–5, 0               | star rating, 0 clears it                      |
| Z / Esc              | zoom to 100% / back to fit                    |
| E                    | all EXIF data for the photo                   |
| F                    | follow the AI review as it runs               |
| I                    | show / hide the info dock                     |
| ?                    | all shortcuts                                 |

Above the filmstrip, click a star to show only photos rated that many stars
or more (click it again to show all). Click **≥** to switch it to **≤**, at
most that many stars, for going through the weaker ones; unrated photos are
left out then. The sort button orders the filmstrip by file name, capture
date or rating. Capture dates come from the
EXIF data, or the file's date when there is none. The sort order is
remembered; the rating filter starts afresh with each folder.

When a folder opens, Image Review looks for similar photos in the
background: shots that look nearly the same and were taken within two
minutes of each other. Each one gets a badge with the size of its group
(or **COPY** for a byte-for-byte duplicate of another file), the dock says
which of the group it is, and the **Similar** filter lists the groups
together so you can pick the best of each. Nothing is marked or moved for you.

When you are done, use **Move/Copy *n* picks** or **Move/Copy *n* rejects** in
the toolbar. The **Move | Copy** switch decides whether photos leave the
folder. Copies keep their original timestamps, and copying again after
picking more only adds the new photos.

Decisions are stored in `.image-review.json` inside the photo folder.

### AI review

Image Review can ask a local vision model for a first opinion on every photo
you haven't marked or rated yet: a 1–5 rating and whether to keep it. The
photos stay on your machine.

1. Install [Ollama](https://ollama.com) (or [LM Studio](https://lmstudio.ai))
   and download a model that can see images, for example
   `ollama pull gemma3` or `ollama pull qwen2.5vl`.
2. Click **AI review** in the toolbar. The server defaults to Ollama's
   `http://localhost:11434/v1`; for LM Studio use `http://localhost:1234/v1`.
   Choose the model, and optionally add notes for the shoot ("wedding: prefer
   open eyes and natural smiles").
3. Click **Review *n* photos**. The viewer follows along: each photo comes up
   with a glowing rainbow frame while the model looks at it, then its verdict
   pops up and the next one follows. Browse on your own at any time (that
   pauses following; **F** or **Follow along** in the dock resumes it). The
   button turns into **Stop AI** while it runs.

The AI's picks and rejects carry an **AI** tag on the thumbnail and in the
viewer badge, and the dock shows its reasoning. The **By AI** filter lists the
ones you haven't checked: press **P** or **X** to agree or overrule (or change
the rating) and the tag goes away. Photos you've already marked or rated are
never touched, the AI never moves files, and **AI review → Undo unchecked**
puts back everything you haven't confirmed.

Any server with an OpenAI-compatible chat API that accepts images will work.
Each photo is sent at 1024 px on the long edge.

## Limitations

- RAW files are only shown when a JPEG with the same name sits next to them
  (shoot RAW+JPEG).
- Only standard EXIF tags are decoded. Camera makers' private data (shutter
  count, focus point and so on) is not.
- Moving or copying runs in the foreground, so very large batches pause the UI.
- The AI review looks at one photo at a time, so it can't pick the best frame
  of a burst, and small local models are rough judges of taste. Treat it as a
  first pass.

## Building

Fyne uses cgo, so you need Go 1.26+ and a C compiler:

- **macOS**: Xcode command line tools (`xcode-select --install`).
- **Linux**: `gcc`, `libgl1-mesa-dev`, `xorg-dev`, `libwayland-dev` and
  `libxkbcommon-dev` (Debian/Ubuntu names).
- **Windows**: a MinGW-w64 GCC, for example from MSYS2.

```sh
make            # build bin/image-review
make run DIR=~/Pictures/shoot
make test       # tests with the race detector
make lint       # gofmt, go vet, staticcheck, govulncheck
make package    # native app bundle in dist/
make help       # everything else
```

### Project layout

```
cmd/image-review/   entry point: flags, version, app start-up
internal/library/   scanning a folder, marks and ratings, moving and copying
internal/llm/       asking a local vision model for a rating (OpenAI-compatible API)
internal/dupes/     finding similar photos and identical copies
internal/photo/     decoding, thumbnails and EXIF
internal/ui/        the Fyne interface: theme, widgets, viewer and dialogs
assets/             app icon (icon.svg is the source of Icon.png)
```

### Releasing

1. Update `CHANGELOG.md`.
2. Tag and push: `git tag v0.1.0 && git push origin v0.1.0`.
3. The Release workflow builds the app on macOS, Linux and Windows and
   attaches it to a draft release. Review the draft, then publish it.

## Credits

Built with [Fyne](https://fyne.io) (BSD-3-Clause),
[imaging](https://github.com/disintegration/imaging) (MIT) and
[goexif](https://github.com/rwcarlsen/goexif) (BSD-2-Clause). The typeface is
[Fira Sans](https://github.com/mozilla/Fira) (SIL Open Font License 1.1). The icons are
based on [Material Design icons](https://github.com/google/material-design-icons)
by Google (Apache License 2.0).

## License

[MIT](LICENSE)
