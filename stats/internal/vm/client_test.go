package vm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func serve(t *testing.T, status int, body string, check func(*http.Request)) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if check != nil {
			check(r)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL+"/select/0/prometheus", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestQuerySendsQueryAndTime(t *testing.T) {
	at := time.Unix(1_765_670_400, 0)
	c := serve(t, 200, `{"status":"success","data":{"resultType":"vector","result":[]}}`, func(r *http.Request) {
		if r.URL.Path != "/select/0/prometheus/api/v1/query" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if got := r.URL.Query().Get("query"); got != `sum by (repo) (increase(x{a="b&c"}[1d]))` {
			t.Errorf("query = %q", got)
		}
		if got := r.URL.Query().Get("time"); got != "1765670400" {
			t.Errorf("time = %q", got)
		}
	})
	if _, err := c.Query(context.Background(), `sum by (repo) (increase(x{a="b&c"}[1d]))`, at); err != nil {
		t.Fatal(err)
	}
}

func TestQueryParsesVector(t *testing.T) {
	c := serve(t, 200, `{"status":"success","data":{"resultType":"vector","result":[
		{"metric":{"repo":"archlinux"},"value":[1765670400,"1234.5"]},
		{"metric":{"repo":"alpine"},"value":[1765670400,"NaN"]},
		{"metric":{"repo":"debian"},"value":[1765670400,"+Inf"]},
		{"metric":{},"value":[1765670400,"0"]}
	]}}`, nil)
	got, err := c.Query(context.Background(), "q", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("samples = %+v, want NaN and Inf dropped", got)
	}
	if got[0].Labels["repo"] != "archlinux" || got[0].Value != 1234.5 {
		t.Errorf("first = %+v", got[0])
	}
}

func TestQueryErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"vm error", 422, `{"status":"error","errorType":"422","error":"cannot parse query"}`, "cannot parse query"},
		{"matrix", 200, `{"status":"success","data":{"resultType":"matrix","result":[]}}`, `want vector`},
		{"not json", 502, `<html>bad gateway</html>`, "http 502"},
		{"numeric value", 200, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,2]}]}}`, "not a numeric string"},
		{"bad number", 200, `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,"lots"]}]}}`, "lots"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := serve(t, tc.status, tc.body, nil)
			_, err := c.Query(context.Background(), "q", time.Now())
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestQueryHonoursContext(t *testing.T) {
	c := serve(t, 200, `{}`, func(r *http.Request) { <-r.Context().Done() })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Query(ctx, "q", time.Now()); err == nil {
		t.Error("cancelled context did not fail the query")
	}
}

func TestNewClientRejectsBadURLs(t *testing.T) {
	for _, u := range []string{"", "victoria:8428", "ftp://vm", "://"} {
		if _, err := NewClient(u, nil); err == nil {
			t.Errorf("NewClient(%q) succeeded", u)
		}
	}
}
