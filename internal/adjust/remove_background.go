package adjust

import (
	"image"
	"math"

	"sheetsmith/internal/params"
)

// Remove Background makes a backdrop color transparent: the common case of
// artwork or a product photo on a plain (usually white) background. "Connected
// to edges" only removes background reachable from the border, so white
// areas inside the artwork (eyes, highlights) are kept.
func init() {
	Register(1, New(Info{
		ID: "remove-background", Name: "Remove Background", Category: "Cut-out",
		Params: []params.Spec{
			params.Select("source", "Background color", "auto",
				params.Opt("auto", "Detect from edges"), params.Opt("pick", "Choose color")),
			params.Color("color", "Color", "#ffffff").ShownWhen("source", "pick"),
			params.Select("mode", "Remove", "edges",
				params.Opt("edges", "Connected to edges"), params.Opt("everywhere", "Everywhere")),
			params.Slider("tolerance", "Tolerance", 0, 100, 20, 1).WithHelp("How different a color can be and still count as background"),
			params.Slider("softness", "Edge softness", 0, 100, 25, 1),
			params.Toggle("defringe", "Remove color fringe", true).WithHelp("Cleans the background color out of semi-transparent edges"),
		},
	}, removeBackground))
}

func removeBackground(img *image.NRGBA, v params.Values, _ Context) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w == 0 || h == 0 {
		return
	}
	var bg [3]float64
	if v.String("source", "auto") == "pick" {
		c, _ := params.ParseHexColor(v.String("color", "#ffffff"))
		bg = [3]float64{float64(c.R), float64(c.G), float64(c.B)}
	} else {
		var ok bool
		if bg, ok = edgeColor(img); !ok {
			return // nothing opaque on the border: already cut out
		}
	}
	tol := v.Float("tolerance", 20) / 100 * 0.6
	soft := v.Float("softness", 25)/100*0.3 + 0.004
	limit := tol + soft

	// dist is the normalized RGB distance (0..1) from the background color.
	dist := make([]float32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := img.Pix[y*img.Stride+x*4:]
			dr, dg, db := float64(p[0])-bg[0], float64(p[1])-bg[1], float64(p[2])-bg[2]
			dist[y*w+x] = float32(math.Sqrt(dr*dr+dg*dg+db*db) / (255 * math.Sqrt(3)))
		}
	}

	remove := make([]bool, w*h)
	if v.String("mode", "edges") == "everywhere" {
		for i, d := range dist {
			remove[i] = float64(d) < limit
		}
	} else {
		// Flood fill from the border through background-like (or already
		// transparent) pixels.
		passable := func(i int) bool { return float64(dist[i]) < limit || img.Pix[(i/w)*img.Stride+(i%w)*4+3] == 0 }
		queue := make([]int, 0, 2*(w+h))
		push := func(i int) {
			if !remove[i] && passable(i) {
				remove[i] = true
				queue = append(queue, i)
			}
		}
		for x := 0; x < w; x++ {
			push(x)
			push((h-1)*w + x)
		}
		for y := 0; y < h; y++ {
			push(y * w)
			push(y*w + w - 1)
		}
		for len(queue) > 0 {
			i := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			x, y := i%w, i/w
			if x > 0 {
				push(i - 1)
			}
			if x < w-1 {
				push(i + 1)
			}
			if y > 0 {
				push(i - w)
			}
			if y < h-1 {
				push(i + w)
			}
		}
	}

	defringe := v.Bool("defringe", true)
	for i, r := range remove {
		if !r {
			continue
		}
		p := img.Pix[(i/w)*img.Stride+(i%w)*4:]
		keep := smoothstep(tol, limit, float64(dist[i])) // 0 = fully background
		if keep <= 0 {
			p[3] = 0
			continue
		}
		if defringe && keep < 1 {
			// observed = keep·fg + (1-keep)·bg  →  solve for the foreground color.
			for c := 0; c < 3; c++ {
				fg := (float64(p[c]) - (1-keep)*bg[c]) / keep
				p[c] = uint8(math.Max(0, math.Min(255, fg)) + 0.5)
			}
		}
		p[3] = uint8(float64(p[3])*keep + 0.5)
	}
}

// edgeColor finds the most common color along the artwork's outer edge:
// the first opaque pixel from each side of every row and column (quantized,
// then averaged within the winning bucket). Sampling the artwork's own edge
// rather than the cell border matters when the image is inset or rotated.
func edgeColor(img *image.NRGBA) ([3]float64, bool) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	type acc struct{ r, g, b, n float64 }
	buckets := map[int]*acc{}
	opaque := func(x, y int) bool { return img.Pix[y*img.Stride+x*4+3] >= 200 }
	add := func(x, y int) {
		p := img.Pix[y*img.Stride+x*4:]
		k := int(p[0]>>4)<<8 | int(p[1]>>4)<<4 | int(p[2]>>4)
		a := buckets[k]
		if a == nil {
			a = &acc{}
			buckets[k] = a
		}
		a.r, a.g, a.b, a.n = a.r+float64(p[0]), a.g+float64(p[1]), a.b+float64(p[2]), a.n+1
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if opaque(x, y) {
				add(x, y)
				break
			}
		}
		for x := w - 1; x >= 0; x-- {
			if opaque(x, y) {
				add(x, y)
				break
			}
		}
	}
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			if opaque(x, y) {
				add(x, y)
				break
			}
		}
		for y := h - 1; y >= 0; y-- {
			if opaque(x, y) {
				add(x, y)
				break
			}
		}
	}
	var best *acc
	for _, a := range buckets {
		if best == nil || a.n > best.n {
			best = a
		}
	}
	if best == nil {
		return [3]float64{}, false
	}
	return [3]float64{best.r / best.n, best.g / best.n, best.b / best.n}, true
}
