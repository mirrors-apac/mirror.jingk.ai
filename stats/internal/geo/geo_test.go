package geo

import (
	"bytes"
	"math"
	"strings"
	"testing"
)

const naturalEarthFixture = `{"type":"FeatureCollection","features":[
{"properties":{"ISO_A2":"-99","ISO_A2_EH":"FR","NAME":"France","LABEL_X":2.5,"LABEL_Y":46.7},
 "geometry":{"type":"MultiPolygon","coordinates":[[[[2,46],[8,46],[8,50],[2,50],[2,46]]],[[[-53,4],[-51,4],[-51,5],[-53,4]]]]}},
{"properties":{"ISO_A2":"AU","NAME":"Ashmore Is.","LABEL_X":123.5,"LABEL_Y":-12.4},
 "geometry":{"type":"Polygon","coordinates":[[[123,-12],[123.2,-12],[123.2,-12.2],[123,-12]]]}},
{"properties":{"ISO_A2":"AU","NAME":"Australia","LABEL_X":134.0,"LABEL_Y":-24.1},
 "geometry":{"type":"Polygon","coordinates":[[[114,-35],[153,-35],[153,-11],[114,-11],[114,-35]]]}},
{"properties":{"ISO_A2":"SG","NAME":"Singapore"},
 "geometry":{"type":"Polygon","coordinates":[[[103.6,1.2],[104.0,1.2],[104.0,1.45],[103.6,1.2]]]}},
{"properties":{"ISO_A2":"-99","NAME":"Somaliland"},
 "geometry":{"type":"Polygon","coordinates":[[[0,0],[1,0],[1,1],[0,0]]]}},
{"properties":{"ISO_A2":"PT","NAME":"Point"},
 "geometry":{"type":"Point","coordinates":[0,0]}}
]}`

