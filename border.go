package main

import (
	"fmt"
	"image"
	_ "image/jpeg"
	"math/rand/v2"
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

// validStyles is the canonical set of recognized film-edge styles.
var validStyles = map[string]bool{
	"none": true, "line": true, "carrier": true, "brush": true, "rebate": true,
}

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
	if !validStyles[opts.Style] {
		return fmt.Errorf("unknown film-style %q (want none|line|carrier|brush|rebate)", opts.Style)
	}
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
