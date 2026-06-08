package main

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"
)

// refWidth is the resolution the brush parameters were tuned at; all pixel
// dimensions scale relative to this so the border looks identical regardless
// of the imported photo's resolution.
const refWidth = 1400.0

// brushParams are the resolved (pixel) parameters used to render one border.
// Derived from measuring real liquid-emulsion / painted-developer prints:
// a solid even black band, a nearly clean inner edge, a finely-ragged outer
// edge with light spatter, and solid, slightly-rounded corners.
type brushParams struct {
	thick    float64 // solid black band thickness
	paper    float64 // white paper margin beyond the black
	ragAmp   float64 // fine outer-edge raggedness amplitude
	ragWl    float64 // fine raggedness wavelength
	coarseA  float64 // slow thickness-variation amplitude
	coarseWl float64 // slow thickness-variation wavelength
	innerAmp float64 // gentle inner-edge encroachment over the image
	innerWl  float64 // inner wobble wavelength
	spatter  float64 // spatter probability per perimeter pixel
	spReach  float64 // how far spatter throws beyond the edge
	fleck    int     // spatter fleck radius
}

// paramsForStyle resolves the per-style parameters for a photo of width w.
func paramsForStyle(style string, w, paperPx int) brushParams {
	s := float64(w) / refWidth
	switch style {
	case "brush":
		return brushParams{
			thick: 24 * s, paper: float64(paperPx),
			ragAmp: 3.4 * s, ragWl: 7 * s,
			coarseA: 4 * s, coarseWl: 130 * s,
			innerAmp: 2.2 * s, innerWl: 240 * s,
			spatter: 0.018, spReach: 7 * s, fleck: int(s + 0.5),
		}
	case "line":
		// clean thin black frame: no raggedness, spatter or wobble
		return brushParams{thick: 7 * s, paper: float64(paperPx), fleck: 0}
	default: // "none"
		return brushParams{thick: 0, paper: float64(paperPx), fleck: 0}
	}
}

// smoothNoise1D returns length values in [0,1], cosine-interpolated between
// random control points spaced wavelength apart.
func smoothNoise1D(rng *rand.Rand, length int, wavelength float64) []float64 {
	if wavelength < 1 {
		wavelength = 1
	}
	n := int(float64(length)/wavelength) + 3
	pts := make([]float64, n)
	for i := range pts {
		pts[i] = rng.Float64()
	}
	out := make([]float64, length)
	for x := 0; x < length; x++ {
		fx := float64(x) / wavelength
		i := int(fx)
		frac := fx - float64(i)
		f := (1 - math.Cos(frac*math.Pi)) / 2
		out[x] = pts[i]*(1-f) + pts[i+1]*f
	}
	return out
}

// thicknessProfile builds the per-position outer-thickness for one edge.
// Raggedness only eats inward, so the band stays solid.
func thicknessProfile(rng *rand.Rand, length int, p brushParams) []float64 {
	fine := smoothNoise1D(rng, length, p.ragWl)
	coarse := smoothNoise1D(rng, length, p.coarseWl)
	nick := smoothNoise1D(rng, length, p.ragWl*0.5)
	out := make([]float64, length)
	for i := 0; i < length; i++ {
		t := p.thick
		t += (coarse[i] - 0.5) * 2 * p.coarseA
		t -= fine[i] * p.ragAmp
		if nick[i] > 0.82 {
			t -= (nick[i] - 0.82) * 6 * p.ragAmp
		}
		if t < 1 {
			t = 1
		}
		out[i] = t
	}
	return out
}

func innerProfile(rng *rand.Rand, length int, p brushParams) []float64 {
	w := smoothNoise1D(rng, length, p.innerWl)
	out := make([]float64, length)
	for i := range out {
		v := (w[i] - 0.3) * p.innerAmp
		if v < 0 {
			v = 0
		}
		out[i] = v
	}
	return out
}

