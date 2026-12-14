package adapters

// analysisOutput is the structured answer the CLI returns for one repository.
type analysisOutput struct {
	ReasonSources []string        `json:"reason_sources"`
	WhyPopular    []string        `json:"why_popular"`
	Problem       string          `json:"problem"`
	Solution      string          `json:"solution"`
	TargetUsers   string          `json:"target_users"`
	LaunchChannel string          `json:"launch_channel"`
	LaunchURL     string          `json:"launch_url"`
	LaunchDate    string          `json:"launch_date"`
	HowItSpread   string          `json:"how_it_spread"`
	Timeline      []timelineEntry `json:"timeline"`
	Confidence    string          `json:"confidence"`
	Sources       []string        `json:"sources"`
}

// timelineEntry is one dated event in analysisOutput.Timeline.
type timelineEntry struct {
	Date      string `json:"date"`
	Event     string `json:"event"`
	SourceURL string `json:"source_url"`
}

// analysisSchema defines the structured output requested from each CLI.
const analysisSchema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["why_popular", "reason_sources", "problem", "solution", "target_users", "launch_channel", "launch_url",
               "launch_date", "how_it_spread", "timeline", "confidence", "sources"],
  "properties": {
    "reason_sources": {"type":"array","items":{"type":"string"},"description":"Exactly one direct supporting URL per why_popular item in matching order."},
    "why_popular":    {"type": "array", "items": {"type": "string"},
                       "description": "Concrete reasons it got popular now, one reason per item, in plain prose without numbering, Markdown, or bold lead-in titles"},
    "problem":        {"type": "string", "description": "The problem people have, in one or two sentences, without naming the project"},
    "solution":       {"type": "string", "description": "One plain paragraph of two or three sentences and at most 65 words. Start with the project name and explain how it solves the problem and what the user gets. Omit headings, numbered questions, tutorials, setup, pricing, and comparisons."},
    "target_users":   {"type": "string", "description": "Who it is for"},
    "launch_channel": {"type": "string", "description": "Where it was first introduced, e.g. Hacker News, X, Reddit, Product Hunt, blog; or unknown"},
    "launch_url":     {"type": "string", "description": "URL of the launch post, or empty if unknown"},
    "launch_date":    {"type": "string", "description": "YYYY-MM-DD, or unknown"},
    "how_it_spread":  {"type": "string", "description": "One short paragraph of 2-3 sentences (at most 70 words) summarizing how attention spread after launch"},
    "timeline": {
      "type": "array",
      "items": {
        "type": "object",
        "additionalProperties": false,
        "required": ["date", "event", "source_url"],
        "properties": {
          "date":       {"type": "string"},
          "event":      {"type": "string", "description": "One or two short sentences (at most 25 words) explaining what happened and why it mattered"},
          "source_url": {"type": "string"}
        }
      }
    },
    "confidence": {"type": "string", "enum": ["high", "medium", "low"]},
    "sources":    {"type": "array", "items": {"type": "string"},
                   "description": "A short list of distinct research sources, one plain URL per item. Keep citations out of article and event text."}
  }
}`
