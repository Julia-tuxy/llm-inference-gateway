package backend

import (
	"bufio"
	"io"
	"strconv"
	"strings"
)

// EngineStats is the subset of vLLM's Prometheus metrics the router uses.
type EngineStats struct {
	Running float64 // vllm:num_requests_running
	Waiting float64 // vllm:num_requests_waiting
}

// ParseEngineStats extracts EngineStats from a Prometheus text exposition.
// Samples with several label sets (e.g. one per served model) are summed.
// It deliberately avoids a full exposition parser: vLLM's output is simple
// and this runs several times a second per replica.
func ParseEngineStats(r io.Reader) (EngineStats, bool) {
	var st EngineStats
	found := false
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || line[0] == '#' {
			continue
		}
		var dst *float64
		switch {
		case hasMetric(line, "vllm:num_requests_running"):
			dst = &st.Running
		case hasMetric(line, "vllm:num_requests_waiting"):
			dst = &st.Waiting
		default:
			continue
		}
		fields := strings.Fields(line[strings.LastIndexByte(line, '}')+1:])
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseFloat(fields[0], 64)
		if err != nil {
			continue
		}
		*dst += v
		found = true
	}
	return st, found
}

// hasMetric reports whether line is a sample of exactly the named metric.
func hasMetric(line, name string) bool {
	if !strings.HasPrefix(line, name) {
		return false
	}
	rest := line[len(name):]
	return rest != "" && (rest[0] == '{' || rest[0] == ' ')
}
