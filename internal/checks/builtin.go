package checks

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/phin-tech/eww-gross/internal/config"
	"github.com/phin-tech/eww-gross/internal/model"
)

type SourceFile struct {
	Rel   string
	Ext   string
	Lines []string
	Raw   string
}

var generatedMarkers = []string{
	"code generated", "@generated", "do not edit", "auto-generated", "automatically generated",
}

func DiscoverSourceFiles(root string, cfg config.Config) ([]SourceFile, error) {
	prod, _, err := DiscoverAllFiles(root, cfg)
	return prod, err
}

func DiscoverAllFiles(root string, cfg config.Config) (prod []SourceFile, tests []SourceFile, err error) {
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, relErr := filepath.Rel(root, p)
		if relErr != nil || rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && d.Name() != "." {
				return filepath.SkipDir
			}
			if cfg.IsExcludedDir(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !config.IsSourceFile(rel) || strings.HasSuffix(rel, ".min.js") || strings.HasSuffix(rel, ".d.ts") || strings.HasSuffix(rel, ".pb.go") {
			return nil
		}
		isTest := config.IsTestFile(rel)
		data, readErr := os.ReadFile(p)
		if readErr != nil || len(data) > 2*1024*1024 || bytes.IndexByte(data, 0) >= 0 {
			return nil
		}
		raw := string(data)
		lines := strings.Split(raw, "\n")
		if isGenerated(lines) {
			return nil
		}
		sf := SourceFile{
			Rel:   rel,
			Ext:   strings.ToLower(filepath.Ext(rel)),
			Lines: lines,
			Raw:   raw,
		}
		if isTest {
			tests = append(tests, sf)
			if cfg.IncludeTests {
				prod = append(prod, sf)
			}
		} else {
			prod = append(prod, sf)
		}
		return nil
	})
	sort.Slice(prod, func(i, j int) bool { return prod[i].Rel < prod[j].Rel })
	sort.Slice(tests, func(i, j int) bool { return tests[i].Rel < tests[j].Rel })
	return prod, tests, err
}

func isGenerated(lines []string) bool {
	limit := min(10, len(lines))
	for i := range limit {
		low := strings.ToLower(lines[i])
		for _, m := range generatedMarkers {
			if strings.Contains(low, m) {
				return true
			}
		}
	}
	return false
}

func hasIgnoreMarker(s string) bool {
	low := strings.ToLower(s)
	return strings.Contains(low, "eww-ignore") ||
		strings.Contains(low, "swallowed-ok") ||
		strings.Contains(low, "noqa") ||
		strings.Contains(low, "eslint-disable")
}

// --- 1. Swallowed Errors (Python, JS/TS, Go, Rust, Elixir) ---

var (
	rePyExcept       = regexp.MustCompile(`^(\s*)except(?:\s+[^:#]*)?:\s*(?:#.*)?$`)
	rePyBareExcept   = regexp.MustCompile(`^(\s*)except\s*:\s*(?:#.*)?$`)
	// Only flag truly silent uncommented empty catch/err blocks; a comment inside `{ // ... }`
	// documents an intentional best-effort swallow.
	reJSEmptyCatch   = regexp.MustCompile(`\bcatch\s*(?:\([^)]*\))?\s*\{\s*\}`)
	reGoEmptyErrIf   = regexp.MustCompile(`if\b[^\n{]*\berr\s*!=\s*nil\s*\{\s*\}`)
	reRustEmptyErr   = regexp.MustCompile(`Err\s*\([^)]*\)\s*=>\s*(?:\(\)|\{\s*\})`)
	reElixirSwallow  = regexp.MustCompile(`(?m)^\s*rescue\s*\n\s*(?:_|_?[a-z_]*)\s*->\s*(?::ok|nil|:error|\{\s*\})\s*$`)
	reElixirInline   = regexp.MustCompile(`rescue[ \t]+_[ \t]*->[ \t]*(?::ok|nil)\b`)
)

