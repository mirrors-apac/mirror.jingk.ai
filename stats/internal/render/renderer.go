package render

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io"
	"io/fs"
	"math"
	"path"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

//go:embed templates/page.html
var templates embed.FS

//go:embed assets
var assets embed.FS

type Options struct {
	Title    string
	World    *geo.World
	Location *time.Location
	Origin   geo.Point
}

type Renderer struct {
	page   *template.Template
	opts   Options
	assets map[string][]byte
}

func New(opts Options) (*Renderer, error) {
	page, err := template.ParseFS(templates, "templates/page.html")
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	err = fs.WalkDir(assets, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := assets.ReadFile(p)
		if err != nil {
			return err
		}
		files[path.Base(p)] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	if opts.World != nil {
		borders, err := bordersJSON(opts.World)
		if err != nil {
			return nil, err
		}
		files["borders.json"] = borders
	}
	return &Renderer{page: page, opts: opts, assets: files}, nil
}

func bordersJSON(world *geo.World) ([]byte, error) {
	round := func(v float64) float64 { return math.Round(v*10) / 10 }
	out := map[string][][]float64{}
	for _, c := range world.Countries() {
		for _, ring := range c.Rings {
			flat := make([]float64, 0, len(ring)*2)
			for _, p := range ring {
				lon, lat := round(p[0]), round(p[1])
				if n := len(flat); n >= 2 && flat[n-2] == lon && flat[n-1] == lat {
					continue
				}
				flat = append(flat, lon, lat)
			}
			if len(flat) >= 6 {
				out[c.Code] = append(out[c.Code], flat)
			}
		}
	}
	return json.Marshal(out)
}

func (r *Renderer) Render(w io.Writer, s stats.Snapshot) error {
	return r.page.Execute(w, newView(r.opts, s))
}

func (r *Renderer) Assets() map[string][]byte {
	out := make(map[string][]byte, len(r.assets))
	for name, data := range r.assets {
		out[name] = bytes.Clone(data)
	}
	return out
}
