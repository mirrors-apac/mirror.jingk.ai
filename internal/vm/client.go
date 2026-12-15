package vm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const maxResponseBytes = 8 << 20

type Sample struct {
	Labels map[string]string
	Value  float64
}

type Client struct {
	endpoint *url.URL
	http     *http.Client
}

func NewClient(base string, hc *http.Client) (*Client, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, fmt.Errorf("parse victoriametrics url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("victoriametrics url %q needs an http or https scheme", base)
	}
	if hc == nil {
		hc = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{endpoint: u.JoinPath("api", "v1", "query"), http: hc}, nil
}

type response struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
	Data      struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  [2]any            `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

func (c *Client) Query(ctx context.Context, query string, at time.Time) ([]Sample, error) {
	u := *c.endpoint
	u.RawQuery = url.Values{
		"query": {query},
		"time":  {strconv.FormatInt(at.Unix(), 10)},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query victoriametrics: %w", err)
	}
	defer res.Body.Close()

	var body response
	if err := json.NewDecoder(io.LimitReader(res.Body, maxResponseBytes)).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode victoriametrics response (http %d): %w", res.StatusCode, err)
	}
	if body.Status != "success" {
		return nil, fmt.Errorf("victoriametrics %s: %s", body.ErrorType, body.Error)
	}
	if body.Data.ResultType != "vector" {
		return nil, fmt.Errorf("victoriametrics returned %q, want vector", body.Data.ResultType)
	}

	samples := make([]Sample, 0, len(body.Data.Result))
	for _, r := range body.Data.Result {
		v, err := sampleValue(r.Value[1])
		if err != nil {
			return nil, err
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		samples = append(samples, Sample{Labels: r.Metric, Value: v})
	}
	return samples, nil
}

var errValue = errors.New("victoriametrics sample value is not a numeric string")

func sampleValue(raw any) (float64, error) {
	s, ok := raw.(string)
	if !ok {
		return 0, errValue
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", errValue, s)
	}
	return v, nil
}
