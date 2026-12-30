package geo

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
)

const cityScale = 1e4

type City struct {
	West   float64 `json:"west"`
	South  float64 `json:"south"`
	Scale  float64 `json:"scale"`
	Major  [][]int `json:"major"`
	Main   [][]int `json:"main"`
	Minor  [][]int `json:"minor"`
	Local  [][]int `json:"local"`
	Coast  [][]int `json:"coast"`
	margin float64
}

func NewCity(west, south, tolerance float64) *City {
	return &City{West: west, South: south, Scale: cityScale, margin: tolerance}
}

type overpass struct {
	Elements []struct {
		Tags     map[string]string `json:"tags"`
		Geometry []struct {
			Lat float64 `json:"lat"`
			Lon float64 `json:"lon"`
		} `json:"geometry"`
	} `json:"elements"`
}

func (c *City) ReadOverpass(r io.Reader) error {
	var in overpass
	if err := json.NewDecoder(r).Decode(&in); err != nil {
		return fmt.Errorf("decode overpass: %w", err)
	}
	for _, e := range in.Elements {
		layer := c.layer(e.Tags)
		if layer == nil || len(e.Geometry) < 2 {
			continue
		}
		way := make([]Point, 0, len(e.Geometry))
		for _, g := range e.Geometry {
			way = append(way, Point{g.Lon, g.Lat})
		}
		if steps := c.steps(thin(way, c.margin, 0, len(way)-1)); len(steps) >= 4 {
			*layer = append(*layer, steps)
		}
	}
	return nil
}

func (c *City) Write(w io.Writer) error {
	return json.NewEncoder(w).Encode(c)
}

func (c *City) layer(tags map[string]string) *[][]int {
	if tags["natural"] == "coastline" {
		return &c.Coast
	}
	switch tags["highway"] {
	case "motorway", "trunk":
		return &c.Major
	case "primary":
		return &c.Main
	case "secondary":
		return &c.Minor
	case "tertiary":
		return &c.Local
	}
	return nil
}

func (c *City) steps(way []Point) []int {
	var out []int
	var x, y int
	for _, p := range way {
		nx, ny := int(math.Round((p[0]-c.West)*c.Scale)), int(math.Round((p[1]-c.South)*c.Scale))
		if len(out) > 0 && nx == x && ny == y {
			continue
		}
		out = append(out, nx-x, ny-y)
		x, y = nx, ny
	}
	return out
}
