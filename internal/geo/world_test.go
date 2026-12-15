package geo

import (
	"math"
	"strings"
	"testing"
)

const fixture = `{"type":"FeatureCollection","features":[
{"type":"Feature","properties":{"ISO_A2":"-99","ISO_A2_EH":"FR","NAME":"France"},
 "geometry":{"type":"MultiPolygon","coordinates":[[[[2,46],[8,46],[8,50],[2,50],[2,46]]],[[[-53,4],[-51,4],[-51,5],[-53,4]]]]}},
{"type":"Feature","properties":{"ISO_A2":"SG","NAME":"Singapore"},
 "geometry":{"type":"Polygon","coordinates":[[[103.6,1.2],[104.0,1.2],[104.0,1.45],[103.6,1.2]]]}},
{"type":"Feature","properties":{"ISO_A2":"-99","NAME":"Nowhere"},
 "geometry":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}},
{"type":"Feature","properties":{"ISO_A2":"XX","NAME":"Dot"},
 "geometry":{"type":"Polygon","coordinates":[[[10,10],[10.00001,10],[10,10.00001],[10,10]]]}},
{"type":"Feature","properties":{"ISO_A2":"PT","NAME":"Point"},
 "geometry":{"type":"Point","coordinates":[0,0]}}
]}`

func TestLoad(t *testing.T) {
	w, err := Load(strings.NewReader(fixture), 960)
	if err != nil {
		t.Fatal(err)
	}
	got := w.Countries()
	if len(got) != 2 {
		t.Fatalf("countries = %+v, want France and Singapore only", got)
	}
	if got[0].Code != "FR" || got[0].Name != "France" {
		t.Errorf("first = %+v, want the ISO_A2_EH fallback", got[0])
	}
	if n := strings.Count(got[0].Path, "M"); n != 2 {
		t.Errorf("France has %d rings, want 2", n)
	}
	if !strings.HasSuffix(got[1].Path, "Z") || !strings.HasPrefix(got[1].Path, "M") {
		t.Errorf("path = %q", got[1].Path)
	}
	if w.Width() != 960 || w.Height() != 467 {
		t.Errorf("size = %vx%v", w.Width(), w.Height())
	}
}

func TestLoadRejectsBadInput(t *testing.T) {
	for _, in := range []string{`nope`, `{"type":"Feature"}`, `{"type":"FeatureCollection","features":[{"properties":{"ISO_A2":"SG"},"geometry":{"type":"Polygon","coordinates":"x"}}]}`} {
		if _, err := Load(strings.NewReader(in), 960); err == nil {
			t.Errorf("Load(%s) succeeded", in)
		}
	}
}

func TestProjectionLandmarks(t *testing.T) {
	p := newProjection(960)
	cases := []struct {
		lon, lat float64
		x, y     float64
	}{
		{0, 0, 480, 233.5},
		{180, 0, 960, 233.5},
		{-180, 0, 0, 233.5},
		{0, 90, 480, 0},
		{0, -90, 480, 467},
	}
	for _, c := range cases {
		x, y := p.point(c.lon, c.lat)
		if math.Abs(x-c.x) > 0.5 || math.Abs(y-c.y) > 0.5 {
			t.Errorf("(%v,%v) -> (%.2f,%.2f), want (%v,%v)", c.lon, c.lat, x, y, c.x, c.y)
		}
	}
}

func TestProjectionIsEqualAreaShaped(t *testing.T) {
	p := newProjection(960)
	x0, _ := p.point(10, 0)
	x60, _ := p.point(10, 60)
	if !(x60-480 < x0-480) {
		t.Error("meridians must converge towards the poles")
	}
}