func RunSwallowedErrors(files []SourceFile) model.CheckResult {
	var findings []model.Finding
	for _, f := range files {
		switch f.Ext {
		case ".py":
			findings = append(findings, scanPythonSwallowed(f)...)
		case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
			findings = append(findings, scanRegexSwallowed(f, reJSEmptyCatch, "empty-catch", "empty catch block")...)
		case ".go":
			findings = append(findings, scanRegexSwallowed(f, reGoEmptyErrIf, "empty-err-check", "empty `if err != nil {}` block")...)
		case ".rs":
			findings = append(findings, scanRegexSwallowed(f, reRustEmptyErr, "empty-err-arm", "empty `Err(...) => {}` match arm")...)
		case ".ex", ".exs":
			findings = append(findings, scanRegexSwallowed(f, reElixirSwallow, "elixir-rescue-swallow", "broad `rescue _ ->` silently swallows exception")...)
			findings = append(findings, scanRegexSwallowed(f, reElixirInline, "elixir-rescue-swallow", "inline `rescue _ ->` silently swallows exception")...)
		}
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID:       "swallowed-errors",
		Name:     "Swallowed Errors (Py / JS / TS / Go / Rust / Elixir)",
		Category: "builtin",
		Status:   status,
		Count:    len(findings),
		Findings: findings,
	}
}

func scanPythonSwallowed(f SourceFile) []model.Finding {
	var out []model.Finding
	for i, line := range f.Lines {
		m := rePyExcept.FindStringSubmatch(line)
		if m == nil || hasIgnoreMarker(line) {
			continue
		}
		indent := len(m[1])
		isBare := rePyBareExcept.MatchString(line)

		// Collect indented body lines belonging to this except clause
		var body []string
		for j := i + 1; j < len(f.Lines); j++ {
			trimmed := strings.TrimSpace(f.Lines[j])
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			curIndent := len(f.Lines[j]) - len(strings.TrimLeft(f.Lines[j], " \t"))
			if curIndent <= indent {
				break
			}
			body = append(body, trimmed)
		}
		if len(body) == 0 {
			continue
		}
		allNoop := true
		hasRaise := false
		ignored := false
		for _, b := range body {
			if hasIgnoreMarker(b) {
				ignored = true
			}
			codePart := strings.TrimSpace(strings.Split(b, "#")[0])
			if strings.HasPrefix(codePart, "raise") {
				hasRaise = true
			}
			if codePart != "pass" && codePart != "..." && codePart != "continue" {
				allNoop = false
			}
		}
		if ignored {
			continue
		}
		if allNoop {
			out = append(out, model.Finding{
				File:    f.Rel,
				Line:    i + 1,
				Rule:    "py-except-pass",
				Message: strings.TrimSpace(line) + " -> " + body[0],
			})
		} else if isBare && !hasRaise {
			out = append(out, model.Finding{
				File:    f.Rel,
				Line:    i + 1,
				Rule:    "py-bare-except",
				Message: "bare `except:` without re-raise",
			})
		}
	}
	return out
}

func scanRegexSwallowed(f SourceFile, re *regexp.Regexp, rule, msg string) []model.Finding {
	var out []model.Finding
	for _, loc := range re.FindAllStringIndex(f.Raw, -1) {
		snippet := f.Raw[loc[0]:loc[1]]
		if hasIgnoreMarker(snippet) {
			continue
		}
		lineNo := strings.Count(f.Raw[:loc[0]], "\n") + 1
		if lineNo >= 1 && lineNo <= len(f.Lines) && hasIgnoreMarker(f.Lines[lineNo-1]) {
			continue
		}
		out = append(out, model.Finding{
			File:    f.Rel,
			Line:    lineNo,
			Rule:    rule,
			Message: msg + ": `" + compact(snippet, 64) + "`",
		})
	}
	return out
}

// --- 2. Debug Leftovers ---

var debugPatterns = []struct {
	exts []string
	re   *regexp.Regexp
	rule string
}{
	{[]string{".py"}, regexp.MustCompile(`\b(?:breakpoint\s*\(|pdb\.set_trace\s*\()`), "py-debugger"},
	{[]string{".js", ".jsx", ".ts", ".tsx", ".mjs"}, regexp.MustCompile(`\bdebugger\s*;?`), "js-debugger"},
	{[]string{".rs"}, regexp.MustCompile(`\bdbg!\s*\(`), "rust-dbg"},
	{[]string{".ex", ".exs"}, regexp.MustCompile(`\bIO\.inspect\s*\(`), "elixir-io-inspect"},
}

func RunDebugLeftovers(files []SourceFile) model.CheckResult {
	var findings []model.Finding
	for _, f := range files {
		for _, dp := range debugPatterns {
			if !containsExt(dp.exts, f.Ext) {
				continue
			}
			for i, line := range f.Lines {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//") || hasIgnoreMarker(line) {
					continue
				}
				if dp.re.MatchString(line) {
					findings = append(findings, model.Finding{
						File:    f.Rel,
						Line:    i + 1,
						Rule:    dp.rule,
						Message: compact(trimmed, 72),
					})
				}
			}
		}
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID:       "debug-leftovers",
		Name:     "Debug Leftovers (breakpoint / debugger / dbg! / IO.inspect)",
		Category: "builtin",
		Status:   status,
		Count:    len(findings),
		Findings: findings,
	}
}

