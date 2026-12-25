package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type CustomCheck struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Command  string   `json:"command"`
	Args     []string `json:"args,omitempty"`
	Category string   `json:"category,omitempty"`
}

type Config struct {
	Exclude        []string      `json:"exclude,omitempty"`
	Disable        []string      `json:"disable,omitempty"`
	IncludeTests   bool          `json:"include_tests,omitempty"`
	MinCloneLines  int           `json:"min_clone_lines,omitempty"`
	SkipExternal   bool          `json:"skip_external,omitempty"`
	CustomChecks   []CustomCheck `json:"custom_checks,omitempty"`
}

func Default() Config {
	return Config{
		Exclude: []string{
			"vendor", "node_modules", "dist", "build", "target", "_build", "deps",
			".git", ".venv", "venv", "__pycache__", "migrations", ".next", "priv/static",
			"versioned_docs", "templates", "fixtures", "examples",
		},
		MinCloneLines: 10,
	}
}

func Load(repoRoot, explicit string) (Config, error) {
	cfg := Default()
	path := explicit
	if path == "" {
		candidate := filepath.Join(repoRoot, ".eww-gross.json")
		if _, err := os.Stat(candidate); err == nil {
			path = candidate
		}
	}
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.MinCloneLines <= 0 {
		cfg.MinCloneLines = 10
	}
	return cfg, nil
}

func (c Config) IsDisabled(id string) bool {
	for _, d := range c.Disable {
		if strings.EqualFold(d, id) {
			return true
		}
	}
	return false
}

func (c Config) IsExcludedDir(rel string) bool {
	norm := filepath.ToSlash(rel)
	base := filepath.Base(norm)
	for _, ex := range c.Exclude {
		ex = strings.Trim(filepath.ToSlash(ex), "/")
		if base == ex || norm == ex || strings.HasPrefix(norm, ex+"/") || strings.Contains(norm, "/"+ex+"/") {
			return true
		}
	}
	return false
}

func IsTestFile(rel string) bool {
	lower := strings.ToLower(filepath.ToSlash(rel))
	base := filepath.Base(lower)
	return strings.HasPrefix(lower, "test/") ||
		strings.HasPrefix(lower, "tests/") ||
		strings.Contains(lower, "/test/") ||
		strings.Contains(lower, "/tests/") ||
		strings.Contains(lower, "/__tests__/") ||
		base == "conftest.py" ||
		strings.HasSuffix(base, "_test.go") ||
		strings.HasSuffix(base, "_test.rs") ||
		strings.HasSuffix(base, "_test.py") ||
		strings.HasSuffix(base, "_test.exs") ||
		(strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py")) ||
		strings.Contains(base, ".test.") ||
		strings.Contains(base, ".spec.")
}

func IsSourceFile(rel string) bool {
	ext := strings.ToLower(filepath.Ext(rel))
	switch ext {
	case ".py", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts",
		".go", ".rs", ".ex", ".exs", ".rb", ".java", ".kt", ".swift", ".c", ".cpp", ".h":
		return true
	default:
		return false
	}
}
