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
	thick    float64    // solid band thickness
	paper    float64    // white paper margin beyond the black
	ragAmp   float64    // fine outer-edge raggedness amplitude
	ragWl    float64    // fine raggedness wavelength
	coarseA  float64    // slow thickness-variation amplitude
	coarseWl float64    // slow thickness-variation wavelength
	innerAmp float64    // gentle inner-edge encroachment over the image
	innerWl  float64    // inner wobble wavelength
	spatter  float64    // spatter probability per perimeter pixel
	spReach  float64    // how far spatter throws beyond the edge
	fleck    int        // spatter fleck radius
	ink      color.RGBA // band colour (black for most; tinted for the film-rebate frame)
	notches  int        // number of film-edge registration notches (frame style)
	notchW   float64    // notch base width
	notchD   float64    // notch depth (intrusion into the image)
	strokes  int        // stray dotted stroke marks in the border
	strokeL  float64    // max stroke length
}

var black = color.RGBA{0, 0, 0, 255}

// paramsForStyle resolves the per-style parameters for a photo of width w.
func paramsForStyle(style string, w, paperPx int) brushParams {
	s := float64(w) / refWidth
	switch style {
	case "brush":
		// hand-brushed liquid-emulsion edge (the cow sample)
		return brushParams{
			thick: 24 * s, paper: float64(paperPx),
			ragAmp: 3.4 * s, ragWl: 7 * s,
			coarseA: 4 * s, coarseWl: 130 * s,
			innerAmp: 2.2 * s, innerWl: 240 * s,
			spatter: 0.005, spReach: 6 * s, fleck: int(s + 0.5),
			ink: black,
		}
	case "carrier":
		// filed negative-carrier rebate (the Porsche sample): a thin, SOLID,
		// nearly-straight black line with CRISP edges — not raggedy. Its
		// character is gentle low-frequency waviness and asymmetric thickness
		// (thin on some edges, thicker on others), with a clean inner edge and
		// effectively no spatter.
		return brushParams{
			thick: 11 * s, paper: float64(paperPx),
			ragAmp: 1 * s, ragWl: 34 * s, // barely-there, low-frequency edge imperfection
			coarseA: 4 * s, coarseWl: 130 * s, // mild thickness variation -> gentle, mostly straight
			innerAmp: 0, innerWl: 1,
			spatter: 0,
			ink:     black,
			fleck:   int(s + 0.5),
			strokes: 6, strokeL: 55 * s, // stray dotted brush/scratch marks
		}
	case "frame":
		// medium-format film rebate (the Warhol sample): a thin, even, tinted
		// rebate line with registration notches; almost clean edges.
		return brushParams{
			thick: 5 * s, paper: float64(paperPx),
			ragAmp: 1 * s, ragWl: 26 * s,
			coarseA: 1.2 * s, coarseWl: 300 * s,
			ink:     color.RGBA{18, 30, 34, 255}, // dark teal film base
			notches: 3, notchW: 22 * s, notchD: 11 * s,
		}
	case "line":
		// clean thin black frame: no raggedness, spatter or wobble
		return brushParams{thick: 7 * s, paper: float64(paperPx), ink: black}
	default: // "none"
		return brushParams{thick: 0, paper: float64(paperPx)}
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
					c = mix(c, p.ink, clamp01(cov))
				}
				dst.Set(x, y, c)
				continue
			}
			cov := clamp01(localThick(x, y) - distRect(x, y) + 0.5)
			dst.Set(x, y, mix(color.RGBA{255, 255, 255, 255}, p.ink, cov))
		}
	}

	addSpatter(dst, rng, p, imgL, imgT, imgR, imgB, topT, botT, lefT, rigT)
	if p.notches > 0 {
		addNotches(dst, rng, p, imgL, imgT, imgR, imgB)
	}
	if p.strokes > 0 {
		addStrokes(dst, rng, p, imgL, imgT, imgR, imgB, margin)
	}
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