// --- 3. Cross-File Copy-Paste Clones (built-in, zero deps) ---

type normLine struct {
	orig int
	text string
}

type fileRef struct {
	fileIdx int
	lineIdx int
}

func RunCloneScan(files []SourceFile, minLines int) model.CheckResult {
	if minLines < 6 {
		minLines = 6
	}
	normByFile := make([][]normLine, len(files))
	index := make(map[string][]fileRef)

	for fi, f := range files {
		nl := normalizeLines(f.Lines)
		normByFile[fi] = nl
		if len(nl) < minLines {
			continue
		}
		for li := 0; li <= len(nl)-minLines; li++ {
			key := joinNorm(nl[li : li+minLines])
			index[key] = append(index[key], fileRef{fi, li})
		}
	}

	type cloneHit struct {
		lines int
		msg   string
		file  string
		line  int
	}
	seenPairs := make(map[string]bool)
	var hits []cloneHit

	for fi, nl := range normByFile {
		if len(nl) < minLines {
			continue
		}
		for li := 0; li <= len(nl)-minLines; {
			key := joinNorm(nl[li : li+minLines])
			refs := index[key]
			bestLen := 0
			var bestPeer fileRef
			for _, r := range refs {
				if r.fileIdx <= fi {
					continue // deduplicate undirected pairs & skip self
				}
				peerLines := normByFile[r.fileIdx]
				l := minLines
				for li+l < len(nl) && r.lineIdx+l < len(peerLines) && nl[li+l].text == peerLines[r.lineIdx+l].text {
					l++
				}
				if l > bestLen {
					bestLen = l
					bestPeer = r
				}
			}
			if bestLen >= minLines {
				aStart := nl[li].orig
				aEnd := nl[li+bestLen-1].orig
				peerNL := normByFile[bestPeer.fileIdx]
				bStart := peerNL[bestPeer.lineIdx].orig
				bEnd := peerNL[bestPeer.lineIdx+bestLen-1].orig
				pairKey := files[fi].Rel + ":" + itoa(aStart) + "|" + files[bestPeer.fileIdx].Rel + ":" + itoa(bStart)
				if !seenPairs[pairKey] {
					seenPairs[pairKey] = true
					hits = append(hits, cloneHit{
						lines: bestLen,
						file:  files[fi].Rel,
						line:  aStart,
						msg:   itoa(bestLen) + "L: " + files[fi].Rel + ":" + itoa(aStart) + "-" + itoa(aEnd) + " <-> " + files[bestPeer.fileIdx].Rel + ":" + itoa(bStart) + "-" + itoa(bEnd),
					})
				}
				li += bestLen
				continue
			}
			li++
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].lines != hits[j].lines {
			return hits[i].lines > hits[j].lines
		}
		return hits[i].msg < hits[j].msg
	})
	if len(hits) > 50 {
		hits = hits[:50]
	}

	findings := make([]model.Finding, 0, len(hits))
	for _, h := range hits {
		findings = append(findings, model.Finding{
			File:    h.file,
			Line:    h.line,
			Rule:    "copy-paste-clone",
			Message: h.msg,
		})
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID:       "clones",
		Name:     "Copy-Paste Clones (>=" + itoa(minLines) + " normalized lines)",
		Category: "builtin",
		Status:   status,
		Count:    len(findings),
		Findings: findings,
	}
}

// --- 4. Static Test Smells (skipped/focused tests, sleep timing, tautology assertions) ---

