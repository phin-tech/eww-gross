package checks

import (
	"testing"
)

func TestSwallowedErrorsAcrossLanguages(t *testing.T) {
	files := []SourceFile{
		{
			Rel: "app.py",
			Ext: ".py",
			Raw: "def f():\n    try:\n        work()\n    except Exception:\n        pass\n    try:\n        work2()\n    except:\n        x = 1\n",
		},
		{
			Rel: "ui.js",
			Ext: ".js",
			Raw: "function load() { try { go(); } catch (e) { /* empty */ } }\n",
		},
		{
			Rel: "svc.go",
			Ext: ".go",
			Raw: "package main\nfunc run() { if err := do(); err != nil {\n} }\n",
		},
		{
			Rel: "lib.rs",
			Ext: ".rs",
			Raw: "fn run(r: Result<(), ()>) { match r { Ok(()) => {}, Err(_) => {} } }\n",
		},
		{
			Rel: "doc.ex",
			Ext: ".ex",
			Raw: "def run do\n  try do\n    work()\n  rescue\n    _ -> :ok\n  end\nend\n",
		},
	}
	for i := range files {
		files[i].Lines = splitLines(files[i].Raw)
	}

	res := RunSwallowedErrors(files)
	if res.Count != 6 {
		t.Fatalf("expected 6 swallowed errors across 5 languages, got %d: %+v", res.Count, res.Findings)
	}
}

func TestCloneScanDetectsDuplicates(t *testing.T) {
	block := `
    header = payload.get("header")
    if not header:
        raise ValueError("missing header")
    sig = compute_hmac(header, payload["body"])
    if not verify_sig(sig, header["token"]):
        raise PermissionError("bad signature")
    audit_log(header["actor"], payload["id"])
    record_metric("verified", 1)
    return True
`
	files := []SourceFile{
		{Rel: "a.py", Ext: ".py", Raw: "def a(payload):\n" + block, Lines: splitLines("def a(payload):\n" + block)},
		{Rel: "b.py", Ext: ".py", Raw: "def b(payload):\n" + block, Lines: splitLines("def b(payload):\n" + block)},
	}
	res := RunCloneScan(files, 6)
	if res.Count != 1 {
		t.Fatalf("expected 1 clone pair, got %d", res.Count)
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}
