package report

import (
	"fmt"
	"strings"

	"github.com/phin-tech/eww-gross/internal/model"
)

const IssueMarker = "<!-- eww-gross-report -->"

func RenderTable(r model.Report, maxPerCheck int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "🤢 eww-gross report: %s  (%s @ %s, ecosystems: %s)\n\n",
		r.Repo, r.Branch, r.Commit, strings.Join(r.Ecosystems, ", "))

	fmt.Fprintf(&b, "%-46s %-10s %8s\n", "CHECK", "STATUS", "FINDINGS")
	b.WriteString(strings.Repeat("-", 68) + "\n")
	for _, c := range r.Checks {
		badge := "✅ clean"
		switch c.Status {
		case "findings":
			badge = "🤢 smells"
		case "error":
			badge = "⚠️  error"
		}
		fmt.Fprintf(&b, "%-46s %-10s %8d\n", truncate(c.Name, 46), badge, c.Count)
	}
	fmt.Fprintf(&b, "\nTotal findings: %d (tool errors: %d)\n", r.TotalFindings, r.ToolErrors)

	for _, c := range r.Checks {
		if c.Count == 0 && c.Error == "" {
			continue
		}
		fmt.Fprintf(&b, "\n── %s (%d) ──\n", c.Name, c.Count)
		if c.Error != "" {
			fmt.Fprintf(&b, "  error: %s\n", c.Error)
			continue
		}
		limit := min(len(c.Findings), maxPerCheck)
		for _, f := range c.Findings[:limit] {
			if f.File != "" && f.Line > 0 {
				fmt.Fprintf(&b, "  • %s:%d [%s] %s\n", f.File, f.Line, f.Rule, f.Message)
			} else if f.File != "" {
				fmt.Fprintf(&b, "  • %s %s\n", f.File, f.Message)
			} else {
				fmt.Fprintf(&b, "  • %s\n", f.Message)
			}
		}
		if len(c.Findings) > limit {
			fmt.Fprintf(&b, "  ... (%d more)\n", len(c.Findings)-limit)
		}
	}
	return b.String()
}

func RenderMarkdown(r model.Report, maxPerCheck int) string {
	var b strings.Builder
	b.WriteString(IssueMarker + "\n")
	fmt.Fprintf(&b, "# 🤢 Code Hygiene Report — `%s` (%s)\n\n", r.Repo, r.Date)
	fmt.Fprintf(&b, "> **Branch:** `%s` · **Commit:** `%s` · **Ecosystems:** %s · **Total findings:** **%d**\n\n",
		r.Branch, r.Commit, strings.Join(r.Ecosystems, ", "), r.TotalFindings)

	b.WriteString("| Check | Status | Findings |\n| :--- | :--- | ---: |\n")
	for _, c := range r.Checks {
		status := "✅ Clean"
		if c.Status == "findings" {
			status = "🤢 Findings"
		} else if c.Status == "error" {
			status = "⚠️ Error"
		}
		fmt.Fprintf(&b, "| %s | %s | **%d** |\n", c.Name, status, c.Count)
	}
	b.WriteString("\n")

	for _, c := range r.Checks {
		if c.Count == 0 && c.Error == "" {
			continue
		}
		fmt.Fprintf(&b, "<details>\n<summary><strong>%s</strong> — %d finding(s)</summary>\n\n```text\n", c.Name, c.Count)
		if c.Error != "" {
			b.WriteString(c.Error + "\n")
		} else {
			limit := min(len(c.Findings), maxPerCheck)
			for _, f := range c.Findings[:limit] {
				if f.File != "" && f.Line > 0 {
					fmt.Fprintf(&b, "%s:%d [%s] %s\n", f.File, f.Line, f.Rule, f.Message)
				} else {
					fmt.Fprintf(&b, "%s\n", f.Message)
				}
			}
			if len(c.Findings) > limit {
				fmt.Fprintf(&b, "... (%d more)\n", len(c.Findings)-limit)
			}
		}
		b.WriteString("```\n\n</details>\n\n")
	}
	return b.String()
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
