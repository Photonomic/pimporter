package main

import (
	"fmt"
	"image/jpeg"
	"math/rand/v2"
	"os"
)

// BorderOptions configures the border applied to an image.
type BorderOptions struct {
	PaperPx int    // width of the outer white paper border, in pixels
	Style   string // none | line | brush
}

// validStyles is the canonical set of recognized film-edge styles.
var validStyles = map[string]bool{
	"none": true, "line": true, "brush": true, "carrier": true, "frame": true,
}

// ApplyFilmBorder reads the JPEG at src, renders the configured film border
// (pure Go — no external tools), and writes the result as JPEG to dst. src is
// never modified. A fresh random seed makes every call's edge unique.
func ApplyFilmBorder(src, dst string, opts BorderOptions) error {
	if !validStyles[opts.Style] {
		return fmt.Errorf("unknown film-style %q (want none|line|brush|carrier|frame)", opts.Style)
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	img, err := jpeg.Decode(in)
	if err != nil {
		return fmt.Errorf("decoding %s: %w", src, err)
	}

	out := renderFilmBorder(img, opts.PaperPx, opts.Style, rand.Uint64())

	of, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer of.Close()
	if err := jpeg.Encode(of, out, &jpeg.Options{Quality: 95}); err != nil {
		return fmt.Errorf("encoding %s: %w", dst, err)
	}
	return nil
}
