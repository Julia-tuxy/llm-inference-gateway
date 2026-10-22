package backend

import (
	"strings"
	"testing"
)

func TestParseEngineStats(t *testing.T) {
	in := `# HELP vllm:num_requests_running Number of requests currently running on GPU.
# TYPE vllm:num_requests_running gauge
vllm:num_requests_running{model_name="a"} 3.0
vllm:num_requests_running{model_name="b"} 2.0
vllm:num_requests_waiting{model_name="a"} 7.0
vllm:num_requests_waiting_by_reason{reason="x"} 100
vllm:num_requests_swapped{model_name="a"} 9.0
`
	st, ok := ParseEngineStats(strings.NewReader(in))
	if !ok {
		t.Fatal("expected metrics to be found")
	}
	if st.Running != 5 || st.Waiting != 7 {
		t.Fatalf("got %+v", st)
	}
	if _, ok := ParseEngineStats(strings.NewReader("foo 1\n")); ok {
		t.Fatal("expected not found")
	}
}
