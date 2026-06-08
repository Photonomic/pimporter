# Film-Border Feature Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix the existing bugs in `pimporter`, then add configurable, procedurally-generated "film-reverse" borders (rough black darkroom rebate + white paper border) selectable by preset.

**Architecture:** Split the single `main.go` into focused files — `main.go` (CLI + watcher + debounce + orchestration), `photos.go` (AppleScript import), `border.go` (ImageMagick border generation). Border generation is a pure arg-builder (`buildConvertArgs`) wrapped by an executor (`ApplyFilmBorder`), so the command is unit-testable without running ImageMagick. Each photo gets a unique edge via a fresh random seed.

**Tech Stack:** Go 1.23+, `cobra` (CLI), `fsnotify` (watching), ImageMagick 7 (`magick`, with `convert` fallback) shelled out via `os/exec`, `osascript` for Photos import.

---

## File Structure

- `main.go` — modify: flag parsing (add `--film-style`), watcher with debounce, `processFile` orchestration. Remove `importToPhotos`/border logic (moved out).
- `photos.go` — create: `buildImportScript` (pure) + `importToPhotos`.
- `photos_test.go` — create: unit tests for `buildImportScript`.
- `border.go` — create: `BorderOptions`, presets, `findImageMagick`, `imageSize`, `buildConvertArgs` (pure), `ApplyFilmBorder`.
- `border_test.go` — create: unit tests for `buildConvertArgs`/`findImageMagick`; integration test for `ApplyFilmBorder` (skipped if ImageMagick absent).
- `TODO.md` — create: bug-fix tracking checklist.
- `Makefile`, `com.Photonomic.pimporter.plist` — modify: reconcile names/paths, add `--album`.

---

## Task 1: TODO.md tracking + gofmt hygiene

**Files:**
- Create: `TODO.md`
- Modify: `main.go` (formatting only)

- [ ] **Step 1: Create `TODO.md`**

```markdown
# pimporter TODO

## Bug-fix pass (do first)
- [ ] #1 Inverted album logic in AppleScript (create album only when it does NOT exist)
- [ ] #2 Remove dead/unreachable code after `return` in importToPhotos
- [ ] #3 Stop destructive in-place border (work on a temp file; never mutate source pre-import)
- [ ] #4 Check correct error variable after second convert call
- [ ] #5 Border size ignored (hardcoded) — superseded by film-border feature
- [ ] #6 Hardcoded /opt/homebrew/bin/convert — auto-detect magick/convert
- [ ] #7 No debounce / write-settling — coalesce fsnotify events, wait for file to settle
- [ ] #8 gofmt main.go (mixed tabs/spaces)
- [ ] #9 No tests despite CI running `go test`
- [ ] #10 Stale plist / Makefile name mismatch; missing --album

## Feature: film-reverse borders
- [ ] --film-style none|line|carrier|brush|rebate
- [ ] Procedural rough rebate via ImageMagick (unique per photo)
- [ ] Unit + integration tests
- [ ] Manual render-approval loop
```

- [ ] **Step 2: Format `main.go`**

Run: `gofmt -w main.go`

- [ ] **Step 3: Verify formatting is clean**

Run: `gofmt -l .`
Expected: no output (no files listed).

- [ ] **Step 4: Commit**

```bash
git add TODO.md main.go
git commit -m "chore: add TODO tracking and gofmt main.go"
```

---

## Task 2: Extract Photos import with corrected album logic (bugs #1, #2, #4)

**Files:**
- Create: `photos.go`
- Create: `photos_test.go`
- Modify: `main.go` (remove old `importToPhotos`)

- [ ] **Step 1: Write the failing test**

Create `photos_test.go`:

```go
package main

import "strings"

import "testing"

func TestBuildImportScript_CreatesAlbumOnlyWhenMissing(t *testing.T) {
	script := buildImportScript("InstagramMe", "/tmp/photo.jpg")

	if !strings.Contains(script, "if not albumExists then") {
		t.Errorf("expected album to be created only when missing; got:\n%s", script)
	}
	if !strings.Contains(script, `make new album named "InstagramMe"`) {
		t.Errorf("expected album creation by name; got:\n%s", script)
	}
	if !strings.Contains(script, `import (POSIX file "/tmp/photo.jpg") into album "InstagramMe"`) {
		t.Errorf("expected import into named album; got:\n%s", script)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestBuildImportScript -v`
