package scripts_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

var repoRoot = func() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("cannot locate test file")
	}
	return filepath.Dir(filepath.Dir(file))
}()

func TestReviewRecordPayloadSkipsIgnoredScopesAndRequiresExplicitEndorsement(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	scopesPath := filepath.Join(tmp, "scopes.json")
	outPath := filepath.Join(tmp, "record.json")
	writeJSON(t, scopesPath, map[string]any{
		"version": 1,
		"base":    "base-sha",
		"head":    "head-sha",
		"scopes": []any{
			scope("internal/payment/webhook.go", 10, 20, scopeOptions{Policies: []string{"tier-1-payment"}}),
			scope("internal/generated/schema.go", 1, 8, scopeOptions{Ignored: true}),
		},
	})

	result := runScript(t, "skills/vouch-review-session/scripts/build_review_record.go",
		"--scopes", scopesPath,
		"--out", outPath,
		"--human", "Ada Lovelace <ada@example.com>",
		"--agent", "codex:gpt-5",
		"--endorsed-scope", "internal/payment/webhook.go#L10-L20",
	)

	var summary map[string]any
	mustUnmarshal(t, result.stdout, &summary)
	if !reflect.DeepEqual(summary, map[string]any{"payload": outPath, "reviewedScopes": float64(1), "endorsedScopes": float64(1)}) {
		t.Fatalf("summary = %#v", summary)
	}
	var payload struct {
		Type           string        `json:"type"`
		Human          string        `json:"human"`
		Agent          string        `json:"agent"`
		Base           string        `json:"base"`
		Head           string        `json:"head"`
		ReviewedScopes []recordScope `json:"reviewedScopes"`
		EndorsedScopes []recordScope `json:"endorsedScopes"`
	}
	readJSON(t, outPath, &payload)
	if payload.Type != "review" || payload.Human != "Ada Lovelace <ada@example.com>" || payload.Agent != "codex:gpt-5" || payload.Base != "base-sha" || payload.Head != "head-sha" {
		t.Fatalf("payload header = %#v", payload)
	}
	if len(payload.ReviewedScopes) != 1 || payload.ReviewedScopes[0].Path != "internal/payment/webhook.go" {
		t.Fatalf("reviewed scopes = %#v", payload.ReviewedScopes)
	}
	if !reflect.DeepEqual(payload.EndorsedScopes, payload.ReviewedScopes) {
		t.Fatalf("endorsed scopes = %#v, reviewed = %#v", payload.EndorsedScopes, payload.ReviewedScopes)
	}
}

func TestReviewRecordRejectsUnresolvedOrIgnoredEndorsement(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	scopesPath := filepath.Join(tmp, "scopes.json")
	outPath := filepath.Join(tmp, "record.json")
	writeJSON(t, scopesPath, map[string]any{
		"version": 1,
		"head":    "head-sha",
		"scopes":  []any{scope("internal/generated/schema.go", 1, 8, scopeOptions{Ignored: true})},
	})

	result := runScriptNoCheck(t, "skills/vouch-review-session/scripts/build_review_record.go",
		"--scopes", scopesPath,
		"--out", outPath,
		"--human", "Ada Lovelace <ada@example.com>",
		"--agent", "codex:gpt-5",
		"--endorsed-scope", "internal/generated/schema.go#L1-L8",
	)

	if result.code == 0 {
		t.Fatal("expected nonzero exit")
	}
	if !strings.Contains(result.stderr, "endorsed scope was not resolved or is ignored") {
		t.Fatalf("stderr = %q", result.stderr)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("output file exists or stat failed unexpectedly: %v", err)
	}
}