// renderFilmBorder composites src into a film border and returns the result.
// A fresh seed yields a unique edge each call. Style "none" adds only the
// white paper margin; "line" a clean thin frame; "brush" the full edge.
func renderFilmBorder(src image.Image, paperPx int, style string, seed uint64) *image.RGBA {
	b := src.Bounds()
	W0, H0 := b.Dx(), b.Dy()
	p := paramsForStyle(style, W0, paperPx)
	rng := rand.New(rand.NewPCG(seed, 0xda3e39cb94b95bdb))

	margin := int(p.thick + p.paper)
	CW, CH := W0+2*margin, H0+2*margin
	imgL, imgT := margin, margin
	imgR, imgB := imgL+W0, imgT+H0
	dst := image.NewRGBA(image.Rect(0, 0, CW, CH))

	at := func(x, y int) color.RGBA {
		pr, pg, pb, _ := src.At(b.Min.X+(x-imgL), b.Min.Y+(y-imgT)).RGBA()
		return color.RGBA{uint8(pr >> 8), uint8(pg >> 8), uint8(pb >> 8), 255}
	}

	// "none": just photo on white paper.
	if p.thick < 1 {
		for y := 0; y < CH; y++ {
			for x := 0; x < CW; x++ {
				if x >= imgL && x < imgR && y >= imgT && y < imgB {
					dst.Set(x, y, at(x, y))
				} else {
					dst.Set(x, y, color.RGBA{255, 255, 255, 255})
				}
			}
		}
		return dst
	}

	topT := thicknessProfile(rng, CW, p)
	botT := thicknessProfile(rng, CW, p)
	lefT := thicknessProfile(rng, CH, p)
	rigT := thicknessProfile(rng, CH, p)
	topI := innerProfile(rng, CW, p)
	botI := innerProfile(rng, CW, p)
	lefI := innerProfile(rng, CH, p)
	rigI := innerProfile(rng, CH, p)

	localThick := func(x, y int) float64 {
		left, right := x < imgL, x >= imgR
		top, bot := y < imgT, y >= imgB
		switch {
		case top && left:
			return math.Max(topT[x], lefT[y])
		case top && right:
			return math.Max(topT[x], rigT[y])
		case bot && left:
			return math.Max(botT[x], lefT[y])
		case bot && right:
			return math.Max(botT[x], rigT[y])
		case top:
			return topT[x]
		case bot:
			return botT[x]
		case left:
			return lefT[y]
		case right:
			return rigT[y]
		}
		return p.thick
	}
	distRect := func(x, y int) float64 {
		var dx, dy float64
		if x < imgL {
			dx = float64(imgL - x)
		} else if x >= imgR {
			dx = float64(x - imgR + 1)
		}
		if y < imgT {
			dy = float64(imgT - y)
		} else if y >= imgB {
			dy = float64(y - imgB + 1)
		}
		return math.Hypot(dx, dy)
	}

	for y := 0; y < CH; y++ {
		for x := 0; x < CW; x++ {
			if x >= imgL && x < imgR && y >= imgT && y < imgB {
				c := at(x, y)
				// gentle inner encroachment of black over the image edge
				dl, dr := x-imgL, imgR-1-x
				dt, db := y-imgT, imgB-1-y
				m := dl
				enc := lefI[y]
				if dr < m {
					m, enc = dr, rigI[y]
				}
				if dt < m {
					m, enc = dt, topI[x]
				}
				if db < m {
					m, enc = db, botI[x]
				}
				if cov := enc - float64(m) + 0.5; cov > 0 {
					c = mix(c, color.RGBA{0, 0, 0, 255}, clamp01(cov))
				}
				dst.Set(x, y, c)
				continue
			}
			cov := clamp01(localThick(x, y) - distRect(x, y) + 0.5)
			v := uint8(255 * (1 - cov))
			dst.Set(x, y, color.RGBA{v, v, v, 255})
		}
	}

	addSpatter(dst, rng, p, imgL, imgT, imgR, imgB, topT, botT, lefT, rigT)
	return dst
}

func addSpatter(dst *image.RGBA, rng *rand.Rand, p brushParams, imgL, imgT, imgR, imgB int, topT, botT, lefT, rigT []float64) {
	if p.spatter <= 0 {
		return
	}
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	fleck := func(cx, cy int) {
		r := p.fleck
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				x, y := cx+dx, cy+dy
				if x >= 0 && y >= 0 && x < w && y < h {
					dst.Set(x, y, color.RGBA{0, 0, 0, 255})
				}
			}
		}
	}
	for x := imgL; x < imgR; x++ {
		if rng.Float64() < p.spatter {
			fleck(x, imgT-int(topT[x]+1+rng.Float64()*p.spReach))
		}
		if rng.Float64() < p.spatter {
			fleck(x, imgB-1+int(botT[x]+1+rng.Float64()*p.spReach))
		}
	}
	for y := imgT; y < imgB; y++ {
		if rng.Float64() < p.spatter {
			fleck(imgL-int(lefT[y]+1+rng.Float64()*p.spReach), y)
		}
		if rng.Float64() < p.spatter {
			fleck(imgR-1+int(rigT[y]+1+rng.Float64()*p.spReach), y)
		}
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		255,
	}
}
