package render

import "math"

// traceContours returns closed outlines (in pixel coordinates, pixel
// centers at +0.5) where the field crosses 0.5, using marching squares with
// linear interpolation, then simplifies them to within tol pixels.
func traceContours(f []float32, w, h int, tol float64) [][][2]float64 {
	at := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= w || y >= h {
			return 0 // pad with "outside" so every contour closes
		}
		return float64(f[y*w+x])
	}
	type edge struct {
		x, y int
		vert bool
	}
	type seg struct{ a, b edge }
	var segs []seg
	point := map[edge][2]float64{}
	interp := func(e edge) [2]float64 {
		if p, ok := point[e]; ok {
			return p
		}
		x0, y0, x1, y1 := e.x, e.y, e.x+1, e.y
		if e.vert {
			x1, y1 = e.x, e.y+1
		}
		va, vb := at(x0, y0), at(x1, y1)
		t := 0.5
		if vb != va {
			t = math.Max(0, math.Min(1, (0.5-va)/(vb-va)))
		}
		p := [2]float64{float64(x0) + 0.5 + t*float64(x1-x0), float64(y0) + 0.5 + t*float64(y1-y0)}
		point[e] = p
		return p
	}
	for cy := -1; cy < h; cy++ {
		for cx := -1; cx < w; cx++ {
			tl, tr, br, bl := at(cx, cy), at(cx+1, cy), at(cx+1, cy+1), at(cx, cy+1)
			c := 0
			if tl >= 0.5 {
				c |= 8
			}
			if tr >= 0.5 {
				c |= 4
			}
			if br >= 0.5 {
				c |= 2
			}
			if bl >= 0.5 {
				c |= 1
			}
			top, bottom := edge{cx, cy, false}, edge{cx, cy + 1, false}
			left, right := edge{cx, cy, true}, edge{cx + 1, cy, true}
			centerIn := (tl+tr+br+bl)/4 >= 0.5
			add := func(a, b edge) { segs = append(segs, seg{a, b}) }
			switch c {
			case 1, 14:
				add(left, bottom)
			case 2, 13:
				add(bottom, right)
			case 3, 12:
				add(left, right)
			case 4, 11:
				add(top, right)
			case 6, 9:
				add(top, bottom)
			case 7, 8:
				add(left, top)
			case 5: // tr + bl inside
				if centerIn {
					add(left, top)
					add(bottom, right)
				} else {
					add(top, right)
					add(left, bottom)
				}
			case 10: // tl + br inside
				if centerIn {
					add(top, right)
					add(left, bottom)
				} else {
					add(left, top)
					add(bottom, right)
				}
			}
		}
	}

	// Link segments into closed loops via their shared edge points.
	byEdge := map[edge][]int{}
	for i, s := range segs {
		byEdge[s.a] = append(byEdge[s.a], i)
		byEdge[s.b] = append(byEdge[s.b], i)
	}
	used := make([]bool, len(segs))
	var loops [][][2]float64
	for start := range segs {
		if used[start] {
			continue
		}
		used[start] = true
		first := segs[start].a
		cur := segs[start].b
		loop := [][2]float64{interp(first), interp(cur)}
		for cur != first {
			next := -1
			for _, i := range byEdge[cur] {
				if !used[i] {
					next = i
					break
				}
			}
			if next < 0 {
				break // open (shouldn't happen with padding)
			}
			used[next] = true
			if segs[next].a == cur {
				cur = segs[next].b
			} else {
				cur = segs[next].a
			}
			if cur != first {
				loop = append(loop, interp(cur))
			}
		}
		if len(loop) >= 3 && perimeter(loop) > 4 {
			loops = append(loops, simplifyClosed(loop, tol))
		}
	}
	return loops
}

func perimeter(p [][2]float64) float64 {
	s := 0.0
	for i := range p {
		j := (i + 1) % len(p)
		s += math.Hypot(p[j][0]-p[i][0], p[j][1]-p[i][1])
	}
	return s
}

// simplifyClosed runs Ramer–Douglas–Peucker on a closed polygon.
func simplifyClosed(p [][2]float64, tol float64) [][2]float64 {
	if len(p) < 4 {
		return p
	}
	// Split at the point farthest from p[0] so both halves are open chains.
	far, best := 0, -1.0
	for i, q := range p {
		if d := math.Hypot(q[0]-p[0][0], q[1]-p[0][1]); d > best {
			far, best = i, d
		}
	}
	a := rdp(p[:far+1], tol)
	b := rdp(append(append([][2]float64{}, p[far:]...), p[0]), tol)
	out := append(a[:len(a)-1], b[:len(b)-1]...)
	if len(out) < 3 {
		return p
	}
	return out
}

func rdp(p [][2]float64, tol float64) [][2]float64 {
	if len(p) < 3 {
		return p
	}
	a, b := p[0], p[len(p)-1]
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dy)
	idx, max := 0, -1.0
	for i := 1; i < len(p)-1; i++ {
		var d float64
		if l == 0 {
			d = math.Hypot(p[i][0]-a[0], p[i][1]-a[1])
		} else {
			d = math.Abs(dy*p[i][0]-dx*p[i][1]+b[0]*a[1]-b[1]*a[0]) / l
		}
		if d > max {
			idx, max = i, d
		}
	}
	if max <= tol {
		return [][2]float64{a, b}
	}
	left := rdp(p[:idx+1], tol)
	right := rdp(p[idx:], tol)
	return append(left[:len(left)-1], right...)
}
