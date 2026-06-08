package main

import (
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func solidImage(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

func countBlackOutside(out *image.RGBA, imgL, imgT, imgR, imgB int) int {
	n := 0
	b := out.Rect
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			if x >= imgL && x < imgR && y >= imgT && y < imgB {
				continue
			}
			r, g, bl, _ := out.At(x, y).RGBA()
			if r>>8 < 40 && g>>8 < 40 && bl>>8 < 40 {
				n++
			}
		}
	}
	return n
}

func TestRenderFilmBorder_NoneDimsAndAllWhite(t *testing.T) {
	src := solidImage(120, 90, color.RGBA{200, 30, 30, 255})
	out := renderFilmBorder(src, 20, "none", 1) // margin = paper = 20
	if out.Rect.Dx() != 160 || out.Rect.Dy() != 130 {
		t.Fatalf("expected 160x130, got %dx%d", out.Rect.Dx(), out.Rect.Dy())
	}
	if got := countBlackOutside(out, 20, 20, 140, 110); got != 0 {
		t.Errorf("none style must have no black border; got %d black px", got)
	}
	r, g, b, _ := out.At(3, 3).RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Errorf("none border should be white; got %d,%d,%d", r>>8, g>>8, b>>8)
	}
}

func TestRenderFilmBorder_BrushHasSolidBlackBand(t *testing.T) {
	src := solidImage(700, 500, color.RGBA{200, 30, 30, 255})
	out := renderFilmBorder(src, 30, "brush", 7)
	margin := 42 // thick = 24*700/1400 = 12; margin = int(12+30)
	if got := countBlackOutside(out, margin, margin, margin+700, margin+500); got < 1000 {
		t.Errorf("brush should produce a solid black band; only %d black px", got)
	}
}

func TestRenderFilmBorder_LineHasBlackFrame(t *testing.T) {
	src := solidImage(700, 500, color.RGBA{200, 30, 30, 255})
	out := renderFilmBorder(src, 30, "line", 7)
	margin := 33 // thick = 7*700/1400 = 3.5; margin = int(3.5+30)
	if got := countBlackOutside(out, margin, margin, margin+700, margin+500); got < 100 {
		t.Errorf("line should produce a black frame; only %d black px", got)
	}
}

func TestRenderFilmBorder_UniquePerSeed(t *testing.T) {
	src := solidImage(700, 500, color.RGBA{200, 30, 30, 255})
	a := renderFilmBorder(src, 30, "brush", 1)
	b := renderFilmBorder(src, 30, "brush", 2)
	diff := 0
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Error("different seeds should yield different borders")
	}
}

func writeFixtureJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := solidImage(w, h, color.RGBA{200, 30, 30, 255})
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyFilmBorder_EndToEndProducesLargerJPEG(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.jpg")
	dst := filepath.Join(dir, "out.jpg")
	writeFixtureJPEG(t, src, 300, 200)

	if err := ApplyFilmBorder(src, dst, BorderOptions{PaperPx: 20, Style: "brush"}); err != nil {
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
	if cfg.Width <= 300 || cfg.Height <= 200 {
		t.Errorf("expected output larger than source, got %dx%d", cfg.Width, cfg.Height)
	}
}

func TestApplyFilmBorder_RejectsUnknownStyle(t *testing.T) {
	err := ApplyFilmBorder("in.jpg", "out.jpg", BorderOptions{PaperPx: 20, Style: "bogus"})
	if err == nil {
		t.Fatal("expected an error for an unknown film-style")
	}
}