var testSmellPatterns = []struct {
	exts []string
	re   *regexp.Regexp
	rule string
	desc string
}{
	// Skipped or focused tests left in repo
	{[]string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"}, regexp.MustCompile(`\b(?:it|test|describe)\.(?:skip|only)\s*\(|\b(?:xit|xtest|xdescribe|fit|fdescribe)\s*\(`), "skipped-or-focused-test", "disabled/focused test"},
	{[]string{".py"}, regexp.MustCompile(`@(?:pytest\.mark|unittest)\.skip\b|\bpytest\.skip\s*\(`), "skipped-or-focused-test", "skipped Python test"},
	{[]string{".go"}, regexp.MustCompile(`\bt\.Skip(?:Now)?\s*\(\s*\)`), "skipped-or-focused-test", "unexplained Go t.Skip()"},
	{[]string{".rs"}, regexp.MustCompile(`#\[\s*ignore(?:\s*=|\s*\])`), "skipped-or-focused-test", "ignored Rust test"},
	{[]string{".ex", ".exs"}, regexp.MustCompile(`@(?:module)?tag\s+:skip\b`), "skipped-or-focused-test", "skipped Elixir test"},

	// Hardcoded sleeps / timing hacks in tests
	{[]string{".py"}, regexp.MustCompile(`\b(?:time|asyncio)\.sleep\s*\(`), "test-sleep", "hardcoded sleep in test (flaky timing)"},
	{[]string{".go"}, regexp.MustCompile(`\btime\.Sleep\s*\(`), "test-sleep", "hardcoded sleep in test (flaky timing)"},
	{[]string{".rs"}, regexp.MustCompile(`\b(?:std::thread|tokio::time)::sleep\s*\(`), "test-sleep", "hardcoded sleep in test (flaky timing)"},
	{[]string{".ex", ".exs"}, regexp.MustCompile(`(?::timer|Process)\.sleep\s*\(`), "test-sleep", "hardcoded sleep in test (flaky timing)"},
	{[]string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"}, regexp.MustCompile(`\bsetTimeout\s*\(`), "test-sleep", "hardcoded setTimeout in test (flaky timing)"},

	// Tautology / weakened stub assertions
	{[]string{".py"}, regexp.MustCompile(`^\s*assert\s+True\b|\bassertEqual\s*\(\s*True\s*,\s*True\s*\)`), "tautology-assertion", "trivial always-true assertion"},
	{[]string{".js", ".jsx", ".ts", ".tsx", ".mjs", ".cjs"}, regexp.MustCompile(`\bexpect\s*\(\s*true\s*\)\s*\.to(?:Be|Equal|StrictEqual)\s*\(\s*true\s*\)`), "tautology-assertion", "trivial always-true assertion"},
	{[]string{".rs"}, regexp.MustCompile(`\bassert!\s*\(\s*true\s*\)|\bassert_eq!\s*\(\s*true\s*,\s*true\s*\)`), "tautology-assertion", "trivial always-true assertion"},
	{[]string{".ex", ".exs"}, regexp.MustCompile(`^\s*assert\s+true\s*$`), "tautology-assertion", "trivial always-true assertion"},
}

func RunTestSmells(testFiles []SourceFile) model.CheckResult {
	var findings []model.Finding
	for _, f := range testFiles {
		for _, sp := range testSmellPatterns {
			if !containsExt(sp.exts, f.Ext) {
				continue
			}
			for i, line := range f.Lines {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "#[") {
					continue
				}
				if strings.HasPrefix(trimmed, "//") || hasIgnoreMarker(line) {
					continue
				}
				if sp.re.MatchString(line) {
					findings = append(findings, model.Finding{
						File:    f.Rel,
						Line:    i + 1,
						Rule:    sp.rule,
						Message: sp.desc + ": `" + compact(trimmed, 64) + "`",
					})
				}
			}
		}
	}
	status := "clean"
	if len(findings) > 0 {
		status = "findings"
	}
	return model.CheckResult{
		ID:       "test-smells",
		Name:     "Static Test Smells (skip / sleep / tautology assertions)",
		Category: "builtin",
		Status:   status,
		Count:    len(findings),
		Findings: findings,
	}
}

func normalizeLines(lines []string) []normLine {
	var out []normLine
	for i, raw := range lines {
		t := strings.TrimSpace(raw)
		if t == "" || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") ||
			strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") ||
			t == "{" || t == "}" || t == ")" || t == ");" || t == "]" || t == "end" ||
			strings.HasPrefix(t, "import ") || strings.HasPrefix(t, "from ") ||
			strings.HasPrefix(t, "use ") || strings.HasPrefix(t, "alias ") ||
			strings.HasPrefix(t, "package ") {
			continue
		}
		collapsed := strings.Join(strings.Fields(t), " ")
		out = append(out, normLine{orig: i + 1, text: collapsed})
	}
	return out
}

func joinNorm(slice []normLine) string {
	var b strings.Builder
	for i, l := range slice {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(l.text)
	}
	return b.String()
}

func containsExt(exts []string, ext string) bool {
	for _, e := range exts {
		if e == ext {
			return true
		}
	}
	return false
}

func compact(s string, maxLen int) string {
	c := strings.Join(strings.Fields(s), " ")
	if len(c) <= maxLen {
		return c
	}
	return c[:maxLen-1] + "…"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
