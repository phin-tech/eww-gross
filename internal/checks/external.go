package checks

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/phin-tech/eww-gross/internal/config"
	"github.com/phin-tech/eww-gross/internal/model"
)

func DetectEcosystems(root string) []string {
	var eco []string
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(root, name))
		return err == nil
	}
	if exists("pyproject.toml") || exists("requirements.txt") {
		eco = append(eco, "python")
	}
	if exists("package.json") {
		eco = append(eco, "js")
	}
	if exists("go.mod") {
		eco = append(eco, "go")
	}
	if exists("Cargo.toml") {
		eco = append(eco, "rust")
	}
	if exists("mix.exs") {
		eco = append(eco, "elixir")
	}
	return eco
}

type externalSpec struct {
	id       string
	name     string
	category string
	bin      string
	args     []string
	parse    func(stdout, stderr string, exitCode int) model.CheckResult
}

func RunExternalChecks(root string, ecosystems []string, cfg config.Config) []model.CheckResult {
	if cfg.SkipExternal {
		return nil
	}
	hasEco := func(target string) bool {
		for _, e := range ecosystems {
			if e == target {
				return true
			}
		}
		return false
	}

	var specs []externalSpec

	if hasEco("python") {
		specs = append(specs,
			externalSpec{
				id: "ruff", name: "Ruff (Python lint)", category: "python",
				bin: "ruff", args: []string{"check", "--output-format", "concise", "."},
				parse: parseLineFindings("ruff", "Ruff (Python lint)", "python", "ruff check .", func(ln string) bool {
					return !strings.HasPrefix(ln, "Found ") && !strings.HasPrefix(ln, "[*]") && !strings.Contains(ln, "All checks passed")
				}),
			},
			externalSpec{
				id: "ty", name: "ty (Python types)", category: "python",
				bin: "ty", args: []string{"check", "--output-format", "concise"},
				parse: parseLineFindings("ty", "ty (Python types)", "python", "ty check", func(ln string) bool {
					return strings.Contains(ln, ": error[") || strings.Contains(ln, ": warning[")
				}),
			},
			externalSpec{
				id: "vulture", name: "Vulture (Python dead code)", category: "python",
				bin: "vulture", args: []string{"."},
				parse: parseLineFindings("vulture", "Vulture (Python dead code)", "python", "vulture .", func(ln string) bool { return true }),
			},
			externalSpec{
				id: "deptry", name: "deptry (Python deps)", category: "python",
				bin: "deptry", args: []string{"."},
				parse: parseLineFindings("deptry", "deptry (Python deps)", "python", "deptry .", func(ln string) bool {
					return strings.Contains(ln, "DEP00")
				}),
			},
			externalSpec{
				id: "bandit", name: "Bandit (Python security)", category: "python",
				bin: "bandit", args: []string{"-r", ".", "-ll", "-f", "json", "-q"},
				parse: parseBandit,
			},
			externalSpec{
				id: "pip-audit", name: "pip-audit (Python CVEs)", category: "python",
				bin: "pip-audit", args: []string{"--format", "json", "--progress-spinner", "off"},
				parse: parsePipAudit,
			},
		)
	}

	if hasEco("go") {
		specs = append(specs,
			externalSpec{
				id: "go-vet", name: "go vet", category: "go",
				bin: "go", args: []string{"vet", "./..."},
				parse: parseLineFindings("go-vet", "go vet", "go", "go vet ./...", func(ln string) bool {
					return !strings.HasPrefix(ln, "# ")
				}),
			},
			externalSpec{
				id: "govulncheck", name: "govulncheck (Go CVEs)", category: "go",
				bin: "govulncheck", args: []string{"./..."},
				parse: parseLineFindings("govulncheck", "govulncheck (Go CVEs)", "go", "govulncheck ./...", func(ln string) bool {
					return strings.Contains(ln, "Vulnerability #")
				}),
			},
		)
	}

	if hasEco("rust") {
		specs = append(specs,
			externalSpec{
				id: "cargo-machete", name: "cargo-machete (unused crates)", category: "rust",
				bin: "cargo-machete", args: []string{},
				parse: parseLineFindings("cargo-machete", "cargo-machete (unused crates)", "rust", "cargo machete", func(ln string) bool {
					return strings.HasPrefix(ln, "\t") || strings.Contains(ln, "-- ")
				}),
			},
		)
	}

	if hasEco("js") {
		specs = append(specs,
			externalSpec{
				id: "knip", name: "knip (JS/TS dead code)", category: "js",
				bin: "knip", args: []string{"--no-progress"},
				parse: parseLineFindings("knip", "knip (JS/TS dead code)", "js", "knip", func(ln string) bool { return true }),
			},
		)
	}

	// Optional hot-potato integration if installed on PATH
	specs = append(specs, externalSpec{
		id: "hot-potato", name: "hot-potato (critical hotspots)", category: "hotspots",
		bin: "hot-potato", args: []string{"scan", "--format", "json"},
		parse: parseHotPotato,
	})

	// Custom user-configured checks
	for _, cc := range cfg.CustomChecks {
		cat := cc.Category
		if cat == "" {
			cat = "custom"
		}
		specs = append(specs, externalSpec{
			id: cc.ID, name: cc.Name, category: cat,
			bin: cc.Command, args: cc.Args,
			parse: parseLineFindings(cc.ID, cc.Name, cat, cc.Command, func(string) bool { return true }),
		})
	}

	// Filter to enabled & installed CLIs, then run in parallel
	var active []externalSpec
	for _, s := range specs {
		if cfg.IsDisabled(s.id) {
			continue
		}
		if _, err := exec.LookPath(s.bin); err != nil {
			continue
		}
		active = append(active, s)
	}

	results := make([]model.CheckResult, len(active))
	var wg sync.WaitGroup
	for i, spec := range active {
		wg.Add(1)
		go func(idx int, s externalSpec) {
			defer wg.Done()
			cmd := exec.Command(s.bin, s.args...)
			cmd.Dir = root
			var outBuf, errBuf bytes.Buffer
			cmd.Stdout = &outBuf
			cmd.Stderr = &errBuf
			err := cmd.Run()
			code := 0
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					code = ee.ExitCode()
				} else {
					results[idx] = model.CheckResult{
						ID: s.id, Name: s.name, Category: s.category,
						Status: "error", Error: err.Error(),
					}
					return
				}
			}
			results[idx] = s.parse(outBuf.String(), errBuf.String(), code)
		}(i, spec)
	}
	wg.Wait()
	return results
}

