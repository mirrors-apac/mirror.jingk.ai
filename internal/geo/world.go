package geo

import (
	"bytes"
	_ "embed"
	"math"
	"strconv"
	"strings"
)

//go:embed world.json
var embeddedAtlas []byte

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
	Code     string
	Name     string
	Path     string
	X, Y     float64
	Lon, Lat float64
	Rings    []Ring
}

type World struct {
	countries []Country
	sphere    string
	width     float64
	height    float64
}

func Default(width float64) (*World, error) {
	a, err := ReadAtlas(bytes.NewReader(embeddedAtlas))
	if err != nil {
		return nil, err
	}
	return NewWorld(a, width), nil
}

func NewWorld(a *Atlas, width float64) *World {
	p := newProjection(width)
	w := &World{width: p.width, height: p.height, sphere: p.sphere()}
	for _, r := range a.Regions() {
		path := p.path(r.Polygons)
		if path == "" {
			continue
		}
		anchor := r.Anchor()
		x, y := p.point(anchor[0], anchor[1])
		var rings []Ring
		for _, poly := range r.Polygons {
			rings = append(rings, poly...)
		}
		w.countries = append(w.countries, Country{Code: r.Code, Name: r.Name, Path: path, X: x, Y: y, Lon: anchor[0], Lat: anchor[1], Rings: rings})
	}
	return w
}

func (w *World) Countries() []Country {
	return w.countries
}

func (w *World) Sphere() string {
	return w.sphere
}

func (w *World) Width() float64 {
	return w.width
}

func (w *World) Height() float64 {
	return w.height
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

func (p projection) sphere() string {
	var ring Ring
	for lat := -90.0; lat <= 90; lat += 5 {
		ring = append(ring, Point{-180, lat})
	}
	for lat := 90.0; lat >= -90; lat -= 5 {
		ring = append(ring, Point{180, lat})
	}
	return p.path([]Polygon{{ring}})
}

func (p projection) path(polygons []Polygon) string {
	var b strings.Builder
	for _, poly := range polygons {
		for _, ring := range poly {
			var ringPath strings.Builder
			var last string
			points := 0
			for _, c := range ring {
				x, y := p.point(c[0], c[1])
				pt := strconv.FormatFloat(x, 'f', 1, 64) + "," + strconv.FormatFloat(y, 'f', 1, 64)
				if pt == last {
					continue
				}
				if points == 0 {
					ringPath.WriteString("M")
				} else {
					ringPath.WriteString("L")
				}
				ringPath.WriteString(pt)
				last = pt
				points++
			}
			if points >= 3 {
				b.WriteString(ringPath.String())
				b.WriteString("Z")
			}
		}
	}
	return b.String()
}
