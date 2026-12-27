package geo

import (
	"image"
	"image/color"
	"testing"
)

func square(code string, lon0, lat0, lon1, lat1 float64) Region {
	return Region{Code: code, Label: Point{(lon0 + lon1) / 2, (lat0 + lat1) / 2}, Polygons: []Polygon{{{
		{lon0, lat0}, {lon1, lat0}, {lon1, lat1}, {lon0, lat1}, {lon0, lat0},
	}}}}
}

func lights(spots ...[3]float64) image.Image {
	img := image.NewGray(image.Rect(0, 0, 3600, 1800))
	for _, s := range spots {
		cx := int((s[0] + 180) / 360 * 3600)
		cy := int((90 - s[1]) / 180 * 1800)
		for y := cy - 3; y <= cy+3; y++ {
			for x := cx - 3; x <= cx+3; x++ {
				img.SetGray(x, y, color.Gray{Y: uint8(s[2])})
			}
		}
	}
	return img
}

func TestHubFollowsBrightestCityInsideTheCountry(t *testing.T) {
	big := square("BG", 100, 0, 120, 10)
	small := square("SM", 121, 0, 123, 2)
	img := lights(
		[3]float64{102, 3, 255},
		[3]float64{115, 8, 120},
		[3]float64{122, 1, 255},
	)
	a := NewAtlas([]Region{big, small}).WithHubs(img)

	hub := region(t, a, "BG").Hub
	if hub == nil || hub[0] < 101.5 || hub[0] > 102.5 || hub[1] < 2.5 || hub[1] > 3.5 {
		t.Errorf("BG hub = %v, want near the bright city at 102,3", hub)
	}
	if got := region(t, a, "BG").Anchor(); got != *hub {
		t.Errorf("anchor = %v, want the hub", got)
	}
	smallHub := region(t, a, "SM").Hub
	if smallHub == nil || smallHub[0] < 121.5 {
		t.Errorf("SM hub = %v, must not borrow its neighbour's lights", smallHub)
	}
}

func TestHubIgnoresLightsAcrossTheBorder(t *testing.T) {
	quiet := square("QT", 100, 0, 104, 4)
	img := lights([3]float64{104.4, 2, 255})
	a := NewAtlas([]Region{quiet}).WithHubs(img)
	if hub := region(t, a, "QT").Hub; hub != nil {
		t.Errorf("hub = %v, want none from a neighbour's glow", hub)
	}
	if region(t, a, "QT").Anchor() != (Point{102, 2}) {
		t.Error("without lights the anchor falls back to the label")
	}
}

func TestRegionContains(t *testing.T) {
	r := Region{Polygons: []Polygon{{
		{{0, 0}, {10, 0}, {10, 10}, {0, 10}, {0, 0}},
		{{4, 4}, {6, 4}, {6, 6}, {4, 6}, {4, 4}},
	}, {
		{{20, 20}, {22, 20}, {22, 22}, {20, 22}, {20, 20}},
	}}}
	cases := map[Point]bool{
		{1, 1}:   true,
		{5, 5}:   false,
		{21, 21}: true,
		{15, 15}: false,
		{-1, 5}:  false,
	}
	for p, want := range cases {
		if got := r.Contains(p); got != want {
			t.Errorf("Contains(%v) = %v, want %v", p, got, want)
		}
	}
}

func TestEmbeddedHubsLandOnMajorCities(t *testing.T) {
	w, err := Default(960)
	if err != nil {
		t.Fatal(err)
	}
	near := map[string]Point{
		"MY": {101.69, 3.14},
		"ID": {106.85, -6.2},
		"AU": {151.2, -33.87},
		"JP": {139.69, 35.69},
		"SG": {103.82, 1.35},
	}
	for _, c := range w.Countries() {
		want, ok := near[c.Code]
		if !ok {
			continue
		}
		if dLon, dLat := c.Lon-want[0], c.Lat-want[1]; dLon*dLon+dLat*dLat > 1 {
			t.Errorf("%s anchor at %.2f,%.2f, want within 1° of %v", c.Code, c.Lon, c.Lat, want)
		}
	}
}
