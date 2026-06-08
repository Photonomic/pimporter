# pimporter — Bug Fixes + Film-Border Feature Design

**Date:** 2026-06-07
**Status:** Approved (design phase)

## Overview

`pimporter` is a macOS CLI that watches a directory for new/modified JPEG files
and auto-imports them into a Photos.app album via AppleScript, optionally adding
a border via ImageMagick, then deleting the source. It can run as a `launchd`
agent.

This effort has two parts, done in order:

1. **Bug-fix pass** — fix the correctness/robustness/hygiene issues in the
   current single-file implementation, tracked in `TODO.md`.
2. **Film-border feature** — replace the current clean black border line with
   configurable, procedurally-generated *film-reverse* edges that simulate the
   irregular black rebate of a darkroom print, surrounded by the existing white
   paper border.

Generation approach: **procedural ImageMagick masking** (Approach A). No bundled
assets; each render is unique.

---

## Part 1 — Bug-Fix Pass (`TODO.md`)

A `TODO.md` checklist tracks these. All are fixed before the feature work begins.

### Correctness (must fix)
1. **Inverted album logic** (`main.go:124-127`): the AppleScript creates a new
   album only when one *already exists* and otherwise imports into a
   non-existent album. Flip the condition so a new album is created only when it
   does **not** exist, then import into the resolved album.
2. **Dead cleanup code after `return`** (`main.go:142-150`): unreachable block
   (confirmed by `go vet`). Remove it.
3. **Destructive in-place border** (`main.go:100,109`): `convert` reads and
   writes the original file. Switch to a temp working file; never mutate the
   source until import succeeds.
4. **Wrong error variable** (`main.go:112`): checks `err` instead of `err2`
   after `cmd2.Run()`.
5. **Black border ignores size** (`main.go:100`): hardcoded `7x10` instead of
   the requested size. Superseded by the feature, but noted.

### Robustness
6. **Hardcoded `/opt/homebrew/bin/convert`**: breaks on Intel Macs and
   non-Homebrew setups. Auto-detect the binary: prefer `magick`, fall back to
   `convert`, searching `PATH` plus common locations
   (`/opt/homebrew/bin`, `/usr/local/bin`). Clear, actionable error if absent.
7. **No debounce / write-settling**: a single file write emits multiple fsnotify
   events and may fire before the file finishes writing. Coalesce duplicate
   events per path and wait for the file size to stop changing before importing.

### Hygiene
8. **`gofmt`**: `main.go` fails formatting (mixed tabs/spaces). Run `gofmt -w`.
9. **No tests** despite CI running `go test`. Added in Part 2.
10. **Stale plist / Makefile mismatch**: the sample
    `com.Photonomic.pimporter.plist` has placeholder paths and no `--album`; the
    Makefile generates a differently-named plist
    (`com.Photonomic.photoimporter.plist`). Reconcile to one source of truth and
    include the `--album` argument.

---

## Part 2 — Film-Border Feature

### CLI

| Flag | Short | Type | Default | Meaning |
|------|-------|------|---------|---------|
| `--border` | `-b` | int | `-1` (off); `50` when given without value | White paper border width in px |
| `--film-style` | — | string | `carrier` (when a border is requested) | Inner edge style |

`--film-style` values:
- `none` — white paper border only, no black edge.
- `line` — clean thin black frame line (the current look, de-bugged).
- `carrier` — thin black frame with small filed irregularities and a deckled
  outer edge (classic filed negative-carrier look).
- `brush` — heavy, painterly black border with large turbulent brush-stroke
  edges (liquid-emulsion look).
- `rebate` — subtle dark rebate edge with slightly notched corners
  (full-frame scan look).

Defaults produce a black rebate on a white paper border. Configurable
rebate/paper colors are deferred (YAGNI).

### Variation / randomness
Each photo gets a **unique** edge: a fresh random seed is generated per
invocation and passed to ImageMagick (`-seed`). Output is therefore
non-deterministic by design; tests assert structural properties, not byte
equality.

### Code structure
Extract all image work out of `main.go` into a focused, package-local
`border.go`:

- `type BorderOptions struct { PaperPx int; Style string; /* … */ }`
- `func ApplyFilmBorder(srcPath, dstPath string, opts BorderOptions) error` —
  orchestrates the ImageMagick invocation against a chosen binary.
- `func buildConvertArgs(opts BorderOptions, seed int64) []string` — **pure**
  helper that returns the argument list for a given preset + seed. Unit-testable
  without executing anything.
- `func findImageMagick() (string, error)` — binary auto-detection (item 6).

`main.go` retains only: flag parsing, directory watching (with debounce), and
import orchestration.

### Per-photo pipeline
1. Copy source → temp file in `os.TempDir()` (so the watcher never re-triggers
   on the working file).
2. Build the rough black rebate as a procedurally-roughened mask (random `-seed`
   each run) and composite it plus the white paper border onto the temp file.
   - Roughening technique: generate random noise (`+noise Random` / `plasma:`),
     blur + threshold it into an irregular edge, and use it as a displacement
     map / composite mask against a base black frame. Preset = parameter set
     (frame thickness, turbulence amount, corner treatment, deckle on/off).
3. Import the temp file into Photos via the fixed AppleScript.
4. On success: delete the original (existing behavior) and the temp file.
5. **On border-generation failure: log and skip the import; leave the original
   untouched** so nothing is lost or imported half-processed.

### Presets (mask roughening parameters)
- `carrier`: thin frame, small filed jitter, deckled outer edge.
- `brush`: large turbulent strokes, heavy black, organic bleed into white.
- `rebate`: subtle edge, notched corners, minimal jitter.

### Error handling
- Missing ImageMagick → fail fast at startup with a clear message.
- Border generation failure on a given file → log, skip import, leave original
  in place (retryable; nothing destroyed).
- Import failure → existing behavior (log, do not delete original).

### Testing
- **Unit:** `buildConvertArgs` produces the expected flags/structure per preset;
  `BorderOptions` defaulting; `findImageMagick` detection logic.
- **Integration (skipped if ImageMagick absent):** run on a fixture image and
  assert: output is a valid JPEG; output dimensions ≈ source + 2×border (+
  rebate allowance); corner pixels are white; inner-frame pixels are dark.
- `gofmt` and `go vet` clean so CI `go test` is meaningful.
- **Manual approval loop:** generate real sample renders of each preset on a
  test image for the user to approve before finalizing the tuning constants.

---

## Out of scope (deferred)
- Configurable rebate/paper colors.
- Asymmetric (wider-bottom) borders.
- Pre-made overlay texture assets (Approach B) as an "ultra-real" preset.
- Non-JPEG formats (PNG/HEIC).
- Pure-Go generation (Approach C).
