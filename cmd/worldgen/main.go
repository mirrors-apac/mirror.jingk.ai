package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"

	"github.com/mirrors-apac/mirror-stats/internal/geo"
)

func main() {
	in := flag.String("in", "", "Natural Earth admin-0 countries GeoJSON")
	out := flag.String("out", "internal/geo/world.json", "compact atlas to write")
	tolerance := flag.Float64("tolerance", 0.05, "simplification tolerance in degrees")
	decimals := flag.Int("decimals", 2, "coordinate decimals kept")
	flag.Parse()

	if err := generate(*in, *out, *tolerance, *decimals); err != nil {
		fmt.Fprintln(os.Stderr, "worldgen:", err)
		os.Exit(1)
	}
}

func generate(in, out string, tolerance float64, decimals int) error {
	if in == "" {
		return fmt.Errorf("-in is required")
	}
	src, err := os.Open(in)
	if err != nil {
		return err
	}
	defer src.Close()

	atlas, err := geo.ReadNaturalEarth(bufio.NewReader(src))
	if err != nil {
		return err
	}

	dst, err := os.Create(out)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(dst)
	if err := atlas.Simplify(tolerance, decimals).Write(w); err != nil {
		dst.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}
