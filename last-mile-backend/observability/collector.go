// observability — 관리자용 in-process HTTP 메트릭·액세스 로그 (재시작 시 초기화)
package observability

import (
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const logCap = 600

type slot struct {
	epoch int64
	n     int64
	errN  int64
	sumNs int64
	maxNs int64
}

// LogEntry : 액세스 로그 한 줄 (민감 본문·쿼리 미포함)
type LogEntry struct {
	ID        int64   `json:"id"`
	Ts        string  `json:"ts"`
	Method    string  `json:"method"`
	Path      string  `json:"path"`
	Status    int     `json:"status"`
	LatencyMs float64 `json:"latency_ms"`
}

// MetricsResponse : 최근 윈도 집계
type MetricsResponse struct {
	WindowSec int `json:"window_sec"`

	RequestsInWindow int64 `json:"requests_in_window"`
	ErrorsInWindow   int64 `json:"errors_in_window"`
	ErrorRatePercent float64 `json:"error_rate_percent"`

	RequestsPerSecInstant float64 `json:"requests_per_sec_instant"`
	RequestsPerSecAvg     float64 `json:"requests_per_sec_avg"`

	AvgLatencyMs float64 `json:"avg_latency_ms"`
	MaxLatencyMs float64 `json:"max_latency_ms"`
}

// Collector : 프로세스 단위 싱글톤
type Collector struct {
	mu sync.Mutex

	slots [60]slot

	nextLogID int64
	logBuf    [logCap]LogEntry
	logN      int
	logStart  int
}

var defaultCollector = &Collector{}

func skipTelemetryPath(path string) bool {
	if path == "" {
		return false
	}
	// 관리자 대시보드 폴링이 메트릭·로그를 오염시키지 않도록 제외
	return strings.HasPrefix(path, "/api/v1/system/metrics") ||
		strings.HasPrefix(path, "/api/v1/system/logs") ||
		strings.HasPrefix(path, "/api/v1/system/stats")
}

// Middleware : 요청 단위 지연·상태·경로 기록
func Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		skip := skipTelemetryPath(path)
		start := time.Now()
		c.Next()
		if skip {
			return
		}
		status := c.Writer.Status()
		dur := time.Since(start)
		route := c.FullPath()
		if route == "" {
			route = path
		}
		defaultCollector.record(start, c.Request.Method, route, status, dur)
	}
}

func (c *Collector) record(start time.Time, method, path string, status int, dur time.Duration) {
	sec := start.Unix()
	ns := dur.Nanoseconds()

	c.mu.Lock()
	defer c.mu.Unlock()

	idx := int(sec % 60)
	s := &c.slots[idx]
	if s.epoch != sec {
		s.epoch = sec
		s.n = 0
		s.errN = 0
		s.sumNs = 0
		s.maxNs = 0
	}
	s.n++
	if status >= 400 {
		s.errN++
	}
	s.sumNs += ns
	if ns > s.maxNs {
		s.maxNs = ns
	}

	const maxPath = 200
	if len(path) > maxPath {
		path = path[:maxPath] + "…"
	}

	c.nextLogID++
	le := LogEntry{
		ID:        c.nextLogID,
		Ts:        start.UTC().Format(time.RFC3339Nano),
		Method:    method,
		Path:      path,
		Status:    status,
		LatencyMs: float64(dur.Microseconds()) / 1000.0,
	}
	if c.logN < logCap {
		pos := (c.logStart + c.logN) % logCap
		c.logBuf[pos] = le
		c.logN++
	} else {
		c.logBuf[c.logStart] = le
		c.logStart = (c.logStart + 1) % logCap
	}
}

// SnapshotMetrics : 최근 60초 + 직전 1초 RPS
func (c *Collector) SnapshotMetrics(now time.Time) MetricsResponse {
	cutoff := now.Unix() - 60
	cur := now.Unix()

	c.mu.Lock()
	defer c.mu.Unlock()

	var totalN, errN int64
	var sumNs int64
	var winMaxNs int64
	var instantN int64

	for i := range c.slots {
		s := &c.slots[i]
		if s.epoch == 0 || s.epoch < cutoff {
			continue
		}
		totalN += s.n
		errN += s.errN
		sumNs += s.sumNs
		if s.maxNs > winMaxNs {
			winMaxNs = s.maxNs
		}
		if s.epoch == cur {
			instantN += s.n
		}
	}

	out := MetricsResponse{
		WindowSec:             60,
		RequestsInWindow:      totalN,
		ErrorsInWindow:        errN,
		RequestsPerSecInstant: float64(instantN),
		MaxLatencyMs:          float64(winMaxNs) / 1e6,
	}
	if totalN > 0 {
		out.ErrorRatePercent = float64(errN) * 100.0 / float64(totalN)
		out.AvgLatencyMs = float64(sumNs) / float64(totalN) / 1e6
		out.RequestsPerSecAvg = float64(totalN) / 60.0
	}
	return out
}

// LogsSnapshot : afterID 초과만, 최대 limit (최신 쪽 우선 잘라냄)
func (c *Collector) LogsSnapshot(limit int, afterID int64) []LogEntry {
	if limit <= 0 {
		limit = 200
	}
	if limit > logCap {
		limit = logCap
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	ordered := make([]LogEntry, 0, c.logN)
	for i := 0; i < c.logN; i++ {
		pos := (c.logStart + i) % logCap
		ordered = append(ordered, c.logBuf[pos])
	}
	if afterID > 0 {
		filtered := ordered[:0]
		for _, e := range ordered {
			if e.ID > afterID {
				filtered = append(filtered, e)
			}
		}
		ordered = filtered
	}
	if len(ordered) > limit {
		ordered = ordered[len(ordered)-limit:]
	}
	return ordered
}
