package sandbox_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/digitalocean/godo"
	"github.com/digitalocean/godo/sandbox"
)

func TestGetMetricsAssemblesE2BShape(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/sb-1"] = reply(200, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)

	start := time.Unix(1700000000, 0).UTC()
	end := time.Unix(1700000060, 0).UTC()
	ts0, ts1 := "1700000000", "1700000030"

	a.handlers["GET /v2/insights/query/mem1/prom/api/v1/query_range"] = func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("query")
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(q, "cpu.logical.count"):
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[{"metric":{"__name__":"do.mars.system.cpu.logical.count"},"values":[[%s,"2"],[%s,"2"]]}]}}`, ts0, ts1)
		case strings.Contains(q, "cpu.utilization"):
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[
				{"metric":{"system_state":"idle"},"values":[[%s,"0.7"],[%s,"0.6"]]},
				{"metric":{"system_state":"user"},"values":[[%s,"0.2"],[%s,"0.3"]]}
			]}}`, ts0, ts1, ts0, ts1)
		case strings.Contains(q, "memory.usage"):
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[
				{"metric":{"system_state":"used"},"values":[[%s,"1000"],[%s,"1100"]]},
				{"metric":{"system_state":"cached"},"values":[[%s,"200"],[%s,"250"]]},
				{"metric":{"system_state":"free"},"values":[[%s,"800"],[%s,"650"]]}
			]}}`, ts0, ts1, ts0, ts1, ts0, ts1)
		case strings.Contains(q, "memory.utilization"):
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[]}}`)
		case strings.Contains(q, "filesystem.usage"):
			fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[
				{"metric":{"filesystem_mountpoint":"/","system_state":"used"},"values":[[%s,"5000"],[%s,"5100"]]},
				{"metric":{"filesystem_mountpoint":"/","system_state":"free"},"values":[[%s,"15000"],[%s,"14900"]]}
			]}}`, ts0, ts1, ts0, ts1)
		default:
			t.Errorf("unexpected query %q", q)
			w.WriteHeader(500)
		}
	}

	sb, err := c.Get(context.Background(), "sb-1")
	if err != nil {
		t.Fatal(err)
	}
	got, err := sb.GetMetrics(context.Background(), sandbox.GetMetricsParams{Start: start, End: end})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d metrics, want 2: %+v", len(got), got)
	}
	m0 := got[0]
	if m0.TimestampUnix != 1700000000 {
		t.Errorf("ts0 = %d", m0.TimestampUnix)
	}
	if m0.CPUCount != 2 {
		t.Errorf("cpuCount = %d", m0.CPUCount)
	}
	if m0.CPUUsedPct < 29.9 || m0.CPUUsedPct > 30.1 {
		t.Errorf("cpuUsedPct = %v, want ~30", m0.CPUUsedPct)
	}
	if m0.MemUsed != 1000 || m0.MemCache != 200 || m0.MemTotal != 2000 {
		t.Errorf("mem = used=%d cache=%d total=%d", m0.MemUsed, m0.MemCache, m0.MemTotal)
	}
	if m0.DiskUsed != 5000 || m0.DiskTotal != 20000 {
		t.Errorf("disk = used=%d total=%d", m0.DiskUsed, m0.DiskTotal)
	}
}

func TestGetMetricsRequiresWindow(t *testing.T) {
	a, c := newAPI(t)
	a.handlers["GET /v2/sandboxes/sb-1"] = reply(200, `{"sandbox":`+raw("sb-1", godo.SandboxStateRunning)+`}`)
	sb, err := c.Get(context.Background(), "sb-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sb.GetMetrics(context.Background(), sandbox.GetMetricsParams{}); err == nil {
		t.Fatal("expected error for empty window")
	}
}

func TestGetMetricsByID(t *testing.T) {
	a, c := newAPI(t)
	start := time.Unix(1700000000, 0).UTC()
	end := time.Unix(1700000030, 0).UTC()
	a.handlers["GET /v2/insights/query/mem1/prom/api/v1/query_range"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"success","data":{"resultType":"matrix","result":[]}}`)
	}
	// By-id must not call sandboxes.Get.
	got, err := c.GetMetrics(context.Background(), "sb-orphan", sandbox.GetMetricsParams{Start: start, End: end})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("got %d metrics, want 0", len(got))
	}
}

func TestGetMetricsHTMLInsights404(t *testing.T) {
	a, c := newAPI(t)
	start := time.Unix(1700000000, 0).UTC()
	end := time.Unix(1700000030, 0).UTC()
	a.handlers["GET /v2/insights/query/mem1/prom/api/v1/query_range"] = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(404)
		fmt.Fprint(w, `<!DOCTYPE html><html><title>DigitalOcean - Maintenance</title></html>`)
	}
	_, err := c.GetMetrics(context.Background(), "sb-1", sandbox.GetMetricsParams{Start: start, End: end})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), sandbox.InsightsUnavailableMsg) {
		t.Fatalf("error = %v, want InsightsUnavailableMsg", err)
	}
}
