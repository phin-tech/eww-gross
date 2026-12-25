# 🤢 eww-gross

**Reusable polyglot code-hygiene scanner & daily health aggregator (zero-dependency Go binary).**

**[Live Sample Reports &rarr;](https://docs.phin.tech/eww-gross/)** · **[Companion: `hot-potato` &rarr;](https://docs.phin.tech/hot-potato/)**

Companion to [hot-potato](https://github.com/phin-tech/hot-potato):
- **`hot-potato`** finds *where* refactoring pays off (Complexity × Temporal Velocity × Coverage).
- **`eww-gross`** catches code smells & hygiene issues across repos: **swallowed errors**, **copy-paste clones**, **debug leftovers**, plus auto-detected ecosystem linters (`ruff`, `ty`, `vulture`, `deptry`, `bandit`, `pip-audit`, `knip`, `go vet`, `govulncheck`, `cargo-machete`, and `hot-potato`).

## Built-in Zero-Dependency Checks
- **Swallowed Errors:** Python (`except: pass`, `except ...: ...`, bare `except:`), JS/TS (`catch {}`), Go (`if err != nil {}`), Rust (`Err(_) => {}`), and Elixir (`rescue _ -> :ok|nil`). Suppress intentional cleanup catches with `# noqa`, `// eww-ignore`, or `// swallowed-ok`.
- **Copy-Paste Clones:** Cross-file normalized multi-line duplicate block detector (default `>= 10` lines).
- **Debug Leftovers:** `breakpoint()`, `pdb.set_trace()`, `debugger`, `dbg!()`, `IO.inspect()`.
- **Static Test Smells:** disabled/focused tests (`it.skip`, `it.only`, `@pytest.mark.skip`, `t.Skip`, `#[ignore]`, `@tag :skip`), hardcoded sleeps in tests (`time.sleep`, `setTimeout`, `Process.sleep`), and trivial always-true assertions (`assert True`, `expect(true).toBe(true)`). Suppress intentional uses with `// eww-ignore` or `# noqa`.

## Quickstart

```bash
# Install locally
go install github.com/phin-tech/eww-gross/cmd/eww-gross@latest

# Scan current repo (built-ins + any installed ecosystem linters)
eww-gross scan

# Run only zero-dep built-in scans as JSON, Markdown, or self-contained HTML
eww-gross --builtin-only --format json
eww-gross --format md --output hygiene.md --html eww-gross-report.html --json eww-gross-report.json
```

## GitHub Action

```yaml
- uses: phin-tech/eww-gross@main
  with:
    issue: "true"
```
