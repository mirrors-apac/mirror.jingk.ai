package main

import (
	"bufio"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
)

func main() {
	in := flag.String("in", "", "Natural Earth admin-0 countries GeoJSON")
	lights := flag.String("lights", "internal/render/assets/earth-night.jpg", "night lights image used to place each country's hub")
	out := flag.String("out", "internal/geo/world.json", "compact atlas to write")
	tolerance := flag.Float64("tolerance", 0.05, "simplification tolerance in degrees")
	decimals := flag.Int("decimals", 2, "coordinate decimals kept")
	flag.Parse()

	if err := generate(*in, *lights, *out, *tolerance, *decimals); err != nil {
		fmt.Fprintln(os.Stderr, "worldgen:", err)
		os.Exit(1)
	}
}

func generate(in, lights, out string, tolerance float64, decimals int) error {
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

	simplified := atlas.Simplify(tolerance, decimals)
	if lights != "" {
		img, err := decodeImage(lights)
		if err != nil {
			return err
		}
		simplified = simplified.WithHubs(img)
	}

	dst, err := os.Create(out)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(dst)
	if err := simplified.Write(w); err != nil {
		dst.Close()
		return err
	}
	if err := w.Flush(); err != nil {
		dst.Close()
		return err
	}
	return dst.Close()
}

func decodeImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(bufio.NewReader(f))
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}
