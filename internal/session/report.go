package session

import (
	"encoding/json"
	"fmt"
	"io"
)

// Counts holds the number of findings for each severity.
type Counts struct {
	Error   int `json:"error"`
	Warning int `json:"warning"`
	Info    int `json:"info"`
}

// Count counts findings by severity.
func Count(fs []Finding) Counts {
	var c Counts
	for _, f := range fs {
		switch f.Severity {
		case Error:
			c.Error++
		case Warning:
			c.Warning++
		default:
			c.Info++
		}
	}
	return c
}

// Filter keeps the findings at or above a severity.
func Filter(fs []Finding, minSev string) []Finding {
	out := []Finding{}
	for _, f := range fs {
		if Rank(f.Severity) >= Rank(minSev) {
			out = append(out, f)
		}
	}
	return out
}

// Summary returns "findings: 0" or "findings: <e> error, <w> warning, <i> info".
func Summary(fs []Finding) string {
	if len(fs) == 0 {
		return "findings: 0"
	}
	c := Count(fs)
	return fmt.Sprintf("findings: %d error, %d warning, %d info", c.Error, c.Warning, c.Info)
}

// WriteText writes one line for each finding, then the summary.
func WriteText(w io.Writer, fs []Finding) {
	for _, f := range fs {
		fmt.Fprintf(w, "%s %-6s line %d  %s  %s\n", f.Code, f.Severity, f.Line, f.Topic, f.Message)
	}
	fmt.Fprintln(w, Summary(fs))
}

// WriteJSON writes the findings as one JSON report.
func WriteJSON(w io.Writer, file string, fs []Finding) error {
	rep := struct {
		File     string    `json:"file"`
		Findings []Finding `json:"findings"`
		Counts   Counts    `json:"counts"`
	}{file, fs, Count(fs)}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(rep)
}
