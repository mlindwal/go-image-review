# Changelog

All notable changes to this project are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/).

## [Unreleased]

- AI review: a vision model on your own machine (Ollama, LM Studio or any
  OpenAI-compatible server) rates unreviewed photos 1–5 and picks or rejects
  them. Its decisions are tagged until you confirm them, listed under the new
  By AI filter, and can be undone in one go. Photos you've decided on are left
  alone.
- Recent folders on the welcome screen, with a thumbnail, progress and when
  each was last opened; unavailable folders (an unplugged card) are marked.
- Reopening a folder resumes at the photo you were last on.
- File menu with Open Folder… (⌘O), Open Recent and Close Folder (⇧⌘W).

## [0.1.0]

First public release.

- Browse a folder of JPEG/PNG photos with a thumbnail filmstrip; RAW and XMP
  files with the same name are grouped with their JPEG.
- Pick, reject and rate (0–5 stars) from the keyboard or the dock; decisions
  are saved as you go in `.image-review.json`.
- Filter by all / unmarked / picks / rejects, with live counts and a
  progress bar.
- 100% zoom (double-click a spot, drag to pan) that keeps its position
  between photos for comparing focus across a burst.
- Move or copy picks to `_picks/` and rejects to `_rejected/`, sidecars
  included. Nothing is deleted or overwritten, and repeated copies only add
  new photos.
- EXIF summary in the dock, plus a searchable sheet with every tag.