Expected: FAIL — `undefined: buildImportScript`.

- [ ] **Step 3: Create `photos.go`**

```go
package main

import (
	"fmt"
	"os/exec"
)

// buildImportScript returns AppleScript that ensures the album exists, then
// imports the file into it. The album is created only when it does NOT
// already exist (this was inverted in the original implementation).
func buildImportScript(album, posixPath string) string {
	return fmt.Sprintf(`tell application "Photos"
  set albumExists to (count (albums whose name is "%s")) > 0
  if not albumExists then
    make new album named "%s"
  end if
  import (POSIX file "%s") into album "%s"
end tell`, album, album, posixPath, album)
}

// importToPhotos imports the file at filePath into the named album.
func importToPhotos(filePath, album string) error {
	cmd := exec.Command("osascript", "-e", buildImportScript(album, filePath))
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("osascript import failed: %v: %s", err, out)
	}
	return nil
}
```

- [ ] **Step 4: Remove the old `importToPhotos` from `main.go`**

Delete the entire `func importToPhotos(...) bool { ... }` block (the one containing the border logic and the unreachable code after `return true`). The border logic is reimplemented in Task 5; the watcher call site is rewired in Task 7. Also delete the now-unused `isBorderedFile` function and the `strings` import if it is no longer used in `main.go`.

- [ ] **Step 5: Run test to verify it passes**

Run: `go test -run TestBuildImportScript -v`
Expected: PASS.

- [ ] **Step 6: Verify build + vet**

Run: `go build ./... && go vet ./...`
Expected: builds clean; no "unreachable code" warning.

> Note: `main.go` may not compile yet if the watcher still references the removed `importToPhotos` signature — if so, temporarily comment out the call site; it is rewired in Task 7. Prefer to do Task 7 immediately after if the build breaks.

- [ ] **Step 7: Commit**

```bash
git add photos.go photos_test.go main.go
git commit -m "fix: correct album-exists logic, remove dead code (bugs #1,#2,#4)"
```

---

## Task 3: ImageMagick binary detection (bug #6)

**Files:**
- Create: `border.go`
- Create/append: `border_test.go`

- [ ] **Step 1: Write the failing test**

Create `border_test.go`:

```go
package main

import "testing"

func TestFindImageMagick_ReturnsAPath(t *testing.T) {
	path, err := findImageMagick()
	if err != nil {
		t.Skipf("ImageMagick not installed in this environment: %v", err)
	}
	if path == "" {
		t.Fatal("expected a non-empty path to magick/convert")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestFindImageMagick -v`
Expected: FAIL — `undefined: findImageMagick`.

- [ ] **Step 3: Create `border.go` with detection**

```go
package main

import (
	"fmt"
	"os"
	"os/exec"
)

// findImageMagick locates the ImageMagick CLI, preferring the v7 `magick`
// binary and falling back to the legacy `convert`. It searches PATH first,
// then common Homebrew/Intel install locations.
func findImageMagick() (string, error) {
	for _, name := range []string{"magick", "convert"} {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	for _, p := range []string{
		"/opt/homebrew/bin/magick",
		"/usr/local/bin/magick",
		"/opt/homebrew/bin/convert",
		"/usr/local/bin/convert",
	} {
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("ImageMagick not found: install it (brew install imagemagick) or put 'magick'/'convert' on PATH")
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -run TestFindImageMagick -v`
Expected: PASS (ImageMagick is installed here).

- [ ] **Step 5: Commit**

```bash
git add border.go border_test.go
git commit -m "feat: detect ImageMagick binary, magick preferred (bug #6)"
```

---

## Task 4: BorderOptions, presets, and the pure arg-builder

