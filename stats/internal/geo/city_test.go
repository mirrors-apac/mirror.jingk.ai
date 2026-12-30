package geo

import (
	"bytes"
	"strings"
	"testing"
)

func TestCityKeepsRoadsAndCoastAsSteps(t *testing.T) {
	c := NewCity(103, 1, 0.0001)
	err := c.ReadOverpass(strings.NewReader(`{"elements":[
		{"tags":{"highway":"motorway"},"geometry":[{"lon":103.8,"lat":1.3},{"lon":103.81,"lat":1.3},{"lon":103.82,"lat":1.3}]},
		{"tags":{"natural":"coastline"},"geometry":[{"lon":103.6,"lat":1.2},{"lon":103.7,"lat":1.25}]},
		{"tags":{"highway":"footway"},"geometry":[{"lon":103.6,"lat":1.2},{"lon":103.7,"lat":1.25}]},
		{"tags":{"highway":"primary"},"geometry":[{"lon":103.8,"lat":1.3},{"lon":103.80001,"lat":1.3}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := c.Write(&out); err != nil {
		t.Fatal(err)
	}
	want := `{"west":103,"south":1,"scale":10000,"major":[[8000,3000,200,0]],"main":null,"minor":null,"local":null,"coast":[[6000,2000,1000,500]]}`
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("city = %s\nwant   %s", got, want)
	}
}

func TestCityRejectsBadInput(t *testing.T) {
	if err := NewCity(103, 1, 0).ReadOverpass(strings.NewReader("nope")); err == nil {
		t.Error("bad overpass data accepted")
	}
}
