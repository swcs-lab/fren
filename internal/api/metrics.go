package api

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type metrics struct {
	mu       sync.Mutex
	m        map[string]int64
	buckets  []int64
	count    int64
	sum      float64
	dbErrors func() int64
}

var durationBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

func newMetrics() *metrics {
	return &metrics{m: map[string]int64{}, buckets: make([]int64, len(durationBuckets))}
}

func (m *metrics) inc(key string) {
	m.mu.Lock()
	m.m[key]++
	m.mu.Unlock()
}

func (m *metrics) observe(d time.Duration) {
	sec := d.Seconds()
	m.mu.Lock()
	for i, le := range durationBuckets {
		if sec <= le {
			m.buckets[i]++
		}
	}
	m.count++
	m.sum += sec
	m.mu.Unlock()
}

func (m *metrics) handler(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	for k, v := range m.m {
		_, _ = fmt.Fprintf(w, "# TYPE %s counter\n%s %d\n", strings.Split(k, "{")[0], k, v)
	}
	if m.dbErrors != nil {
		_, _ = fmt.Fprintf(w, "# TYPE db_errors_total counter\ndb_errors_total %d\n", m.dbErrors())
	}
	_, _ = fmt.Fprintf(w, "# TYPE identify_duration_seconds histogram\n")
	for i, le := range durationBuckets {
		_, _ = fmt.Fprintf(w, "identify_duration_seconds_bucket{le=\"%g\"} %d\n", le, m.buckets[i])
	}
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_bucket{le=\"+Inf\"} %d\n", m.count)
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_sum %g\n", m.sum)
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_count %d\n", m.count)
}

// ---------- router ----------
