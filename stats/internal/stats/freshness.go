package stats

import (
	"fmt"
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

type Freshness struct {
	repo   string
	lag    time.Duration
	status FreshnessStatus
}

func NewFreshness(repo string, lag time.Duration, limit time.Duration) Freshness {
	status := InSync
	if lag > limit {
		status = Behind
	}
	return Freshness{repo: repo, lag: max(lag, 0), status: status}
}

func UnknownFreshness(repo string) Freshness {
	return Freshness{repo: repo, status: Unknown}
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