func parseLineFindings(id, name, category, cmd string, keep func(string) bool) func(string, string, int) model.CheckResult {
	return func(stdout, stderr string, exitCode int) model.CheckResult {
		var findings []model.Finding
		for _, raw := range strings.Split(stdout+"\n"+stderr, "\n") {
			ln := strings.TrimSpace(raw)
			if ln == "" || !keep(ln) {
				continue
			}
			findings = append(findings, model.Finding{Message: ln})
		}
		status := "clean"
		if len(findings) > 0 {
			status = "findings"
		} else if exitCode != 0 && exitCode != 1 && exitCode != 3 {
			return model.CheckResult{ID: id, Name: name, Category: category, Command: cmd, Status: "error", Error: strings.TrimSpace(stderr)}
		}
		return model.CheckResult{
			ID: id, Name: name, Category: category, Command: cmd,
			Status: status, Count: len(findings), Findings: findings,
		}
	}
}

func parseBandit(stdout, stderr string, _ int) model.CheckResult {
	var parsed struct {
		Results []struct {
			Severity   string `json:"issue_severity"`
			TestID     string `json:"test_id"`
			Filename   string `json:"filename"`
			LineNumber int    `json:"line_number"`
			Text       string `json:"issue_text"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		return model.CheckResult{ID: "bandit", Name: "Bandit (Python security)", Category: "python", Status: "error", Error: strings.TrimSpace(stderr)}
	}
	findings := make([]model.Finding, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		findings = append(findings, model.Finding{
			File: r.Filename, Line: r.LineNumber, Rule: r.TestID,
			Message: "[" + r.Severity + "] " + strings.TrimSpace(r.Text),
		})
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID: "bandit", Name: "Bandit (Python security)", Category: "python",
		Command: "bandit -r . -ll", Status: status, Count: len(findings), Findings: findings,
	}
}

func parsePipAudit(stdout, stderr string, _ int) model.CheckResult {
	var parsed struct {
		Dependencies []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Vulns   []struct {
				ID string `json:"id"`
			} `json:"vulns"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		return model.CheckResult{ID: "pip-audit", Name: "pip-audit (Python CVEs)", Category: "python", Status: "error", Error: strings.TrimSpace(stderr)}
	}
	var findings []model.Finding
	for _, d := range parsed.Dependencies {
		for _, v := range d.Vulns {
			findings = append(findings, model.Finding{
				Rule:    v.ID,
				Message: d.Name + "==" + d.Version + " (" + v.ID + ")",
			})
		}
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID: "pip-audit", Name: "pip-audit (Python CVEs)", Category: "python",
		Command: "pip-audit", Status: status, Count: len(findings), Findings: findings,
	}
}

func parseHotPotato(stdout, stderr string, _ int) model.CheckResult {
	var parsed struct {
		Files []struct {
			Path       string  `json:"path"`
			Score      float64 `json:"score"`
			Quadrant   string  `json:"quadrant"`
			Trajectory string  `json:"trajectory"`
			Cognitive  int     `json:"cognitive"`
			Commits    int     `json:"commits"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		return model.CheckResult{ID: "hot-potato", Name: "hot-potato (critical hotspots)", Category: "hotspots", Status: "error", Error: strings.TrimSpace(stderr)}
	}
	var findings []model.Finding
	for _, f := range parsed.Files {
		if f.Quadrant == "unprotected_hot_potato" || f.Quadrant == "covered_hot_potato" {
			findings = append(findings, model.Finding{
				File:    f.Path,
				Rule:    f.Quadrant,
				Message: f.Path + " (" + f.Trajectory + ", cog=" + itoa(f.Cognitive) + ", commits=" + itoa(f.Commits) + ")",
			})
		}
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID: "hot-potato", Name: "hot-potato (critical hotspots)", Category: "hotspots",
		Command: "hot-potato scan --format json", Status: status, Count: len(findings), Findings: findings,
	}
}
