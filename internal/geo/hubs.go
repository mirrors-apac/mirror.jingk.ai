package geo

import (
	"image"
	"maps"
	"math"
	"slices"
)

const (
	hubGridWidth  = 2048
	hubGridHeight = 1024
	hubRadius     = 3
	hubThreshold  = 0.1
)

type lightGrid struct {
	w, h   int
	values []float64
}

func newLightGrid(img image.Image) lightGrid {
	g := lightGrid{w: hubGridWidth, h: hubGridHeight, values: make([]float64, hubGridWidth*hubGridHeight)}
	b := img.Bounds()
	sx := float64(b.Dx()) / float64(g.w)
	sy := float64(b.Dy()) / float64(g.h)
	raw := make([]float64, len(g.values))
	for y := range g.h {
		for x := range g.w {
			var sum float64
			n := 0
			for py := int(float64(y) * sy); py < int(float64(y+1)*sy); py++ {
				for px := int(float64(x) * sx); px < int(float64(x+1)*sx); px++ {
					r, _, _, _ := img.At(b.Min.X+px, b.Min.Y+py).RGBA()
					sum += float64(r) / 0xffff
					n++
				}
			}
			if n > 0 {
				raw[y*g.w+x] = sum / float64(n)
			}
		}
	}
	g.values = raw
	return g
}

func (g lightGrid) cell(x, y int) (lon, lat float64) {
	return (float64(x)+0.5)/float64(g.w)*360 - 180, 90 - (float64(y)+0.5)/float64(g.h)*180
}

func (a *Atlas) WithHubs(lights image.Image) *Atlas {
	g := newLightGrid(lights)
	out := make([]Region, 0, len(a.regions))
	for _, r := range a.regions {
		r.Hub = g.brightest(r)
		out = append(out, r)
	}
	return NewAtlas(out)
}

func (g lightGrid) brightest(r Region) *Point {
	minLon, minLat, maxLon, maxLat := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, poly := range r.Polygons {
		if len(poly) == 0 {
			continue
		}
		for _, p := range poly[0] {
			minLon, maxLon = math.Min(minLon, p[0]), math.Max(maxLon, p[0])
			minLat, maxLat = math.Min(minLat, p[1]), math.Max(maxLat, p[1])
		}
	}
	if math.IsInf(minLon, 0) {
		return nil
	}
	x0 := max(0, int((minLon+180)/360*float64(g.w)))
	x1 := min(g.w-1, int((maxLon+180)/360*float64(g.w)))
	y0 := max(0, int((90-maxLat)/180*float64(g.h)))
	y1 := min(g.h-1, int((90-minLat)/180*float64(g.h)))

	inside := map[int]float64{}
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			lon, lat := g.cell(x, y)
			if r.Contains(Point{lon, lat}) {
				inside[y*g.w+x] = g.values[y*g.w+x]
			}
		}
	}

	cells := slices.Sorted(maps.Keys(inside))
	var best *Point
	bestValue := math.Pow(hubThreshold, 3) * float64((2*hubRadius+1)*(2*hubRadius+1))
	for _, idx := range cells {
		x, y := idx%g.w, idx/g.w
		var sum float64
		for dy := -hubRadius; dy <= hubRadius; dy++ {
			for dx := -hubRadius; dx <= hubRadius; dx++ {
				v := inside[(y+dy)*g.w+x+dx]
				sum += v * v * v
			}
		}
		if sum > bestValue {
			lon, lat := g.cell(x, y)
			bestValue = sum
			best = &Point{math.Round(lon*100) / 100, math.Round(lat*100) / 100}
		}
	}
	return best
}

func (r Region) Contains(p Point) bool {
	for _, poly := range r.Polygons {
		if len(poly) == 0 || !ringContains(poly[0], p) {
			continue
		}
		inHole := false
		for _, hole := range poly[1:] {
			if ringContains(hole, p) {
				inHole = true
				break
			}
		}
		if !inHole {
			return true
		}
	}
	return false
}

func ringContains(ring Ring, p Point) bool {
	inside := false
	for i, j := 0, len(ring)-1; i < len(ring); j, i = i, i+1 {
		a, b := ring[i], ring[j]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < (b[0]-a[0])*(p[1]-a[1])/(b[1]-a[1])+a[0] {
			inside = !inside
		}
	}
	return inside
}
