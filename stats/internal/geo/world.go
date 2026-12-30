package geo

import (
	"bytes"
	_ "embed"
)

//go:embed world.json
var embeddedAtlas []byte

type Country struct {
	Code     string
	Name     string
	Lon, Lat float64
	Rings    []Ring
}

type World struct {
	countries []Country
}

func Default() (*World, error) {
	a, err := ReadAtlas(bytes.NewReader(embeddedAtlas))
	if err != nil {
		return nil, err
	}
	return NewWorld(a), nil
}

func NewWorld(a *Atlas) *World {
	w := &World{}
	for _, r := range a.Regions() {
		var rings []Ring
		for _, poly := range r.Polygons {
			rings = append(rings, poly...)
		}
		if len(rings) == 0 {
			continue
		}
		anchor := r.Anchor()
		w.countries = append(w.countries, Country{Code: r.Code, Name: r.Name, Lon: anchor[0], Lat: anchor[1], Rings: rings})
	}
	return w
}

func (w *World) Countries() []Country {
	return w.countries
}
