package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestScopeResolveJSONViaCLI(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.go"), []byte("package app\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "--format", "json", "scope", "resolve", "--scope", "app.go#L1-L2", "--head", "WORKTREE"})
	if err := app.Execute(); err != nil {
		t.Fatalf("execute failed: %v\nstderr=%s", err, errOut.String())
	}
	got := out.String()
	for _, want := range []string{`"version": 1`, `"path": "app.go"`, `"startLine": 1`, `"endLine": 2`, `"hash": "sha256:`} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
}

func TestUnsupportedFormatErrors(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app.go"), []byte("package app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "--format", "xml", "scope", "resolve", "--scope", "app.go#L1-L1", "--head", "WORKTREE"})
	err := app.Execute()
	if err == nil {
		t.Fatal("expected unsupported format error")
	}
	if !strings.Contains(errOut.String(), `unsupported --format "xml"`) {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestIgnoreAddReasonPrintsIgnoreRecord(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "main.go")
	git(t, dir, "commit", "-m", "initial")

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "ignore", "add", "--pattern", "generated/**", "--reason", "generated from schema", "--attach", "print"})
	if err := app.Execute(); err != nil {
		t.Fatalf("execute failed: %v\nstderr=%s", err, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"ignored generated/**",
		"Vouch-Type: ignore",
		"Vouch-Ignored-Scope: generated/**",
		"Vouch-Reason: generated from schema",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
	ignoreFile, err := os.ReadFile(filepath.Join(dir, ".vouchignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ignoreFile), "generated/**") {
		t.Fatalf(".vouchignore = %q", ignoreFile)
	}
}

func TestScopeResolveUsesGitIgnoreRecords(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.MkdirAll(filepath.Join(dir, "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "generated", "model.go"), []byte("package generated\nfunc Model() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "generated/model.go")
	git(t, dir, "commit", "-m", "initial")
	ignoreMessage := strings.Join([]string{
		"vouch record: ignore",
		"",
		"Vouch-Record: v1",
		"Vouch-Type: ignore",
		"Vouch-Head: HEAD",
		"Vouch-Ignored-Scope: generated/**",
		"",
	}, "\n")
	messagePath := filepath.Join(dir, "ignore-message.txt")
	if err := os.WriteFile(messagePath, []byte(ignoreMessage), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "commit", "--allow-empty", "-F", messagePath)

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "--format", "json", "scope", "resolve", "--scope", "generated/model.go#L1-L2"})
	if err := app.Execute(); err != nil {
		t.Fatalf("execute failed: %v\nstderr=%s", err, errOut.String())
	}
	got := out.String()
	if !strings.Contains(got, `"path": "generated/model.go"`) || !strings.Contains(got, `"ignored": true`) {
		t.Fatalf("scope did not include Git ignore state:\n%s", got)
	}
}

func TestDirectRecordRejectsIgnoredScope(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.MkdirAll(filepath.Join(dir, "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "generated", "model.go"), []byte("package generated\nfunc Model() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".vouchignore"), []byte("generated/**\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "initial")

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "record", "review", "--scope", "generated/model.go#L1-L2", "--attach", "print"})
	err := app.Execute()
	if err == nil {
		t.Fatal("expected ignored scope error")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "is ignored") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestReportNoFailPreservesJSONOnPolicyFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "main.go")
	git(t, dir, "commit", "-m", "initial")

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "--format", "json", "report", "--no-fail"})
	if err := app.Execute(); err != nil {
		t.Fatalf("execute failed: %v\nstderr=%s", err, errOut.String())
	}
	got := out.String()
	for _, want := range []string{`"result": "fail"`, `"unknown": 2`, `"scopes"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
	if errOut.Len() != 0 {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestReportFailsByDefaultOnPolicyFailure(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "main.go")
	git(t, dir, "commit", "-m", "initial")

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "--format", "porcelain", "report"})
	err := app.Execute()
	if err == nil {
		t.Fatal("expected policy failure")
	}
	if !strings.Contains(out.String(), "vouch.result fail") {
		t.Fatalf("stdout = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "policy defaults failed") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestRecordCreateCanonicalizesSymbolicHead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc Run() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "main.go")
	git(t, dir, "commit", "-m", "initial")
	head := strings.TrimSpace(gitOutput(t, dir, "rev-parse", "HEAD"))
	payloadPath := filepath.Join(dir, "record.json")
	payload := `{
  "type": "endorsement",
  "human": "Ada Lovelace <ada@example.com>",
  "agent": "codex:gpt-5",
  "head": "HEAD",
  "endorsedScopes": [
    {
      "path": "main.go",
      "startLine": 1,
      "endLine": 1,
      "hash": "sha256:test"
    }
  ]
}
`
	if err := os.WriteFile(payloadPath, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "record", "create", "--from-json", payloadPath, "--attach", "print"})
	if err := app.Execute(); err != nil {
		t.Fatalf("execute failed: %v\nstderr=%s", err, errOut.String())
	}
	got := out.String()
	if !strings.Contains(got, "Vouch-Head: "+head) {
		t.Fatalf("record did not use concrete head %s:\n%s", head, got)
	}
	if strings.Contains(got, "Vouch-Head: HEAD") {
		t.Fatalf("record still contains symbolic head:\n%s", got)
	}
}

func TestRecordCreateRejectsIgnoredScope(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	if err := os.MkdirAll(filepath.Join(dir, "generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "generated", "model.go"), []byte("package generated\nfunc Model() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".vouchignore"), []byte("generated/**\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "initial")
	payloadPath := filepath.Join(dir, "record.json")
	payload := `{
  "type": "endorsement",
  "human": "Ada Lovelace <ada@example.com>",
  "agent": "codex:gpt-5",
  "head": "HEAD",
  "endorsedScopes": [
    {
      "path": "generated/model.go",
      "startLine": 1,
      "endLine": 2,
      "hash": "sha256:test"
    }
  ]
}
`
	if err := os.WriteFile(payloadPath, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errOut bytes.Buffer
	app := New(bytes.NewReader(nil), &out, &errOut)
	app.root.SetArgs([]string{"--repo", dir, "record", "create", "--from-json", payloadPath, "--attach", "print"})
	err := app.Execute()
	if err == nil {
		t.Fatal("expected ignored scope error")
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q", out.String())
	}
	if !strings.Contains(errOut.String(), "is ignored") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}
