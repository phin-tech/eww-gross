---
name: eww-gross
description: Run static code hygiene checks (swallowed errors, copy-paste clones, debug leftovers, static test smells, and auto-detected ecosystem linters) across Go, Python, TypeScript/JS, Rust, and Elixir, and report missed static smells upstream.
---

Use `eww-gross` for single-snapshot static hygiene — keeping it separate from `hot-potato` (temporal git hotspots) and `deep-state` (call-chain external state).

## 1. Run a Scan

Prefer JSON for triage and HTML for shareable reports:
```bash
# Built-in zero-dependency checks + auto-detected ecosystem linters
eww-gross -format json -output eww-gross.json -html eww-gross.html

# Fast built-in checks only (swallowed errors, clones, debug leftovers, test smells)
eww-gross -builtin-only -format json -output eww-gross.json
```

## 2. Triage Findings

Inspect findings by check:
```bash
jq '.checks[] | select(.count > 0) | {id, count, sample: .findings[:5]}' eww-gross.json
```

Fix in priority order:
1. **`swallowed-errors`** — broad/empty `except Exception: pass`, `catch {}`, or ignored errors that hide real failures. Narrow the exception type and log, propagate, or handle explicitly.
2. **`test-smells`** — skipped/focused tests (`.skip`/`.only`/`@pytest.mark.skip`), hardcoded `sleep` calls, and tautology assertions (`assert True`, `expect(true).toBe(true)`). Remove or replace with deterministic waits/real assertions.
3. **`clones`** — duplicated logic blocks across files. Extract shared helpers when two copies represent the same concept (leave intentional independent copies alone).
4. **`debug-leftovers`** — stray `console.log`, `pdb.set_trace`, `dbg!`, `IO.inspect`, `fmt.Println` debugging statements.

## 3. Open Upstream Issues for Missed Static Smells or False Positives

When you spot a language-specific swallowed error pattern, static test smell, or false positive that `eww-gross` missed, open a concise sanitized issue on `phin-tech/eww-gross`:
```bash
gh issue create --repo phin-tech/eww-gross \
  --title "<missed-smell|false-positive>: <short description>" \
  --body "Language: <lang>\nCheck: <swallowed-errors|test-smells|clones|debug-leftovers>\nMinimal repro snippet + expected vs actual."
```

## 4. Verification

Re-run `eww-gross -builtin-only` and the repo's test suite. Done when targeted findings are resolved and tests remain green.