func TestLearningPacketSelectsUnknownAndReviewedScopesOnly(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	reportPath := filepath.Join(tmp, "report.json")
	outDir := filepath.Join(tmp, "packet")
	writeJSON(t, reportPath, learningReport())

	result := runScript(t, "skills/vouch-learning-roadmap/scripts/build_learning_packet.go",
		"--report", reportPath,
		"--out", outDir,
		"--person", "Grace Hopper <grace@example.com>",
		"--title", "Payment Learning Roadmap",
	)

	var summary map[string]any
	mustUnmarshal(t, result.stdout, &summary)
	if !reflect.DeepEqual(summary, map[string]any{"packet": outDir, "nodes": float64(2)}) {
		t.Fatalf("summary = %#v", summary)
	}
	var plan struct {
		Kind   string `json:"kind"`
		Person string `json:"person"`
		Head   string `json:"head"`
		Nodes  []struct {
			State  string `json:"state"`
			Source struct {
				Path string `json:"path"`
			} `json:"source"`
		} `json:"nodes"`
	}
	readJSON(t, filepath.Join(outDir, "plan.json"), &plan)
	if plan.Kind != "vouch.learning_packet" || plan.Person != "Grace Hopper <grace@example.com>" || plan.Head != "head-sha" {
		t.Fatalf("plan header = %#v", plan)
	}
	if got := []string{plan.Nodes[0].State, plan.Nodes[1].State}; !reflect.DeepEqual(got, []string{"unknown/unreviewed", "reviewed"}) {
		t.Fatalf("states = %#v", got)
	}
	if plan.Nodes[0].Source.Path != "internal/payment/webhook.go" {
		t.Fatalf("first source path = %q", plan.Nodes[0].Source.Path)
	}
	if _, err := os.Stat(filepath.Join(outDir, "SKILL.md")); err != nil {
		t.Fatalf("packet SKILL.md missing: %v", err)
	}
	references, err := filepath.Glob(filepath.Join(outDir, "references", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(references) != 2 {
		t.Fatalf("references = %#v", references)
	}
	skill, err := os.ReadFile(filepath.Join(outDir, "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(skill), "Target person: Grace Hopper <grace@example.com>") {
		t.Fatalf("packet SKILL.md = %s", skill)
	}
}

func TestTransferPlanSelectsSourceEndorsedTargetGaps(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	sourceReport := filepath.Join(tmp, "source.json")
	targetReport := filepath.Join(tmp, "target.json")
	outPath := filepath.Join(tmp, "transfer.json")
	writeJSON(t, sourceReport, transferReport("Ada Lovelace <ada@example.com>", true))
	writeJSON(t, targetReport, transferReport("Grace Hopper <grace@example.com>", false))

	result := runScript(t, "skills/vouch-transfer-roadmap/scripts/build_transfer_plan.go",
		"--source-report", sourceReport,
		"--target-report", targetReport,
		"--source", "Ada Lovelace <ada@example.com>",
		"--target", "Grace Hopper <grace@example.com>",
		"--out", outPath,
		"--format", "json",
	)

	var summary map[string]any
	mustUnmarshal(t, result.stdout, &summary)
	if !reflect.DeepEqual(summary, map[string]any{"plan": outPath, "nodes": float64(2)}) {
		t.Fatalf("summary = %#v", summary)
	}
	var plan struct {
		Kind  string `json:"kind"`
		Head  string `json:"head"`
		Nodes []struct {
			Scope       string `json:"scope"`
			TargetState string `json:"targetState"`
		} `json:"nodes"`
	}
	readJSON(t, outPath, &plan)
	if plan.Kind != "vouch.transfer_plan" || plan.Head != "head-sha" {
		t.Fatalf("plan header = %#v", plan)
	}
	if got := []string{plan.Nodes[0].Scope, plan.Nodes[1].Scope}; !reflect.DeepEqual(got, []string{"internal/payment/webhook.go#L10-L20", "internal/payment/retry.go#L5-L9"}) {
		t.Fatalf("scopes = %#v", got)
	}
	if got := []string{plan.Nodes[0].TargetState, plan.Nodes[1].TargetState}; !reflect.DeepEqual(got, []string{"unknown/unreviewed", "reviewed"}) {
		t.Fatalf("target states = %#v", got)
	}
}

func TestTransferPlanRejectsMismatchedHeads(t *testing.T) {
	t.Parallel()
	tmp := t.TempDir()
	sourceReport := filepath.Join(tmp, "source.json")
	targetReport := filepath.Join(tmp, "target.json")
	outPath := filepath.Join(tmp, "transfer.json")
	source := transferReport("Ada Lovelace <ada@example.com>", true)
	target := transferReport("Grace Hopper <grace@example.com>", false)
	target["head"] = "other-head"
	writeJSON(t, sourceReport, source)
	writeJSON(t, targetReport, target)

	result := runScriptNoCheck(t, "skills/vouch-transfer-roadmap/scripts/build_transfer_plan.go",
		"--source-report", sourceReport,
		"--target-report", targetReport,
		"--out", outPath,
	)

	if result.code == 0 {
		t.Fatal("expected nonzero exit")
	}
	if !strings.Contains(result.stderr, "source and target reports must use the same head") {
		t.Fatalf("stderr = %q", result.stderr)
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("output file exists or stat failed unexpectedly: %v", err)
	}
}

type scriptResult struct {
	stdout string
	stderr string
	code   int
}

func runScript(t *testing.T, script string, args ...string) scriptResult {
	t.Helper()
	result := runScriptNoCheck(t, script, args...)
	if result.code != 0 {
		t.Fatalf("%s failed with %d\nstdout=%s\nstderr=%s", script, result.code, result.stdout, result.stderr)
	}
	return result
}

func runScriptNoCheck(t *testing.T, script string, args ...string) scriptResult {
	t.Helper()
	cmdArgs := append([]string{"run", filepath.Join(repoRoot, script)}, args...)
	cmd := exec.Command("go", cmdArgs...)
	cmd.Dir = repoRoot
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	code := 0
	if err != nil {
		code = 1
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		}
	}
	return scriptResult{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func writeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	mustUnmarshal(t, string(data), value)
}

func mustUnmarshal(t *testing.T, data string, value any) {
	t.Helper()
	if err := json.Unmarshal([]byte(data), value); err != nil {
		t.Fatalf("unmarshal JSON: %v\n%s", err, data)
	}
}

type recordScope struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Hash      string `json:"hash"`
}

type scopeOptions struct {
	State     string
	Ignored   bool
	Policies  []string
	Reviewers []string
	Endorsers []string
}

func scope(path string, start, end int, opts scopeOptions) map[string]any {
	state := opts.State
	if state == "" {
		state = "unknown/unreviewed"
	}
	return map[string]any{
		"path":      path,
		"startLine": start,
		"endLine":   end,
		"hash":      fmtHash(path, start, end),
		"state":     state,
		"ignored":   opts.Ignored,
		"policies":  opts.Policies,
		"reviewers": opts.Reviewers,
		"endorsers": opts.Endorsers,
	}
}

func fmtHash(path string, start, end int) string {
	return "sha256:" + path + ":" + strconv.Itoa(start) + ":" + strconv.Itoa(end)
}

func learningReport() map[string]any {
	return map[string]any{
		"version": 1,
		"head":    "head-sha",
		"policy":  "tier-1-payment",
		"scope":   "internal/payment/**",
		"meta":    map[string]any{"person": "Grace Hopper <grace@example.com>"},
		"scopes": []any{
			scope("internal/payment/retry.go", 5, 9, scopeOptions{State: "reviewed", Reviewers: []string{"Grace Hopper <grace@example.com>"}}),
			scope("internal/payment/webhook.go", 10, 20, scopeOptions{State: "unknown/unreviewed", Policies: []string{"tier-1-payment"}}),
			scope("internal/payment/known.go", 1, 3, scopeOptions{State: "endorsed", Endorsers: []string{"Grace Hopper <grace@example.com>"}}),
			scope("internal/generated/schema.go", 1, 8, scopeOptions{State: "ignored", Ignored: true}),
		},
	}
}

func transferReport(person string, source bool) map[string]any {
	var endorsed []string
	if source {
		endorsed = []string{person}
	}
	return map[string]any{
		"version": 1,
		"head":    "head-sha",
		"policy":  "tier-1-payment",
		"scope":   "internal/payment/**",
		"meta":    map[string]any{"person": person},
		"scopes": []any{
			scope("internal/payment/webhook.go", 10, 20, scopeOptions{State: choose(source, "endorsed", "unknown/unreviewed"), Policies: []string{"tier-1-payment"}, Endorsers: endorsed}),
			scope("internal/payment/retry.go", 5, 9, scopeOptions{State: choose(source, "endorsed", "reviewed"), Policies: []string{"tier-1-payment"}, Reviewers: chooseSlice(source, nil, []string{person}), Endorsers: endorsed}),
			scope("internal/payment/known.go", 1, 3, scopeOptions{State: "endorsed", Policies: []string{"tier-1-payment"}, Endorsers: []string{person}}),
			scope("internal/generated/schema.go", 1, 8, scopeOptions{State: "ignored", Ignored: true}),
		},
	}
}

func choose(condition bool, a, b string) string {
	if condition {
		return a
	}
	return b
}

func chooseSlice(condition bool, a, b []string) []string {
	if condition {
		return a
	}
	return b
}