**Files:**
- Modify: `border.go`
- Append: `border_test.go`

- [ ] **Step 1: Write the failing tests**

Append to `border_test.go`:

```go
func argsContain(args []string, sub string) bool {
	for _, a := range args {
		if a == sub {
			return true
		}
	}
	return false
}

func TestBuildConvertArgs_None_OnlyWhiteBorder(t *testing.T) {
	args := buildConvertArgs("in.jpg", "out.jpg", BorderOptions{PaperPx: 40, Style: "none"}, 123, 100, 80)
	if !argsContain(args, "white") || !argsContain(args, "40x40") {
		t.Errorf("expected a 40px white border; got %v", args)
	}
	if argsContain(args, "-spread") {
		t.Errorf("none style must not roughen; got %v", args)
	}
	if args[0] != "in.jpg" || args[len(args)-1] != "out.jpg" {
		t.Errorf("expected src first and dst last; got %v", args)
	}
}

func TestBuildConvertArgs_Carrier_RoughensWithSeed(t *testing.T) {
	args := buildConvertArgs("in.jpg", "out.jpg", BorderOptions{PaperPx: 20, Style: "carrier"}, 999, 100, 80)
	if !argsContain(args, "-spread") || !argsContain(args, "-threshold") {
		t.Errorf("carrier must roughen the rebate; got %v", args)
	}
	if !argsContain(args, "999") {
		t.Errorf("seed must be passed to ImageMagick; got %v", args)
	}
	if !argsContain(args, "20x20") {
		t.Errorf("expected 20px white paper border; got %v", args)
	}
	if args[len(args)-1] != "out.jpg" {
		t.Errorf("dst must be last; got %v", args)
	}
	// inner mask canvas = (w + 2*core + 2*rag) x (h + 2*core + 2*rag)
	// carrier core=6 rag=10 -> 100+32=132 x 80+32=112
	if !argsContain(args, "132x112") {
		t.Errorf("expected mask canvas 132x112; got %v", args)
	}
}

func TestBuildConvertArgs_UnknownStyleHasPresetEntry(t *testing.T) {
	for _, s := range []string{"carrier", "brush", "rebate"} {
		if _, ok := presets[s]; !ok {
			t.Errorf("missing preset %q", s)
		}
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test -run TestBuildConvertArgs -v`
Expected: FAIL — `undefined: buildConvertArgs` / `BorderOptions` / `presets`.

- [ ] **Step 3: Add types, presets, and `buildConvertArgs` to `border.go`**

Add to `border.go`:

```go
// BorderOptions configures the border applied to an image.
type BorderOptions struct {
	PaperPx int    // width of the outer white paper border, in pixels
	Style   string // none | line | carrier | brush | rebate
}

type presetParams struct {
	core   int     // solid black frame thickness (px) before raggedness
	rag    int     // ragged margin width (px) where the edge breaks up
	spread int     // ImageMagick -spread amount; higher = more irregular
	blur   float64 // blur sigma applied before re-thresholding the mask
}

// presets define the roughening parameters per film-edge style.
var presets = map[string]presetParams{
	"carrier": {core: 6, rag: 10, spread: 4, blur: 1.0},
	"brush":   {core: 10, rag: 30, spread: 18, blur: 2.5},
	"rebate":  {core: 3, rag: 6, spread: 1, blur: 0.6},
}

// buildConvertArgs returns the ImageMagick argument vector (excluding the
// binary) that composites a film-reverse border onto src and writes dst.
//
// Pipeline for the rough styles: build a wobbly-edged white blob mask
// (a rectangle whose edge is broken up by -spread + blur + threshold),
// composite a black fill through that mask onto a white canvas to get a
// ragged black rebate, center the source image inside it, then add the
// outer white paper border. The seed makes -spread reproducible per call;
// a fresh seed per invocation yields a unique edge each time.
func buildConvertArgs(src, dst string, opts BorderOptions, seed int64, w, h int) []string {
	paper := fmt.Sprintf("%dx%d", opts.PaperPx, opts.PaperPx)

	switch opts.Style {
	case "none":
		return []string{src,
			"-bordercolor", "white", "-border", paper,
			"-quality", "95", dst}
	case "line":
		return []string{src,
			"-bordercolor", "black", "-border", "6x6",
			"-bordercolor", "white", "-border", paper,
			"-quality", "95", dst}
	}

	p := presets[opts.Style]
	iw, ih := w+2*p.core, h+2*p.core
	mw, mh := iw+2*p.rag, ih+2*p.rag

	return []string{
		"(", "-size", fmt.Sprintf("%dx%d", mw, mh), "xc:white", ")",
		"(", "-size", fmt.Sprintf("%dx%d", mw, mh), "xc:black", ")",
		"(", "-size", fmt.Sprintf("%dx%d", iw, ih), "xc:white",
		"-bordercolor", "black", "-border", fmt.Sprintf("%dx%d", p.rag, p.rag),
		"-seed", fmt.Sprintf("%d", seed),
		"-virtual-pixel", "black",
		"-spread", fmt.Sprintf("%d", p.spread),
		"-blur", fmt.Sprintf("0x%g", p.blur),
		"-threshold", "50%", ")",
		"-compose", "over", "-composite",
		"(", src, ")",
		"-gravity", "center", "-compose", "over", "-composite",
		"-bordercolor", "white", "-border", paper,
		"-quality", "95",
		dst,
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test -run TestBuildConvertArgs -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add border.go border_test.go
git commit -m "feat: pure buildConvertArgs with film-edge presets"
```