func readFixture(t *testing.T) *Atlas {
	t.Helper()
	a, err := ReadNaturalEarth(strings.NewReader(naturalEarthFixture))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func region(t *testing.T, a *Atlas, code string) Region {
	t.Helper()
	for _, r := range a.Regions() {
		if r.Code == code {
			return r
		}
	}
	t.Fatalf("no region %s", code)
	return Region{}
}

func TestReadNaturalEarth(t *testing.T) {
	a := readFixture(t)
	if n := len(a.Regions()); n != 3 {
		t.Fatalf("regions = %d, want AU, FR and SG", n)
	}
	if a.Regions()[0].Code != "AU" || a.Regions()[2].Code != "SG" {
		t.Errorf("regions are not sorted by code")
	}

	au := region(t, a, "AU")
	if len(au.Polygons) != 2 {
		t.Errorf("AU polygons = %d, want territories merged in", len(au.Polygons))
	}
	if au.Name != "Australia" || au.Label != (Point{134, -24.1}) {
		t.Errorf("AU = %q %v, want the mainland's name and label", au.Name, au.Label)
	}

	if fr := region(t, a, "FR"); fr.Name != "France" {
		t.Errorf("FR name = %q, want the ISO_A2_EH fallback to work", fr.Name)
	}
	if sg := region(t, a, "SG"); math.Abs(sg.Label[0]-103.8) > 0.01 || math.Abs(sg.Label[1]-1.2625) > 0.01 {
		t.Errorf("SG label = %v, want the centroid when LABEL_X is missing", sg.Label)
	}
}

func TestReadNaturalEarthRejectsBadInput(t *testing.T) {
	for _, in := range []string{
		`nope`,
		`{"type":"Feature"}`,
		`{"type":"FeatureCollection","features":[{"properties":{"ISO_A2":"SG"},"geometry":{"type":"Polygon","coordinates":"x"}}]}`,
	} {
		if _, err := ReadNaturalEarth(strings.NewReader(in)); err == nil {
			t.Errorf("ReadNaturalEarth(%s) succeeded", in)
		}
	}
}

func TestAtlasRoundTrip(t *testing.T) {
	a := readFixture(t)
	var buf bytes.Buffer
	if err := a.Write(&buf); err != nil {
		t.Fatal(err)
	}
	b, err := ReadAtlas(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Regions()) != len(a.Regions()) || region(t, b, "AU").Label != region(t, a, "AU").Label {
		t.Errorf("round trip changed the atlas")
	}
}

func TestReadAtlasNeedsCodes(t *testing.T) {
	if _, err := ReadAtlas(strings.NewReader(`{"regions":[{"code":"","name":"x"}]}`)); err == nil {
		t.Error("region without a code accepted")
	}
}

func TestSimplifyKeepsShapeAndTinyCountries(t *testing.T) {
	var ring Ring
	for i := 0; i <= 360; i++ {
		a := float64(i) * math.Pi / 180
		ring = append(ring, Point{10 * math.Cos(a), 10*math.Sin(a) + 0.001*float64(i%2)})
	}
	big := Region{Code: "BG", Polygons: []Polygon{{ring}}}
	tiny := Region{Code: "SG", Polygons: []Polygon{{{{103.80, 1.30}, {103.81, 1.30}, {103.81, 1.31}, {103.80, 1.30}}}}}

	s := NewAtlas([]Region{big, tiny}).Simplify(0.05, 2)

	simplified := region(t, s, "BG").Polygons[0][0]
	if len(simplified) >= len(ring)/2 || len(simplified) < 16 {
		t.Errorf("circle went from %d to %d points", len(ring), len(simplified))
	}
	for _, p := range simplified {
		if p[0] != math.Round(p[0]*100)/100 {
			t.Fatalf("point %v not rounded", p)
		}
	}
	if sg := region(t, s, "SG"); len(sg.Polygons) == 0 {
		t.Error("a tiny country must survive simplification")
	}
}

func TestDouglasPeuckerDropsCollinearPoints(t *testing.T) {
	line := Ring{{0, 0}, {1, 0}, {2, 0}, {3, 0}, {4, 0}, {4, 4}, {0, 4}, {0, 0}}
	got := douglasPeucker(line, 0.01)
	for _, p := range got {
		if p == (Point{1, 0}) || p == (Point{3, 0}) {
			t.Errorf("collinear point %v kept: %v", p, got)
		}
	}
	if got[0] != line[0] || got[len(got)-1] != line[len(line)-1] {
		t.Error("endpoints must survive")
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
	x0, _ := p.point(10, 0)
	x60, _ := p.point(10, 60)
	if !(x60 < x0) {
		t.Error("meridians must converge towards the poles")
	}
}

func TestNewWorld(t *testing.T) {
	w := NewWorld(readFixture(t), 960)
	if w.Width() != 960 || w.Height() != 467 {
		t.Errorf("size = %vx%v", w.Width(), w.Height())
	}
	if len(w.Countries()) != 3 {
		t.Fatalf("countries = %d", len(w.Countries()))
	}
	fr := w.Countries()[1]
	if strings.Count(fr.Path, "M") != 2 || !strings.HasSuffix(fr.Path, "Z") {
		t.Errorf("France path = %q", fr.Path)
	}
	if fr.X < 480 || fr.Y > 233.5 {
		t.Errorf("France label at %.1f,%.1f should be north-east of the centre", fr.X, fr.Y)
	}
	if !strings.HasPrefix(w.Sphere(), "M") || !strings.HasSuffix(w.Sphere(), "Z") {
		t.Error("sphere outline missing")
	}
}

func TestEmbeddedWorld(t *testing.T) {
	w, err := Default(960)
	if err != nil {
		t.Fatal(err)
	}
	if len(w.Countries()) < 200 {
		t.Errorf("only %d countries embedded", len(w.Countries()))
	}
	want := map[string]bool{"SG": false, "HK": false, "MO": false, "AU": false, "JP": false, "NZ": false}
	for _, c := range w.Countries() {
		if _, ok := want[c.Code]; ok {
			want[c.Code] = c.Path != ""
		}
	}
	for code, ok := range want {
		if !ok {
			t.Errorf("%s missing from the embedded atlas", code)
		}
	}
}
