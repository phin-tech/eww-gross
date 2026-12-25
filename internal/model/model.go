package model

type Finding struct {
	File    string `json:"file"`
	Line    int    `json:"line,omitempty"`
	Rule    string `json:"rule,omitempty"`
	Message string `json:"message"`
}

type CheckResult struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Category string    `json:"category"` // builtin | python | js | go | rust | elixir | hotspots | custom
	Command  string    `json:"command,omitempty"`
	Status   string    `json:"status"` // clean | findings | error | skipped
	Count    int       `json:"count"`
	Findings []Finding `json:"findings,omitempty"`
	Error    string    `json:"error,omitempty"`
}

type Report struct {
	SchemaVersion int           `json:"schema_version"`
	Date          string        `json:"date"`
	Repo          string        `json:"repo"`
	Commit        string        `json:"commit,omitempty"`
	Branch        string        `json:"branch,omitempty"`
	Ecosystems    []string      `json:"ecosystems"`
	TotalFindings int           `json:"total_findings"`
	ToolErrors    int           `json:"tool_errors"`
	Checks        []CheckResult `json:"checks"`
}
