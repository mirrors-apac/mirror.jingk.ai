package stats

import (
	"fmt"
	"strings"
	"time"
)

type FreshnessStatus int

const (
	Unknown FreshnessStatus = iota
	InSync
	Behind
)

func (s FreshnessStatus) String() string {
	switch s {
	case InSync:
		return "In sync"
	case Behind:
		return "Behind"
	default:
		return "Unknown"
	}
}

type Coverage struct {
	label string
	keeps []string
}

func FullCoverage() Coverage {
	return Coverage{label: "Full"}
}

func PartialCoverage(keeps []string) Coverage {
	return Coverage{label: "Partial", keeps: keeps}
}

func (c Coverage) String() string {
	return c.label
}

func (c Coverage) Keeps() []string {
	return c.keeps
}

type Freshness struct {
	repo     string
	lag      time.Duration
	status   FreshnessStatus
	coverage Coverage
	listing  string
}

func NewFreshness(repo string, lag time.Duration, late bool) Freshness {
	status := InSync
	if late {
		status = Behind
	}
	return Freshness{repo: repo, lag: max(lag, 0), status: status}
}

func UnknownFreshness(repo string) Freshness {
	return Freshness{repo: repo, status: Unknown}
}

func (f Freshness) Covering(c Coverage) Freshness {
	f.coverage = c
	return f
}

func (f Freshness) ListedAt(url string) Freshness {
	if strings.HasPrefix(url, "https://") {
		f.listing = url
	}
	return f
}

func (f Freshness) Listing() string {
	return f.listing
}

func (f Freshness) Coverage() Coverage {
	return f.coverage
}

func (f Freshness) Repo() string {
	return f.repo
}

func (f Freshness) Status() FreshnessStatus {
	return f.status
}

func (f Freshness) Lag() string {
	if f.status == Unknown {
		return "–"
	}
	lag := f.lag.Round(time.Minute)
	hours := int(lag / time.Hour)
	minutes := int((lag % time.Hour) / time.Minute)
	switch {
	case hours >= 48:
		return fmt.Sprintf("%d d %d h", hours/24, hours%24)
	case hours > 0:
		return fmt.Sprintf("%d h %02d min", hours, minutes)
	default:
		return fmt.Sprintf("%d min", minutes)
	}
}
