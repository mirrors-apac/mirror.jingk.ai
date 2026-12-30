package render

import (
	"bytes"
	"embed"
	"encoding/json"
	"html/template"
	"io/fs"
	"math"
	"path"
	"time"

	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/geo"
	"github.com/mirrors-apac/mirror.jingk.ai/stats/internal/stats"
)

//go:embed templates/index.html
var templates embed.FS

//go:embed assets
var assets embed.FS

type Options struct {
	Title    string
	World    *geo.World
	Location *time.Location
	Origin   geo.Point
	Since    *time.Time
}

type Renderer struct {
	page   *template.Template
	opts   Options
	assets map[string][]byte
}

func New(opts Options) (*Renderer, error) {
	page, err := template.ParseFS(templates, "templates/index.html")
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

type page struct {
	Title  string
	Since  *time.Time
	Range  string
	Ranges []string
}

func PageName(r stats.Range) string {
	return r.Slug() + ".html"
}

func (r *Renderer) Files(snapshots []stats.Snapshot) (map[string][]byte, error) {
	files := make(map[string][]byte, len(r.assets)+len(snapshots)+2)
	for name, data := range r.assets {
		files[name] = bytes.Clone(data)
	}
	views := map[string]view{}
	var slugs []string
	for _, s := range snapshots {
		slugs = append(slugs, s.Range.Slug())
		views[s.Range.Slug()] = newView(r.opts, s)
	}
	data, err := json.Marshal(views)
	if err != nil {
		return nil, err
	}
	files["data.json"] = data
	for _, s := range snapshots {
		var buf bytes.Buffer
		if err := r.page.Execute(&buf, page{Title: r.opts.Title, Since: r.opts.Since, Range: s.Range.Slug(), Ranges: slugs}); err != nil {
			return nil, err
		}
		files[PageName(s.Range)] = buf.Bytes()
		if s.Range == stats.DefaultRange() {
			files["index.html"] = buf.Bytes()
		}
	}
	return files, nil
}
