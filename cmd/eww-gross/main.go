package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/phin-tech/eww-gross/internal/checks"
	"github.com/phin-tech/eww-gross/internal/config"
	"github.com/phin-tech/eww-gross/internal/model"
	"github.com/phin-tech/eww-gross/internal/report"
)

func main() {
	var (
		repoPath     string
		cfgPath      string
		format       string
		outPath      string
		htmlOutPath  string
		jsonOutPath  string
		builtinOnly  bool
		includeTests bool
		failOnFind   bool
		maxPerCheck  int
	)

	fs := flag.NewFlagSet("eww-gross", flag.ExitOnError)
	fs.StringVar(&repoPath, "path", ".", "Repository path to scan")
	fs.StringVar(&cfgPath, "config", "", "Explicit path to .eww-gross.json")
	fs.StringVar(&format, "format", "table", "Output format: table | md | json | html")
	fs.StringVar(&outPath, "output", "", "Write output to file instead of stdout")
	fs.StringVar(&htmlOutPath, "html", "", "Also write self-contained HTML report to this path")
	fs.StringVar(&jsonOutPath, "json", "", "Also write JSON report to this path")
	fs.BoolVar(&builtinOnly, "builtin-only", false, "Run only built-in zero-dependency scans")
	fs.BoolVar(&includeTests, "include-tests", false, "Include test files in built-in scans")
	fs.BoolVar(&failOnFind, "fail-on-findings", false, "Exit with code 1 if any findings are reported")
	fs.IntVar(&maxPerCheck, "max", 30, "Max findings printed per check in table/md")

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "scan" {
		args = args[1:]
	}
	_ = fs.Parse(args)

	absRoot, err := filepath.Abs(repoPath)
	if err != nil {
		fatal(err)
	}
	cfg, err := config.Load(absRoot, cfgPath)
	if err != nil {
		fatal(err)
	}
	if builtinOnly {
		cfg.SkipExternal = true
	}
	if includeTests {
		cfg.IncludeTests = true
	}

	files, testFiles, err := checks.DiscoverAllFiles(absRoot, cfg)
	if err != nil {
		fatal(err)
	}
	ecosystems := checks.DetectEcosystems(absRoot)
	if len(ecosystems) == 0 {
		ecosystems = []string{"generic"}
	}

	var results []model.CheckResult
	if !cfg.IsDisabled("swallowed-errors") {
		results = append(results, checks.RunSwallowedErrors(files))
	}
	if !cfg.IsDisabled("debug-leftovers") {
		results = append(results, checks.RunDebugLeftovers(files))
	}
	if !cfg.IsDisabled("clones") {
		results = append(results, checks.RunCloneScan(files, cfg.MinCloneLines))
	}
	if !cfg.IsDisabled("test-smells") {
		results = append(results, checks.RunTestSmells(testFiles))
	}
	results = append(results, checks.RunExternalChecks(absRoot, ecosystems, cfg)...)

	totalFindings := 0
	toolErrors := 0
	for _, r := range results {
		totalFindings += r.Count
		if r.Status == "error" {
			toolErrors++
		}
	}

	commit, branch := gitMeta(absRoot)
	rep := model.Report{
		SchemaVersion: 1,
		Date:          time.Now().UTC().Format("2006-01-02"),
		Repo:          filepath.Base(absRoot),
		Commit:        commit,
		Branch:        branch,
		Ecosystems:    ecosystems,
		TotalFindings: totalFindings,
		ToolErrors:    toolErrors,
		Checks:        results,
	}

	if htmlOutPath != "" {
		renderedHTML, err := report.RenderHTML(rep)
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(htmlOutPath, []byte(renderedHTML), 0o644); err != nil {
			fatal(err)
		}
	}
	if jsonOutPath != "" {
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(jsonOutPath, append(raw, '\n'), 0o644); err != nil {
			fatal(err)
		}
	}

	var rendered string
	switch strings.ToLower(format) {
	case "json":
		raw, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fatal(err)
		}
		rendered = string(raw) + "\n"
	case "html":
		var err error
		rendered, err = report.RenderHTML(rep)
		if err != nil {
			fatal(err)
		}
	case "md", "markdown":
		rendered = report.RenderMarkdown(rep, maxPerCheck)
	default:
		rendered = report.RenderTable(rep, maxPerCheck)
	}

	if outPath != "" {
		if err := os.WriteFile(outPath, []byte(rendered), 0o644); err != nil {
			fatal(err)
		}
	} else {
		fmt.Print(rendered)
	}

	if failOnFind && (totalFindings > 0 || toolErrors > 0) {
		os.Exit(1)
	}
}

func gitMeta(root string) (string, string) {
	run := func(args ...string) string {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		out, err := cmd.Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(out))
	}
	commit := run("rev-parse", "--short", "HEAD")
	if commit == "" {
		commit = "uncommitted"
	}
	branch := run("rev-parse", "--abbrev-ref", "HEAD")
	if branch == "" {
		branch = "HEAD"
	}
	return commit, branch
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(2)
}
