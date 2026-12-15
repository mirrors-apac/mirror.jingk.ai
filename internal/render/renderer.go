package render

import (
	"embed"
	"html/template"
	"io"
	"time"

	"github.com/mirrors-apac/mirror-stats/internal/geo"
	"github.com/mirrors-apac/mirror-stats/internal/stats"
)

//go:embed templates/page.html
var templates embed.FS

type Renderer struct {
	page  *template.Template
	title string
	world *geo.World
	loc   *time.Location
}

func New(title string, world *geo.World, loc *time.Location) (*Renderer, error) {
	page, err := template.ParseFS(templates, "templates/page.html")
	if err != nil {
		return nil, err
	}
	return &Renderer{page: page, title: title, world: world, loc: loc}, nil
}

func (r *Renderer) Render(w io.Writer, s stats.Snapshot) error {
	return r.page.Execute(w, newView(r.title, s, r.world, r.loc))
}