---

## Task 5: ApplyFilmBorder executor + integration test

**Files:**
- Modify: `border.go`
- Append: `border_test.go`

- [ ] **Step 1: Write the failing integration test**

Append to `border_test.go`:

```go
import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
)

func writeFixtureJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{200, 30, 30, 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyFilmBorder_ProducesLargerValidJPEG(t *testing.T) {
	if _, err := findImageMagick(); err != nil {
		t.Skipf("ImageMagick not installed: %v", err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "src.jpg")
	dst := filepath.Join(dir, "out.jpg")
	writeFixtureJPEG(t, src, 100, 80)

	if err := ApplyFilmBorder(src, dst, BorderOptions{PaperPx: 20, Style: "carrier"}); err != nil {
		t.Fatalf("ApplyFilmBorder failed: %v", err)
	}

	f, err := os.Open(dst)
	if err != nil {
		t.Fatalf("output not created: %v", err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatalf("output is not a valid image: %v", err)
	}
	// carrier core=6 rag=10 -> frame 16/side; paper 20/side.
	// width  = 100 + 2*16 + 2*20 = 172 ; height = 80 + 2*16 + 2*20 = 152
	if cfg.Width != 172 || cfg.Height != 152 {
		t.Errorf("expected 172x152, got %dx%d", cfg.Width, cfg.Height)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestApplyFilmBorder -v`
Expected: FAIL — `undefined: ApplyFilmBorder` (and `imageSize`).

- [ ] **Step 3: Add `imageSize` and `ApplyFilmBorder` to `border.go`**

Add imports `image`, `_ "image/jpeg"`, and `math/rand/v2` to `border.go`, then add:

```go
// imageSize returns the pixel dimensions of a JPEG without fully decoding it.
func imageSize(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

// ApplyFilmBorder reads src, applies the configured border, and writes dst.
// src is never modified. A fresh random seed makes every call's edge unique.
func ApplyFilmBorder(src, dst string, opts BorderOptions) error {
	bin, err := findImageMagick()
	if err != nil {
		return err
	}
	w, h, err := imageSize(src)
	if err != nil {
		return fmt.Errorf("reading image size: %w", err)
	}
	args := buildConvertArgs(src, dst, opts, rand.Int64(), w, h)
	cmd := exec.Command(bin, args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("imagemagick border failed: %v: %s", err, out)
	}
	return nil
}
```

The `border.go` import block should now read:

```go
import (
	"fmt"
	"image"
	_ "image/jpeg"
	"math/rand/v2"
	"os"
	"os/exec"
)
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -run TestApplyFilmBorder -v`
Expected: PASS, output `172x152`.