// addNotches draws triangular film-edge registration notches intruding from
// the frame line into the image (the medium-format rebate look).
func addNotches(dst *image.RGBA, rng *rand.Rand, p brushParams, imgL, imgT, imgR, imgB int) {
	w2 := int(p.notchW / 2)
	d := int(p.notchD)
	if w2 < 1 || d < 1 {
		return
	}
	hwAt := func(step int) int { return int(float64(w2) * (1 - float64(step)/float64(d))) }
	for n := 0; n < p.notches; n++ {
		switch rng.IntN(4) {
		case 0: // top edge, apex pointing down into the image
			cx := imgL + w2 + rng.IntN(maxi(1, (imgR-imgL)-2*w2))
			for s := 0; s < d; s++ {
				for x := cx - hwAt(s); x <= cx+hwAt(s); x++ {
					setIn(dst, x, imgT+s, p.ink)
				}
			}
		case 1: // bottom edge
			cx := imgL + w2 + rng.IntN(maxi(1, (imgR-imgL)-2*w2))
			for s := 0; s < d; s++ {
				for x := cx - hwAt(s); x <= cx+hwAt(s); x++ {
					setIn(dst, x, imgB-1-s, p.ink)
				}
			}
		case 2: // left edge, apex pointing right
			cy := imgT + w2 + rng.IntN(maxi(1, (imgB-imgT)-2*w2))
			for s := 0; s < d; s++ {
				for y := cy - hwAt(s); y <= cy+hwAt(s); y++ {
					setIn(dst, imgL+s, y, p.ink)
				}
			}
		case 3: // right edge
			cy := imgT + w2 + rng.IntN(maxi(1, (imgB-imgT)-2*w2))
			for s := 0; s < d; s++ {
				for y := cy - hwAt(s); y <= cy+hwAt(s); y++ {
					setIn(dst, imgR-1-s, y, p.ink)
				}
			}
		}
	}
}

// addStrokes lays a few stray brush marks running PARALLEL to the border edges,
// offset into the paper margin. Each is a small Strassmann-style "hairy brush"
// (SIGGRAPH 1986): a bundle of bristles swept along the path, each carrying ink
// that depletes as it travels (so the mark breaks up and fades — dry-brush),
// with pressure tapering at the ends and per-bristle opacity.
func addStrokes(dst *image.RGBA, rng *rand.Rand, p brushParams, imgL, imgT, imgR, imgB, margin int) {
	for n := 0; n < p.strokes; n++ {
		edge := rng.IntN(4)
		off := p.thick + 2 + rng.Float64()*math.Max(2, float64(margin)-p.thick-3)

		alen := imgR - imgL
		if edge >= 2 {
			alen = imgB - imgT
		}
		length := float64(alen) * (0.16 + 0.4*rng.Float64())
		if length < 6 {
			continue
		}
		base := imgL + rng.IntN(maxi(1, imgR-imgL))
		if edge >= 2 {
			base = imgT + rng.IntN(maxi(1, imgB-imgT))
		}

		// brush bundle: a few bristles across a small width, each with its own
		// ink load that depletes (some run dry early -> broken streaks).
		nb := 3 + rng.IntN(4)
		width := 1.0 + float64(nb)*0.8
		load := make([]float64, nb)
		for b := range load {
			load[b] = 0.7 + 0.6*rng.Float64()
		}
		deplete := (0.45 + 0.6*rng.Float64()) / length
		wander := smoothNoise1D(rng, int(length)+2, math.Max(8, length/3)) // gentle drift
		taperIn := length * 0.10
		taperOut := length * 0.35

		for t := 0.0; t < length; t++ {
			env := smoothstep(0, taperIn, t) * smoothstep(0, taperOut, length-t) // pressure: lift at ends
			drift := (wander[int(t)] - 0.5) * 2.2
			for b := 0; b < nb; b++ {
				load[b] -= deplete * (0.4 + 1.4*rng.Float64()) // uneven, occasionally runs dry
				if load[b] <= 0.02 {
					continue
				}
				op := load[b] * env * 0.95
				if op < 0.03 {
					continue
				}
				perp := off + drift + (float64(b)/float64(nb-1)-0.5)*width
				switch edge {
				case 0:
					blendInk(dst, base+int(t), imgT-int(perp), p.ink, op)
				case 1:
					blendInk(dst, base+int(t), imgB+int(perp), p.ink, op)
				case 2:
					blendInk(dst, imgL-int(perp), base+int(t), p.ink, op)
				default:
					blendInk(dst, imgR+int(perp), base+int(t), p.ink, op)
				}
			}
		}
	}
}

func blendInk(dst *image.RGBA, x, y int, ink color.RGBA, op float64) {
	if x < 0 || y < 0 || x >= dst.Rect.Dx() || y >= dst.Rect.Dy() {
		return
	}
	dst.SetRGBA(x, y, mix(dst.RGBAAt(x, y), ink, clamp01(op)))
}

func setIn(dst *image.RGBA, x, y int, c color.RGBA) {
	if x >= 0 && y >= 0 && x < dst.Rect.Dx() && y < dst.Rect.Dy() {
		dst.SetRGBA(x, y, c)
	}
}

func maxi(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func smoothstep(lo, hi, x float64) float64 {
	if hi <= lo {
		return 1
	}
	t := clamp01((x - lo) / (hi - lo))
	return t * t * (3 - 2*t)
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
