package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func TestFindImageMagick_ReturnsAPath(t *testing.T) {
	path, err := findImageMagick()
	if err != nil {
		t.Skipf("ImageMagick not installed in this environment: %v", err)
	}
	if path == "" {
		t.Fatal("expected a non-empty path to magick/convert")
	}
}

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

func TestApplyFilmBorder_RejectsUnknownStyle(t *testing.T) {
	// The style guard runs before any I/O, so this needs no ImageMagick.
	err := ApplyFilmBorder("in.jpg", "out.jpg", BorderOptions{PaperPx: 20, Style: "bogus"})
	if err == nil {
		t.Fatal("expected an error for an unknown film-style")
	}
}
