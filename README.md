# mirror.jingk.ai

A Linux mirror in the Singapore region. Serving APAC users.

If you would like your distribution to be mirrored, please open an issue with an rsync upstream.

Inspired by my friends running mirrors:
- [Andrew](https://mirror.0x.sg) 
- [Kenny](https://mirror.aktkn.sg) 
- [Likang](https://mirror.kst.asia/)

### Why run a mirror?

Too many of the smaller distributions that I utilise have only one mirror in the region. 

As several of my colleagues use Arch and alpine quite frequently, I decided it was probably simpler to set up my own mirror to resolve any synchronisation issues.

You can check my mirror status from [Archlinux](https://archlinux.org/mirrors/jingk.ai/) here.

| [Http](http://mirror.jingk.ai)  | [Https](https://mirror.jingk.ai) | [Rsync](rsync://mirror.jingk.ai) |
| ------------- | ------------- | ------------- | 
| :white_check_mark:	 | :white_check_mark:	 | :white_check_mark: |

## What is in this repository

The images that sync the mirror and the chart that serves it on Kubernetes.

| Folder | What it holds |
|---|---|
| `images/` | the container images that sync the mirrors and serve them over rsync |
| `chart/` | the Helm chart that serves them: Caddy for HTTP, rsyncd, their gateway routes and the statistics page |
| `stats/` | the job that builds the statistics page from VictoriaMetrics and a Postgres ledger |

On our cluster, a mirror operator runs `mirror-sync` on a schedule for each mirror and creates the volumes the chart reads.

## Chart

```
helm install mirror oci://ghcr.io/mirrors-apac/charts/mirror -f values.yaml
```

`chart/example.yaml` is the smallest working set of values.

| Value | Default | Meaning |
|---|---|---|
| `host` | required | the mirror's domain |
| `contact` | none | an email address to show at the top of folder pages and in the rsync welcome message (`chart/files/browse.html` and `chart/files/motd`) |
| `aliases` | none | other domains for the same mirror, each with a `host` and its own `listeners.http` and `listeners.https` |
| `gateway.name`, `gateway.namespace` | required | the Gateway to attach to |
| `gateway.listeners.http`, `.https`, `.rsync` | `http`, `https`, `rsync` | its listener names |
| `mirrors` | none | one line per mirror, `name: description`, with descriptions such as `Partial  Debian, amd64 and arm64` |
| `web`, `rsyncd` | see `chart/values.yaml` | image, replicas and resources |
| `drainSeconds` | `900` | longest a stopping web or rsync pod waits for its downloads; it stops sooner once they finish |
| `stats` | disabled | the page at `/stats/`: `start` (first day counted), `victoriaMetrics` URL and `database.secret`; optionally `title` (default `host`) and `servingSince`, the month the mirror went online as `YYYY-MM` |
| `rsyncd.maxConnections` | `50` | rsync connections allowed per replica |

Each mirror is read from the volume claim `<name>-ro` in the release's namespace, which the mirror operator creates. The web server refuses AI crawlers, listed in `chart/files/Caddyfile`. The chart does not create the Gateway or its certificate. The gateway decrypts HTTPS, and its rsync listener needs TCPRoute support.

## Images

| Image | What it does |
|---|---|
| `ghcr.io/mirrors-apac/mirror-sync` | runs one sync of one mirror into `/data`, then exits. Run by the mirror operator |
| `ghcr.io/mirrors-apac/mirror-rsyncd` | serves the mirrors read-only over rsync on port 8873, from the configuration at `/etc/rsyncd/rsyncd.conf` |

Both run without root on `linux/amd64` and `linux/arm64`.

### mirror-sync

| Variable | Default | Meaning |
|---|---|---|
| `MIRROR` | required | name used in the log and the result |
| `UPSTREAMS` | required | rsync URLs separated by spaces, tried in order |
| `METHOD` | `rsync` | `rsync`, `two-stage` (Ubuntu) or `ftpsync` (Debian) |
| `TARGET` | `/data` | folder to sync into |
| `CHECK_FILE` | none | file compared first; the sync is skipped when it has not changed |
| `UPDATES` | `delayed` | `direct` keeps finished files when a large sync is interrupted |
| `RSYNC_OPTIONS` | none | extra rsync options |
| `BWLIMIT` | none | rsync bandwidth limit |
| `DROP_ATTEMPTS`, `DROP_WAIT` | `10`, `60` | tries, and seconds between them, when an upstream drops the connection; only with `UPDATES=direct` |

The result is one JSON object in the log and in the termination message. The image exits 0 when the mirror is synced or unchanged, 75 when another sync holds the lock, and 1 on failure.

## Testing

```
docker build -t mirror-rsyncd:dev images/rsyncd
docker build -t mirror-sync:dev images/sync
images/rsyncd/test.sh mirror-rsyncd:dev
images/sync/test.sh mirror-sync:dev mirror-rsyncd:dev
chart/test.sh
```

## Releasing

Each image and the chart have their own version. Pushing one of these tags runs every test, then publishes that one to GHCR.

| Tag | Publishes |
|---|---|
| `mirror-sync-v<version>` | `ghcr.io/mirrors-apac/mirror-sync` |
| `mirror-rsyncd-v<version>` | `ghcr.io/mirrors-apac/mirror-rsyncd` |
| `mirror-stats-v<version>` | `ghcr.io/mirrors-apac/mirror-stats` |
| `mirror-chart-v<version>` | `oci://ghcr.io/mirrors-apac/charts/mirror` |

## Contact

We prefer github issues. If you do not receive a response, please reach out via email.

* [Jingkai Tan](mailto:contact@jingk.ai?subject=[Mirror]mirror.jingk.ai%20issues)
* [Likang Tan](mailto:tanlikang11@gmail.com?subject=[Mirror]mirror.jingk.ai%20issues)
