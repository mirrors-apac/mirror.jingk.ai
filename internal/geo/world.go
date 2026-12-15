package geo

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

const (
	equalEarthA1 = 1.340264
	equalEarthA2 = -0.081106
	equalEarthA3 = 0.000893
	equalEarthA4 = 0.003796
	maxX         = 2.7064
	maxY         = 1.3173
)

var equalEarthM = math.Sqrt(3) / 2

type Country struct {
	Code string
	Name string
	Path string
}

type World struct {
	countries []Country
	width     float64
	height    float64
}

type featureCollection struct {
	Type     string `json:"type"`
	Features []struct {
		Properties map[string]any `json:"properties"`
		Geometry   struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func Load(r io.Reader, width float64) (*World, error) {
	var fc featureCollection
	if err := json.NewDecoder(r).Decode(&fc); err != nil {
		return nil, fmt.Errorf("decode geojson: %w", err)
	}
	if fc.Type != "FeatureCollection" {
		return nil, fmt.Errorf("geojson type %q, want FeatureCollection", fc.Type)
	}

	p := newProjection(width)
	w := &World{width: p.width, height: p.height}
	for _, f := range fc.Features {
		code := countryCode(f.Properties)
		if code == "" {
			continue
		}
		var polygons [][][][2]float64
		switch f.Geometry.Type {
		case "Polygon":
			var poly [][][2]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &poly); err != nil {
				return nil, fmt.Errorf("%s polygon: %w", code, err)
			}
			polygons = [][][][2]float64{poly}
		case "MultiPolygon":
			if err := json.Unmarshal(f.Geometry.Coordinates, &polygons); err != nil {
				return nil, fmt.Errorf("%s multipolygon: %w", code, err)
			}
		default:
			continue
		}
		path := p.path(polygons)
		if path == "" {
			continue
		}
		w.countries = append(w.countries, Country{Code: code, Name: stringProperty(f.Properties, "NAME", "name", "ADMIN"), Path: path})
	}
	return w, nil
}

func (w *World) Countries() []Country {
	return w.countries
}

func (w *World) Width() float64 {
	return w.width
}

func (w *World) Height() float64 {
	return w.height
}

func countryCode(props map[string]any) string {
	code := strings.ToUpper(stringProperty(props, "ISO_A2_EH", "ISO_A2", "iso_a2"))
	if len(code) != 2 {
		return ""
	}
	return code
}

func stringProperty(props map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := props[k].(string); ok && s != "" && s != "-99" {
			return s
		}
	}
	return ""
}

type projection struct {
	scale  float64
	width  float64
	height float64
}

func newProjection(width float64) projection {
	scale := width / (2 * maxX)
	return projection{scale: scale, width: width, height: math.Round(2 * maxY * scale)}
}

func (p projection) point(lon, lat float64) (float64, float64) {
	lambda := lon * math.Pi / 180
	phi := lat * math.Pi / 180
	theta := math.Asin(equalEarthM * math.Sin(phi))
	t2 := theta * theta
	t6 := t2 * t2 * t2
	x := lambda * math.Cos(theta) / (equalEarthM * (equalEarthA1 + 3*equalEarthA2*t2 + t6*(7*equalEarthA3+9*equalEarthA4*t2)))
	y := theta * (equalEarthA1 + equalEarthA2*t2 + t6*(equalEarthA3+equalEarthA4*t2))
	return p.width/2 + x*p.scale, p.height/2 - y*p.scale
}

func (p projection) path(polygons [][][][2]float64) string {
	var b strings.Builder
	for _, poly := range polygons {
		for _, ring := range poly {
			var last string
			points := 0
			start := b.Len()
			for _, c := range ring {
				x, y := p.point(c[0], c[1])
				pt := strconv.FormatFloat(x, 'f', 1, 64) + "," + strconv.FormatFloat(y, 'f', 1, 64)
				if pt == last {
					continue
				}
				if points == 0 {
					b.WriteString("M")
				} else {
					b.WriteString("L")
				}
				b.WriteString(pt)
				last = pt
				points++
			}
			if points < 3 {
				truncated := b.String()[:start]
				b.Reset()
				b.WriteString(truncated)
				continue
			}
			b.WriteString("Z")
		}
	}
	return b.String()
}
