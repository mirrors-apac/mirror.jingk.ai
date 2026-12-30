# Statistics page

Builds the page at `/stats/` from VictoriaMetrics and a Postgres ledger. To try it with made-up numbers:

```
go run ./cmd/mirror-stats mockup -out out/stats -title mirror.example.org -serving-since 2021-08
python3 -m http.server -d out
```

Then open `http://localhost:8000/stats/`.

## Maps

`internal/geo/world.json` holds the country borders, from Natural Earth. `cmd/worldgen` makes it.

`internal/render/assets/singapore.json` holds Singapore's roads and coastline, from [OpenStreetMap](https://www.openstreetmap.org/copyright), under the Open Database License. The page must keep its credit. To update it, save these two [Overpass](https://overpass-api.de/) queries as JSON and pass both files to `cmd/citygen`:

```
[out:json][timeout:90];(way["highway"~"^(motorway|trunk|primary|secondary)$"](1.14,103.55,1.56,104.12);way["natural"="coastline"](1.05,103.45,1.62,104.25););out geom;
[out:json][timeout:90];way["highway"="tertiary"](1.20,103.60,1.48,104.05);out geom;
```

```
go run ./cmd/citygen roads.json streets.json
```

## Logos

`internal/render/assets/logos.json` holds the project logos, from [Simple Icons](https://simpleicons.org). They remain their projects' trademarks and are only used to name what is mirrored. A mirror without one gets its first letter.
