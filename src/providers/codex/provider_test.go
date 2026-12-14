package codex

import "testing"

func TestParseEvents(t *testing.T) {
	raw, usage, err := parseEvents([]byte(`{"type":"item.completed","item":{"type":"agent_message","text":"progress"}}
{"type":"item.completed","item":{"type":"web_search"}}
{"type":"item.completed","item":{"type":"agent_message","text":"final"}}
{"type":"turn.completed","usage":{"input_tokens":100,"output_tokens":50,"reasoning_output_tokens":30,"cached_input_tokens":80}}`))
	if err != nil || string(raw) != "final" || usage == nil || usage.Input != 100 || usage.Output != 50 || usage.Reasoning != 30 || usage.Cached != 80 {
		t.Fatalf("%s %+v %v", raw, usage, err)
	}
	for _, invalid := range []string{"", "{", `{"type":"turn.failed"}`, `{"type":"turn.completed"}`} {
		if _, _, err := parseEvents([]byte(invalid)); err == nil {
			t.Errorf("accepted invalid stream %q", invalid)
		}
	}
}
