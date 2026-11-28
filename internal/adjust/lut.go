package adjust

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"sheetsmith/internal/params"
)

// LUT applies a .cube color lookup table (the format used by Resolve,
// Premiere, Photoshop and most free "film look" packs).
func init() {
	Register(170, PerPixel(Info{
		ID: "lut", Name: "Color LUT (.cube)", Category: "Color",
		Params: []params.Spec{
			params.File("file", "LUT file", "cube"),
			params.Slider("amount", "Intensity", 0, 100, 100, 1).WithUnit("%"),
		},
	}, func(v params.Values) PixelFunc {
		l, err := loadCube(v.String("file", ""))
		amt := v.Float("amount", 100) / 100
		if err != nil || l == nil {
			return func(r, g, b float64) (float64, float64, float64) { return r, g, b }
		}
		return func(r, g, b float64) (float64, float64, float64) {
			o := l.lookup(r, g, b)
			return r + (o[0]-r)*amt, g + (o[1]-g)*amt, b + (o[2]-b)*amt
		}
	}))
}

type cubeLUT struct {
	size     int // N for 3D (N³ entries) or 1D length
	is3D     bool
	data     [][3]float64 // red changes fastest
	min, max [3]float64
}

func (l *cubeLUT) lookup(r, g, b float64) [3]float64 {
	in := [3]float64{r, g, b}
	for c := range in {
		in[c] = clamp01((in[c] - l.min[c]) / (l.max[c] - l.min[c]))
	}
	n := float64(l.size - 1)
	if !l.is3D {
		var o [3]float64
		for c := 0; c < 3; c++ {
			x := in[c] * n
			i := min(int(x), l.size-2)
			f := x - float64(i)
			o[c] = l.data[i][c]*(1-f) + l.data[i+1][c]*f
		}
		return o
	}
	x, y, z := in[0]*n, in[1]*n, in[2]*n
	x0, y0, z0 := min(int(x), l.size-2), min(int(y), l.size-2), min(int(z), l.size-2)
	fx, fy, fz := x-float64(x0), y-float64(y0), z-float64(z0)
	at := func(i, j, k int) [3]float64 { return l.data[i+j*l.size+k*l.size*l.size] }
	var o [3]float64
	for c := 0; c < 3; c++ { // trilinear
		c00 := at(x0, y0, z0)[c]*(1-fx) + at(x0+1, y0, z0)[c]*fx
		c10 := at(x0, y0+1, z0)[c]*(1-fx) + at(x0+1, y0+1, z0)[c]*fx
		c01 := at(x0, y0, z0+1)[c]*(1-fx) + at(x0+1, y0, z0+1)[c]*fx
		c11 := at(x0, y0+1, z0+1)[c]*(1-fx) + at(x0+1, y0+1, z0+1)[c]*fx
		o[c] = (c00*(1-fy)+c10*fy)*(1-fz) + (c01*(1-fy)+c11*fy)*fz
	}
	return o
}

var cubeCache = struct {
	sync.Mutex
	m map[string]cubeEntry
}{m: map[string]cubeEntry{}}

type cubeEntry struct {
	mod time.Time
	lut *cubeLUT
	err error
}

// loadCube parses a .cube file, cached until the file changes.
func loadCube(path string) (*cubeLUT, error) {
	if path == "" {
		return nil, nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	cubeCache.Lock()
	defer cubeCache.Unlock()
	if e, ok := cubeCache.m[path]; ok && e.mod.Equal(st.ModTime()) {
		return e.lut, e.err
	}
	l, err := parseCube(path)
	cubeCache.m[path] = cubeEntry{mod: st.ModTime(), lut: l, err: err}
	return l, err
}

func parseCube(path string) (*cubeLUT, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	l := &cubeLUT{max: [3]float64{1, 1, 1}}
	sc := bufio.NewScanner(f)
	triple := func(fields []string) ([3]float64, error) {
		var t [3]float64
		if len(fields) < 3 {
			return t, fmt.Errorf("expected 3 numbers")
		}
		for i := 0; i < 3; i++ {
			v, err := strconv.ParseFloat(fields[i], 64)
			if err != nil || math.IsNaN(v) {
				return t, fmt.Errorf("bad number %q", fields[i])
			}
			t[i] = v
		}
		return t, nil
	}
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		fields := strings.Fields(line)
		switch strings.ToUpper(fields[0]) {
		case "TITLE":
		case "LUT_3D_SIZE", "LUT_1D_SIZE":
			if len(fields) < 2 {
				return nil, fmt.Errorf("%s: missing size", fields[0])
			}
			n, err := strconv.Atoi(fields[1])
			if err != nil || n < 2 || n > 256 {
				return nil, fmt.Errorf("unsupported LUT size %q", fields[1])
			}
			l.size, l.is3D = n, strings.EqualFold(fields[0], "LUT_3D_SIZE")
		case "DOMAIN_MIN":
			if l.min, err = triple(fields[1:]); err != nil {
				return nil, err
			}
		case "DOMAIN_MAX":
			if l.max, err = triple(fields[1:]); err != nil {
				return nil, err
			}
		default:
			t, err := triple(fields)
			if err != nil {
				continue // unknown keyword lines are ignored, as per spec
			}
			l.data = append(l.data, t)
		}
	}
	want := l.size
	if l.is3D {
		want = l.size * l.size * l.size
	}
	if l.size == 0 || len(l.data) != want {
		return nil, fmt.Errorf("LUT has %d entries, expected %d", len(l.data), want)
	}
	for c := 0; c < 3; c++ {
		if l.max[c] <= l.min[c] {
			return nil, fmt.Errorf("invalid DOMAIN_MIN/MAX")
		}
	}
	return l, nil
}
