package report

import (
	"strings"
	"testing"

	"github.com/phin-tech/eww-gross/internal/model"
)

func TestRenderHTMLEmbedsJSON(t *testing.T) {
	rep := model.Report{
		SchemaVersion: 1,
		Date:          "2026-12-25",
		Repo:          "demo",
		Branch:        "main",
		Commit:        "abc1234",
		Ecosystems:    []string{"go"},
		TotalFindings: 1,
		Checks: []model.CheckResult{
			{
				ID: "swallowed-errors", Name: "Swallowed Errors", Category: "builtin",
				Status: "findings", Count: 1,
				Findings: []model.Finding{{File: "a.go", Line: 10, Rule: "empty-err-check", Message: "empty </script> test"}},
			},
		},
	}
	htmlOut, err := RenderHTML(rep)
	if err != nil {
		t.Fatalf("RenderHTML failed: %v", err)
	}
	if !strings.Contains(htmlOut, `<script id="eww-gross-data" type="application/json">`) {
		t.Fatalf("missing embedded JSON script tag")
	}
	if strings.Contains(htmlOut, "empty </script> test") {
		t.Fatalf("unescaped </script> leaked into HTML")
	}
}
