package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
)

func main() {
	out := flag.String("out", "internal/render/assets/singapore.json", "compact street map to write")
	west := flag.Float64("west", 103, "longitude positions are counted from")
	south := flag.Float64("south", 1, "latitude positions are counted from")
	tolerance := flag.Float64("tolerance", 0.00012, "simplification tolerance in degrees")
	flag.Parse()

	if err := generate(geo.NewCity(*west, *south, *tolerance), flag.Args(), *out); err != nil {
		fmt.Fprintln(os.Stderr, "citygen:", err)
		os.Exit(1)
	}
}

func generate(city *geo.City, sources []string, out string) error {
	if len(sources) == 0 {
		return fmt.Errorf("name at least one Overpass JSON file")
	}
	for _, name := range sources {
		if err := read(city, name); err != nil {
			return err
		}
	}
	dst, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := city.Write(dst); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

func read(city *geo.City, name string) error {
	src, err := os.Open(name)
	if err != nil {
		return err
	}
	defer src.Close()
	return city.ReadOverpass(bufio.NewReader(src))
}
