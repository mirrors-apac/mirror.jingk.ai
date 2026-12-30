package geo

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
)

type Point = [2]float64

type Ring = []Point

type Polygon = []Ring

type Region struct {
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Label    Point     `json:"label"`
	Hub      *Point    `json:"hub,omitempty"`
	Polygons []Polygon `json:"polygons"`
}

func (r Region) Anchor() Point {
	if r.Hub != nil {
		return *r.Hub
	}
	return r.Label
}

type Atlas struct {
	regions []Region
}

type atlasFile struct {
	Regions []Region `json:"regions"`
}

func NewAtlas(regions []Region) *Atlas {
	out := slices.Clone(regions)
	slices.SortFunc(out, func(a, b Region) int { return cmp.Compare(a.Code, b.Code) })
	return &Atlas{regions: out}
}

func ReadAtlas(r io.Reader) (*Atlas, error) {
	var f atlasFile
	if err := json.NewDecoder(r).Decode(&f); err != nil {
		return nil, fmt.Errorf("decode atlas: %w", err)
	}
	for _, region := range f.Regions {
		if len(region.Code) != 2 {
			return nil, fmt.Errorf("atlas region %q has no two-letter code", region.Name)
		}
	}
	return NewAtlas(f.Regions), nil
}

func (a *Atlas) Write(w io.Writer) error {
	return json.NewEncoder(w).Encode(atlasFile{Regions: a.regions})
}

func (a *Atlas) Regions() []Region {
	return a.regions
}