- [ ] **Step 5: Commit**

```bash
git add border.go border_test.go
git commit -m "feat: ApplyFilmBorder executor with integration test"
```

---

## Task 6: Debouncer (bug #7)

**Files:**
- Modify: `main.go` (add debouncer type)
- Create: `debounce_test.go`

- [ ] **Step 1: Write the failing test**

Create `debounce_test.go`:

```go
package main

import (
	"sync"
	"testing"
	"time"
)

func TestDebouncer_CollapsesRapidTriggers(t *testing.T) {
	var mu sync.Mutex
	calls := map[string]int{}
	d := newDebouncer(40*time.Millisecond, func(p string) {
		mu.Lock()
		calls[p]++
		mu.Unlock()
	})

	for i := 0; i < 5; i++ {
		d.trigger("a.jpg")
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(120 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if calls["a.jpg"] != 1 {
		t.Errorf("expected 1 collapsed call, got %d", calls["a.jpg"])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test -run TestDebouncer -v`
Expected: FAIL — `undefined: newDebouncer`.

- [ ] **Step 3: Add the debouncer to `main.go`**

Add (and ensure `sync` and `time` are imported):

```go
// debouncer collapses rapid repeated triggers for the same path into a single
// callback fired after the path has been quiet for `delay`.
type debouncer struct {
	mu     sync.Mutex
	timers map[string]*time.Timer
	delay  time.Duration
	fn     func(string)
}

func newDebouncer(delay time.Duration, fn func(string)) *debouncer {
	return &debouncer{timers: map[string]*time.Timer{}, delay: delay, fn: fn}
}

func (d *debouncer) trigger(path string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if t, ok := d.timers[path]; ok {
		t.Stop()
	}
	d.timers[path] = time.AfterFunc(d.delay, func() {
		d.mu.Lock()
		delete(d.timers, path)
		d.mu.Unlock()
		d.fn(path)
	})
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test -run TestDebouncer -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add main.go debounce_test.go
git commit -m "feat: add debouncer to collapse fsnotify events (bug #7)"
```

---

## Task 7: Wire CLI flags + orchestration (bugs #3, #5; feature flags)

**Files:**
- Modify: `main.go`

