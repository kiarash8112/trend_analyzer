package claude

import "encoding/json"

// CLIResult is the raw JSON printed by `claude -p --output-format json`.
type CLIResult struct {
	Type             string          `json:"type"`
	Subtype          string          `json:"subtype"` // "success" or an error kind
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"` // set when --json-schema is used
	NumTurns         int             `json:"num_turns"`
	DurationMS       int             `json:"duration_ms"`
	TotalCostUSD     float64         `json:"total_cost_usd"`
}