type naturalEarth struct {
	Type     string `json:"type"`
	Features []struct {
		Properties map[string]any `json:"properties"`
		Geometry   struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func ReadNaturalEarth(r io.Reader) (*Atlas, error) {
	var fc naturalEarth
	if err := json.NewDecoder(r).Decode(&fc); err != nil {
		return nil, fmt.Errorf("decode geojson: %w", err)
	}
	if fc.Type != "FeatureCollection" {
		return nil, fmt.Errorf("geojson type %q, want FeatureCollection", fc.Type)
	}

	type candidate struct {
		region Region
		area   float64
	}
	byCode := map[string]*candidate{}
	for _, f := range fc.Features {
		code := strings.ToUpper(stringProperty(f.Properties, "ISO_A2_EH", "ISO_A2", "iso_a2"))
		if len(code) != 2 {
			continue
		}
		var polygons []Polygon
		switch f.Geometry.Type {
		case "Polygon":
			var p Polygon
			if err := json.Unmarshal(f.Geometry.Coordinates, &p); err != nil {
				return nil, fmt.Errorf("%s polygon: %w", code, err)
			}
			polygons = []Polygon{p}
		case "MultiPolygon":
			if err := json.Unmarshal(f.Geometry.Coordinates, &polygons); err != nil {
				return nil, fmt.Errorf("%s multipolygon: %w", code, err)
			}
		default:
			continue
		}

		area := 0.0
		for _, p := range polygons {
			if len(p) > 0 {
				area += math.Abs(ringArea(p[0]))
			}
		}
		label, ok := labelPoint(f.Properties)
		if !ok {
			label = centroid(polygons)
		}

		cur, seen := byCode[code]
		if !seen {
			byCode[code] = &candidate{
				region: Region{Code: code, Name: stringProperty(f.Properties, "NAME", "name", "ADMIN"), Label: label, Polygons: polygons},
				area:   area,
			}
			continue
		}
		cur.region.Polygons = append(cur.region.Polygons, polygons...)
		if area > cur.area {
			cur.area = area
			cur.region.Label = label
			cur.region.Name = stringProperty(f.Properties, "NAME", "name", "ADMIN")
		}
	}

	regions := make([]Region, 0, len(byCode))
	for _, c := range byCode {
		regions = append(regions, c.region)
	}
	return NewAtlas(regions), nil
}

func (a *Atlas) Simplify(tolerance float64, decimals int) *Atlas {
	scale := math.Pow(10, float64(decimals))
	round := func(v float64) float64 { return math.Round(v*scale) / scale }

	out := make([]Region, 0, len(a.regions))
	for _, region := range a.regions {
		simplified := Region{Code: region.Code, Name: region.Name, Label: Point{round(region.Label[0]), round(region.Label[1])}, Hub: region.Hub}
		largest, largestArea := Polygon(nil), -1.0
		for _, poly := range region.Polygons {
			if len(poly) > 0 {
				if area := math.Abs(ringArea(poly[0])); area > largestArea {
					largest, largestArea = poly, area
				}
			}
			var kept Polygon
			for i, ring := range poly {
				r := roundRing(douglasPeucker(ring, tolerance), round)
				if len(r) < 4 {
					if i == 0 {
						break
					}
					continue
				}
				kept = append(kept, r)
			}
			if len(kept) > 0 {
				simplified.Polygons = append(simplified.Polygons, kept)
			}
		}
		if len(simplified.Polygons) == 0 && largest != nil {
			simplified.Polygons = []Polygon{{roundRing(largest[0], round)}}
		}
		out = append(out, simplified)
	}
	return NewAtlas(out)
}

func roundRing(ring Ring, round func(float64) float64) Ring {
	out := make(Ring, 0, len(ring))
	for _, p := range ring {
		q := Point{round(p[0]), round(p[1])}
		if len(out) > 0 && out[len(out)-1] == q {
			continue
		}
		out = append(out, q)
	}
	return out
}

func douglasPeucker(ring Ring, tolerance float64) Ring {
	if len(ring) <= 4 {
		return slices.Clone(ring)
	}
	return thin(ring, tolerance, 0, len(ring)/2, len(ring)-1)
}

func thin(line []Point, tolerance float64, fixed ...int) []Point {
	if len(line) <= 2 || tolerance <= 0 {
		return slices.Clone(line)
	}
	keep := make([]bool, len(line))
	type span struct{ from, to int }
	var stack []span
	for i, at := range fixed {
		keep[at] = true
		if i > 0 {
			stack = append(stack, span{fixed[i-1], at})
		}
	}
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		far, farDist := -1, tolerance
		for i := s.from + 1; i < s.to; i++ {
			if d := segmentDistance(line[i], line[s.from], line[s.to]); d > farDist {
				far, farDist = i, d
			}
		}
		if far >= 0 {
			keep[far] = true
			stack = append(stack, span{s.from, far}, span{far, s.to})
		}
	}

	out := make([]Point, 0, len(line))
	for i, p := range line {
		if keep[i] {
			out = append(out, p)
		}
	}
	return out
}

func segmentDistance(p, a, b Point) float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	if dx == 0 && dy == 0 {
		return math.Hypot(p[0]-a[0], p[1]-a[1])
	}
	t := ((p[0]-a[0])*dx + (p[1]-a[1])*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(p[0]-(a[0]+t*dx), p[1]-(a[1]+t*dy))
}

func ringArea(ring Ring) float64 {
	area := 0.0
	for i := range ring {
		j := (i + 1) % len(ring)
		area += ring[i][0]*ring[j][1] - ring[j][0]*ring[i][1]
	}
	return area / 2
}

func centroid(polygons []Polygon) Point {
	var sx, sy float64
	n := 0
	for _, p := range polygons {
		if len(p) == 0 {
			continue
		}
		for _, pt := range p[0] {
			sx += pt[0]
			sy += pt[1]
			n++
		}
	}
	if n == 0 {
		return Point{}
	}
	return Point{sx / float64(n), sy / float64(n)}
}

func labelPoint(props map[string]any) (Point, bool) {
	x, okX := props["LABEL_X"].(float64)
	y, okY := props["LABEL_Y"].(float64)
	return Point{x, y}, okX && okY
}

func stringProperty(props map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := props[k].(string); ok && s != "" && s != "-99" {
			return s
		}
	}
	return ""
}