This task rewrites the watcher and `main` to use the new pieces, fixes the destructive in-place border (#3) by writing border output to a temp file and never mutating the source before a successful import, and adds the `--film-style` flag.

- [ ] **Step 1: Replace the variable block and `main` in `main.go`**

```go
var (
	watchDir   string
	albumName  string
	borderSize int
	filmStyle  string
)

var validStyles = map[string]bool{
	"none": true, "line": true, "carrier": true, "brush": true, "rebate": true,
}

func main() {
	rootCmd := &cobra.Command{
		Use:   "pimporter",
		Short: "Import JPG files into a Photos album on macOS, with optional film borders",
		RunE: func(cmd *cobra.Command, args []string) error {
			borderEnabled := cmd.Flags().Changed("border")
			if borderEnabled && !validStyles[filmStyle] {
				return fmt.Errorf("invalid --film-style %q (want none|line|carrier|brush|rebate)", filmStyle)
			}
			paper := borderSize
			if paper <= 0 {
				paper = 50
			}
			opts := BorderOptions{PaperPx: paper, Style: filmStyle}
			return watchDirectory(watchDir, albumName, borderEnabled, opts)
		},
	}

	rootCmd.Flags().StringVarP(&watchDir, "watch", "w", "", "Directory to watch for JPG files")
	rootCmd.Flags().StringVarP(&albumName, "album", "a", "", "Album to import JPG files into")
	rootCmd.Flags().IntVarP(&borderSize, "border", "b", -1, "Add a white paper border N px wide (default 50)")
	rootCmd.Flags().Lookup("border").NoOptDefVal = "50"
	rootCmd.Flags().StringVar(&filmStyle, "film-style", "carrier", "Film edge style: none|line|carrier|brush|rebate")
	rootCmd.MarkFlagRequired("watch")
	rootCmd.MarkFlagRequired("album")

	if err := rootCmd.Execute(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Replace `watchDirectory` and add `processFile`**

```go
func watchDirectory(dir, album string, borderEnabled bool, opts BorderOptions) error {
	if borderEnabled {
		if _, err := findImageMagick(); err != nil {
			return err // fail fast: a border was requested but IM is missing
		}
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer watcher.Close()

	d := newDebouncer(750*time.Millisecond, func(path string) {
		processFile(path, album, borderEnabled, opts)
	})

	go func() {
		for {
			select {
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create) == 0 {
					continue
				}
				ext := strings.ToLower(filepath.Ext(event.Name))
				if ext == ".jpg" || ext == ".jpeg" {
					d.trigger(event.Name)
				}
			case err, ok := <-watcher.Errors:
				if !ok {
					return
				}
				log.Println("watch error:", err)
			}
		}
	}()

	if err := watcher.Add(dir); err != nil {
		return err
	}
	select {} // block forever
}

// processFile borders (optionally) and imports a single file, deleting the
// original only after a successful import. The source is never modified.
func processFile(path, album string, borderEnabled bool, opts BorderOptions) {
	if !waitForStableSize(path, 300*time.Millisecond, 10) {
		log.Printf("file never settled, skipping: %s", path)
		return
	}

	finalPath := path
	if borderEnabled {
		tmp := filepath.Join(os.TempDir(),
			fmt.Sprintf("pimporter-%d-%s", rand.Int64(), filepath.Base(path)))
		if err := ApplyFilmBorder(path, tmp, opts); err != nil {
			log.Printf("border failed for %s (leaving original untouched): %v", path, err)
			return
		}
		defer os.Remove(tmp)
		finalPath = tmp
	}

	fmt.Printf("Importing: %s\n", path)
	if err := importToPhotos(finalPath, album); err != nil {
		log.Printf("import failed for %s: %v", path, err)
		return
	}
	fmt.Printf("Imported %s into album %q\n", path, album)
	deleteFile(path) // delete the original only on success
}

// waitForStableSize returns true once the file size is unchanged across two
// consecutive checks, polling up to maxChecks times.
func waitForStableSize(path string, interval time.Duration, maxChecks int) bool {
	var last int64 = -1
	for i := 0; i < maxChecks; i++ {
		fi, err := os.Stat(path)
		if err != nil {
			return false
		}
		if fi.Size() == last {
			return true
		}
		last = fi.Size()
		time.Sleep(interval)
	}
	return true
}
```

- [ ] **Step 3: Fix the import block of `main.go`**

Ensure `main.go` imports exactly what it now uses:

```go
import (
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/spf13/cobra"
)
```

Keep the existing `deleteFile` function as-is.

- [ ] **Step 4: Build, vet, format, full test run**

Run: `gofmt -l . && go vet ./... && go build ./... && go test ./...`
Expected: no gofmt output; no vet warnings; build OK; tests PASS (integration test runs since IM is installed).

- [ ] **Step 5: Commit**

```bash
git add main.go
git commit -m "feat: film-style flag + temp-file pipeline, fix destructive border (bugs #3,#5)"
```

---

## Task 8: Reconcile plist and Makefile (bug #10)

**Files:**
- Modify: `com.Photonomic.pimporter.plist`
- Modify: `Makefile`

- [ ] **Step 1: Rewrite `com.Photonomic.pimporter.plist`**

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.Photonomic.pimporter</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/pimporter</string>
        <string>--watch</string>
        <string>/Users/matt/Pictures/Leica/Exports</string>
        <string>--album</string>
        <string>InstagramMe</string>
    </array>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
</dict>
</plist>
```

- [ ] **Step 2: Update the Makefile `PLIST_FILE` so the generated name matches the repo file**

In `Makefile`, change the line:

```make
PLIST_FILE = com.Photonomic.photoimporter.plist
```

to:

```make
PLIST_FILE = com.Photonomic.pimporter.plist
```

and change the generated Label line in the `create-service` target from:

```make
	echo '    <string>com.Photonomic.photoimporter</string>' >> ~/Library/LaunchAgents/$(PLIST_FILE)
```

to:

```make
	echo '    <string>com.Photonomic.pimporter</string>' >> ~/Library/LaunchAgents/$(PLIST_FILE)
```

- [ ] **Step 3: Verify the Makefile still parses**

Run: `make -n create-service`
Expected: prints the echo commands referencing `com.Photonomic.pimporter.plist`; no errors.

- [ ] **Step 4: Commit**

```bash
git add com.Photonomic.pimporter.plist Makefile
git commit -m "fix: reconcile plist name/paths and add --album (bug #10)"
```

---

## Task 9: Manual render-approval loop + README

**Files:**
- Modify: `main.go` (add a `render` subcommand for offline visual review)
- Modify: `README.md`

A `render` subcommand applies a border to one file and writes the result without
touching Photos — the clean way to eyeball the presets during tuning. It reuses
`ApplyFilmBorder`, so it is genuinely useful beyond this task; keep it.

- [ ] **Step 1: Add the `render` subcommand in `main.go`**

In `main()`, after creating `rootCmd` and before `rootCmd.Execute()`, register:

```go
var renderStyle string
var renderBorder int
renderCmd := &cobra.Command{
	Use:   "render <src> <dst>",
	Short: "Apply a film border to one file and write it (no Photos import)",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !validStyles[renderStyle] {
			return fmt.Errorf("invalid --film-style %q", renderStyle)
		}
		paper := renderBorder
		if paper <= 0 {
			paper = 50
		}
		return ApplyFilmBorder(args[0], args[1], BorderOptions{PaperPx: paper, Style: renderStyle})
	},
}
renderCmd.Flags().StringVar(&renderStyle, "film-style", "carrier", "Film edge style")
renderCmd.Flags().IntVarP(&renderBorder, "border", "b", 50, "White paper border width (px)")
rootCmd.AddCommand(renderCmd)
```

- [ ] **Step 2: Build the binary**

Run: `go build -o bin/pimporter .`
Expected: builds clean.

- [ ] **Step 3: Render every preset against a real test image**

```bash
mkdir -p /tmp/pimporter-samples
magick -size 1000x800 gradient:steelblue-black /tmp/pimporter-samples/test.jpg
for style in line carrier brush rebate; do
  ./bin/pimporter render /tmp/pimporter-samples/test.jpg \
    /tmp/pimporter-samples/out-$style.jpg --border 60 --film-style $style
done
open /tmp/pimporter-samples/out-*.jpg
```

Expected: four output files, each a valid JPEG larger than the source.

**Reviewer action:** compare `out-*.jpg` against the three reference samples and
adjust the `presets` constants (`core`, `rag`, `spread`, `blur`) in `border.go`
until each preset matches its target look; re-render after each change. The unit
test `TestBuildConvertArgs_Carrier_RoughensWithSeed` asserts the `132x112`
canvas for carrier `core=6 rag=10` — if you change those values, update that
assertion to match.

- [ ] **Step 4: Update `README.md`**

Add a "Film borders" section documenting the `--border` and `--film-style` flags and the five styles (`none`, `line`, `carrier`, `brush`, `rebate`), the `render` subcommand, and the ImageMagick runtime dependency (`brew install imagemagick`).

- [ ] **Step 5: Final verification**

Run: `gofmt -l . && go vet ./... && go test ./...`
Expected: clean format, no vet warnings, all tests PASS.

- [ ] **Step 6: Commit**

```bash
git add README.md border.go border_test.go main.go
git commit -m "docs: document film borders; add render subcommand; finalize tuning"
```

---

## Done criteria
- `go test ./...`, `go vet ./...`, `gofmt -l .` all clean.
- All ten `TODO.md` bug items checked off.
- Five `--film-style` values work; bordered output never mutates the source; original deleted only after a successful import.
- Reviewer has visually approved the four rendered styles against the reference samples.
