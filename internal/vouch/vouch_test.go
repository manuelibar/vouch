package vouch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveExplicitScopeHashesAndPolicies(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "internal/payment/webhook.go"), "package payment\n\nfunc webhook() {}\n")
	ctx := context.Background()
	ws, err := OpenWorkspace(ctx, dir, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Policies = []Policy{{
		Name:       "tier-1-payment",
		Paths:      []string{"internal/payment/**"},
		Thresholds: cfg.Defaults,
	}}
	result, err := ResolveScopes(ctx, ws, cfg, IgnoreRules{}, ResolveOptions{
		Scope: "internal/payment/webhook.go#L1-L3",
		Head:  "WORKTREE",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Scopes) != 1 {
		t.Fatalf("got %d scopes, want 1", len(result.Scopes))
	}
	scope := result.Scopes[0]
	if scope.Hash == "" || !strings.HasPrefix(scope.Hash, "sha256:") {
		t.Fatalf("hash was not populated: %q", scope.Hash)
	}
	if len(scope.Policies) != 1 || scope.Policies[0] != "tier-1-payment" {
		t.Fatalf("policies = %#v", scope.Policies)
	}
}

func TestResolveDefaultDiffErrorsWhenBaseIsMissing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	cfg := DefaultConfig()
	cfg.DefaultBase = "missing-base"
	_, err := ResolveScopes(ctx, ws, cfg, IgnoreRules{}, ResolveOptions{})
	if err == nil {
		t.Fatal("expected missing default base to fail")
	}
	if !strings.Contains(err.Error(), "git diff missing-base..HEAD") {
		t.Fatalf("error = %v", err)
	}
}

func TestResolveDiffRespectsPathAndLineFilters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc a() {}\nfunc b() {}\n")
	writeFile(t, filepath.Join(ws.Root, "other.go"), "package main\nfunc other() {}\n")
	git(t, ws.Root, "add", ".")
	git(t, ws.Root, "commit", "-m", "initial")
	base := ws.Head(ctx)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc a() {}\nfunc renamed() {}\n")
	writeFile(t, filepath.Join(ws.Root, "other.go"), "package main\nfunc changed() {}\n")
	git(t, ws.Root, "add", ".")
	git(t, ws.Root, "commit", "-m", "change files")

	result, err := ResolveScopes(ctx, ws, DefaultConfig(), IgnoreRules{}, ResolveOptions{
		Base:  base,
		Head:  "HEAD",
		Path:  "main.go",
		Lines: "3:3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Selector.Kind != "diff" {
		t.Fatalf("selector = %#v", result.Selector)
	}
	if len(result.Scopes) != 1 {
		t.Fatalf("scopes = %#v", result.Scopes)
	}
	if result.Scopes[0].Path != "main.go" || result.Scopes[0].StartLine != 3 || result.Scopes[0].EndLine != 3 {
		t.Fatalf("scope = %#v", result.Scopes[0])
	}

	result, err = ResolveScopes(ctx, ws, DefaultConfig(), IgnoreRules{}, ResolveOptions{
		Base:  base,
		Head:  "HEAD",
		Path:  "main.go",
		Lines: "2:2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Scopes) != 0 {
		t.Fatalf("expected filtered diff to be empty, got %#v", result.Scopes)
	}
}

func TestInitWorkspaceInstallsManagedHookAndPreservesCustomHook(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	result, err := InitWorkspace(ctx, ws, InitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(result.Actions, "installed VOUCH commit-msg hook") {
		t.Fatalf("actions = %#v", result.Actions)
	}
	hookPath := filepath.Join(ws.GitDir, "hooks", "commit-msg")
	hook := readFile(t, hookPath)
	if !strings.Contains(hook, hookBegin) || !strings.Contains(hook, "vouch record invalidation --staged --commit-msg") {
		t.Fatalf("managed hook missing expected block:\n%s", hook)
	}
	writeFile(t, hookPath, "#!/bin/sh\necho custom\n")
	result, err = InitWorkspace(ctx, ws, InitOptions{Repair: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Warnings) != 1 || !strings.Contains(result.Warnings[0], "existing non-managed commit-msg hook left unchanged") {
		t.Fatalf("warnings = %#v", result.Warnings)
	}
	if got := readFile(t, hookPath); !strings.Contains(got, "echo custom") || strings.Contains(got, hookBegin) {
		t.Fatalf("custom hook was overwritten:\n%s", got)
	}
}

func TestValidateWorkspaceReportsMissingConfig(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	issues := ValidateWorkspace(ctx, ws, DefaultConfig())
	if !contains(issues, ".vouch.yaml is missing") {
		t.Fatalf("issues = %#v", issues)
	}
}

func TestBuildReportAppliesGitTrailerRecords(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc a() {}\nfunc b() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	lines, err := ws.ReadFile(ctx, "HEAD", "main.go")
	if err != nil {
		t.Fatal(err)
	}
	hash12, err := HashLines(lines, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	hash1, err := HashLines(lines, 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	review, err := RenderRecord(RecordPayload{
		Type:           RecordReview,
		Human:          "Ada Lovelace <ada@example.com>",
		Agent:          "none",
		Head:           ws.Head(ctx),
		ReviewedScopes: []SourceScope{{Path: "main.go", StartLine: 1, EndLine: 2, Hash: hash12}},
		Session:        "test-review",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachRecord(ctx, ws, AttachEmptyCommit, review); err != nil {
		t.Fatal(err)
	}
	endorsement, err := RenderRecord(RecordPayload{
		Type:           RecordEndorsement,
		Human:          "Ada Lovelace <ada@example.com>",
		Agent:          "none",
		Head:           ws.Head(ctx),
		EndorsedScopes: []SourceScope{{Path: "main.go", StartLine: 1, EndLine: 1, Hash: hash1}},
		Session:        "test-endorsement",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachRecord(ctx, ws, AttachEmptyCommit, endorsement); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultConfig()
	cfg.Defaults = Thresholds{MinReviewed: 0, MinEndorsed: 0, MaxUnknown: 1, MinEndorsers: 1}
	report, err := BuildReport(ctx, ws, cfg, IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 1 || report.Coverage.Reviewed != 1 || report.Coverage.Unknown != 1 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.People) != 1 || report.People[0].Person != "Ada Lovelace <ada@example.com>" {
		t.Fatalf("people = %#v", report.People)
	}
	if len(report.Scopes) != 3 {
		t.Fatalf("scopes = %#v", report.Scopes)
	}
	if report.Scopes[0].State != "endorsed" || report.Scopes[0].StartLine != 1 || report.Scopes[0].EndLine != 1 {
		t.Fatalf("first scope = %#v", report.Scopes[0])
	}
	if len(report.Scopes[0].Endorsers) != 1 || report.Scopes[0].Endorsers[0] != "Ada Lovelace <ada@example.com>" {
		t.Fatalf("endorsers = %#v", report.Scopes[0].Endorsers)
	}
	if report.Scopes[1].State != "reviewed" || report.Scopes[1].StartLine != 2 || report.Scopes[1].EndLine != 2 {
		t.Fatalf("second scope = %#v", report.Scopes[1])
	}
	if report.Scopes[2].State != "unknown/unreviewed" || report.Scopes[2].StartLine != 3 || report.Scopes[2].EndLine != 3 {
		t.Fatalf("third scope = %#v", report.Scopes[2])
	}
}

func TestWithdrawalDowngradesEndorsementButDoesNotCreateReview(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc endorsed() {}\nfunc unknown() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)
	withdrawScope(t, ctx, ws, "main.go", 2, 3)

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{Person: "Ada Lovelace <ada@example.com>"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Reviewed != 1 || report.Coverage.Endorsed != 0 || report.Coverage.Unknown != 2 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	for _, scope := range report.Scopes {
		if scope.Path == "main.go" && scope.StartLine == 2 && scope.EndLine == 2 && scope.State != "reviewed" {
			t.Fatalf("withdrawn endorsement should be reviewed: %#v", scope)
		}
		if scope.Path == "main.go" && scope.StartLine <= 3 && scope.EndLine >= 3 && scope.State != "unknown/unreviewed" {
			t.Fatalf("withdrawal should not create review state: %#v", scope)
		}
	}
}

func TestReportRebindsUniqueLineMove(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\nfunc other() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc other() {}\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "move tracked line")

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 1 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.StaleRecords) != 0 {
		t.Fatalf("stale records = %#v", report.StaleRecords)
	}
	found := false
	for _, scope := range report.Scopes {
		if scope.Path == "main.go" && scope.StartLine == 3 && scope.EndLine == 3 && scope.State == "endorsed" {
			found = true
		}
	}
	if !found {
		t.Fatalf("moved endorsement not found in scopes: %#v", report.Scopes)
	}
}

func TestReportRebindsUniqueFileRename(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)

	git(t, ws.Root, "mv", "main.go", "renamed.go")
	git(t, ws.Root, "commit", "-m", "rename file")

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 1 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.StaleRecords) != 0 {
		t.Fatalf("stale records = %#v", report.StaleRecords)
	}
	if report.Scopes[1].Path != "renamed.go" || report.Scopes[1].State != "endorsed" {
		t.Fatalf("scopes = %#v", report.Scopes)
	}
}

func TestReportDoesNotCopyEndorsementToDuplicateBlock(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "copy tracked line")

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 1 || report.Coverage.Unknown != 2 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.StaleRecords) != 0 {
		t.Fatalf("stale records = %#v", report.StaleRecords)
	}
}

func TestReportLeavesAmbiguousRebindingStale(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\nfunc other() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc other() {}\nfunc tracked() {}\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "ambiguous move")

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 0 || report.Coverage.Unknown != 4 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.StaleRecords) != 1 {
		t.Fatalf("stale records = %#v", report.StaleRecords)
	}
	if report.StaleRecords[0].Reason != "recorded content has multiple exact current matches" {
		t.Fatalf("stale reason = %#v", report.StaleRecords[0])
	}
}

func TestReportMarksSymbolicHistoricalHeadStale(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	lines, err := ws.ReadFile(ctx, "HEAD", "main.go")
	if err != nil {
		t.Fatal(err)
	}
	hash, err := HashLines(lines, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	messagePath := filepath.Join(ws.Root, "legacy-vouch-message.txt")
	writeFile(t, messagePath, strings.Join([]string{
		"vouch record: legacy endorsement",
		"",
		"Vouch-Record: v1",
		"Vouch-Type: endorsement",
		"Vouch-Human: Ada Lovelace <ada@example.com>",
		"Vouch-Agent: none",
		"Vouch-Head: HEAD",
		"Vouch-Endorsed-Scope: main.go#L2-L2 " + hash,
		"",
	}, "\n"))
	git(t, ws.Root, "commit", "--allow-empty", "-F", messagePath)

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{Person: "Ada Lovelace <ada@example.com>"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 0 || report.Coverage.Unknown != 2 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	if len(report.StaleRecords) != 1 {
		t.Fatalf("stale records = %#v", report.StaleRecords)
	}
	if !strings.Contains(report.StaleRecords[0].Reason, "not a concrete revision") {
		t.Fatalf("stale reason = %#v", report.StaleRecords[0])
	}
}

func TestReportAppliesGitIgnoreRecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "generated", "model.go"), "package generated\nfunc Model() {}\n")
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc Run() {}\n")
	git(t, ws.Root, "add", ".")
	git(t, ws.Root, "commit", "-m", "initial")
	message, err := RenderRecord(RecordPayload{
		Type:          RecordIgnore,
		Head:          ws.Head(ctx),
		IgnoredScopes: []string{"generated/**"},
		Reason:        "generated from schema",
		Session:       "test-ignore",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachRecord(ctx, ws, AttachEmptyCommit, message); err != nil {
		t.Fatal(err)
	}

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Ignored != 2 || report.Coverage.Unknown != 2 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	patterns, err := CurrentIgnorePatterns(ctx, ws, IgnoreRules{})
	if err != nil {
		t.Fatal(err)
	}
	if !contains(patterns, "generated/**") {
		t.Fatalf("patterns = %#v", patterns)
	}
}

func TestIgnoreRecordRequiresIgnoredScopes(t *testing.T) {
	t.Parallel()
	_, err := RenderRecord(RecordPayload{
		Type:    RecordIgnore,
		Head:    "HEAD",
		Reason:  "missing scope",
		Session: "test-ignore",
	})
	if err == nil {
		t.Fatal("expected ignore record without scopes to fail")
	}
	if !strings.Contains(err.Error(), "ignoredScopes") {
		t.Fatalf("error = %v", err)
	}
}

func TestRecordPayloadValidationRejectsInvalidPayloadShapes(t *testing.T) {
	t.Parallel()
	scopeA := SourceScope{Path: "main.go", StartLine: 1, EndLine: 2, Hash: "sha256:a"}
	scopeB := SourceScope{Path: "main.go", StartLine: 2, EndLine: 2, Hash: "sha256:b"}
	scopeOutside := SourceScope{Path: "main.go", StartLine: 3, EndLine: 3, Hash: "sha256:c"}
	tests := []struct {
		name    string
		payload RecordPayload
		want    string
	}{
		{
			name: "review requires reviewed scopes",
			payload: RecordPayload{
				Type:  RecordReview,
				Human: "Ada Lovelace <ada@example.com>",
				Agent: "none",
				Head:  "HEAD",
			},
			want: "reviewedScopes",
		},
		{
			name: "review endorsed scope must be covered by reviewed scopes",
			payload: RecordPayload{
				Type:           RecordReview,
				Human:          "Ada Lovelace <ada@example.com>",
				Agent:          "none",
				Head:           "HEAD",
				ReviewedScopes: []SourceScope{scopeA},
				EndorsedScopes: []SourceScope{scopeOutside},
			},
			want: "must be contained in reviewedScopes",
		},
		{
			name: "endorsement may not include reviewed scopes",
			payload: RecordPayload{
				Type:           RecordEndorsement,
				Human:          "Ada Lovelace <ada@example.com>",
				Agent:          "none",
				Head:           "HEAD",
				ReviewedScopes: []SourceScope{scopeA},
				EndorsedScopes: []SourceScope{scopeA},
			},
			want: "may only include endorsedScopes",
		},
		{
			name: "withdrawal requires withdrawn scopes",
			payload: RecordPayload{
				Type:  RecordWithdrawal,
				Human: "Ada Lovelace <ada@example.com>",
				Agent: "none",
				Head:  "HEAD",
			},
			want: "withdrawnScopes",
		},
		{
			name: "ignore may not include human metadata",
			payload: RecordPayload{
				Type:          RecordIgnore,
				Human:         "Ada Lovelace <ada@example.com>",
				Head:          "HEAD",
				IgnoredScopes: []string{"generated/**"},
			},
			want: "must not include human or agent",
		},
		{
			name: "record create rejects self head",
			payload: RecordPayload{
				Type:           RecordReview,
				Human:          "Ada Lovelace <ada@example.com>",
				Agent:          "none",
				Head:           "self",
				ReviewedScopes: []SourceScope{scopeA},
			},
			want: `record head "self"`,
		},
		{
			name: "record create rejects invalidated scopes",
			payload: RecordPayload{
				Type:              RecordReview,
				Human:             "Ada Lovelace <ada@example.com>",
				Agent:             "none",
				Head:              "HEAD",
				ReviewedScopes:    []SourceScope{scopeA},
				InvalidatedScopes: []Invalidation{{Path: "main.go", StartLine: 1, EndLine: 1, OldHash: "sha256:a", NewHash: "sha256:b"}},
			},
			want: "invalidatedScopes",
		},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := ValidateRecordPayload(tt.payload)
			if err == nil {
				t.Fatal("expected validation error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}

	valid := RecordPayload{
		Type:           RecordReview,
		Human:          "Ada Lovelace <ada@example.com>",
		Agent:          "codex:gpt-5",
		Head:           "HEAD",
		ReviewedScopes: []SourceScope{scopeA},
		EndorsedScopes: []SourceScope{scopeB},
	}
	if err := ValidateRecordPayload(valid); err != nil {
		t.Fatalf("valid review with endorsed subset failed: %v", err)
	}
}

func TestAppendInvalidationTrailersUsesStagedDiff(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc a() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc renamed() {}\n")
	git(t, ws.Root, "add", "main.go")
	msgPath := filepath.Join(ws.Root, "COMMIT_EDITMSG")
	writeFile(t, msgPath, "feat: rename function\n")
	count, err := AppendInvalidationTrailers(ctx, ws, DefaultConfig(), msgPath, "HEAD", "self")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	message := readFile(t, msgPath)
	for _, want := range []string{"Vouch-Type: invalidation", "Vouch-Head: self", "Vouch-Invalidated-Scope: main.go#L2-L2"} {
		if !strings.Contains(message, want) {
			t.Fatalf("commit message missing %q:\n%s", want, message)
		}
	}
}

func TestAppendInvalidationTrailersSkipsVouchMetadataAndIgnoredPaths(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, ".vouch.yaml"), "version: 1\ndefault_base: main\n")
	writeFile(t, filepath.Join(ws.Root, ".vouchignore"), "vendor/**\n")
	writeFile(t, filepath.Join(ws.Root, ".vouch", "README.md"), "# local\n")
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc a() {}\n")
	writeFile(t, filepath.Join(ws.Root, "vendor", "dep.go"), "package vendor\nfunc dep() {}\n")
	git(t, ws.Root, "add", ".")
	git(t, ws.Root, "commit", "-m", "initial")

	writeFile(t, filepath.Join(ws.Root, ".vouch.yaml"), "version: 1\ndefault_base: trunk\n")
	writeFile(t, filepath.Join(ws.Root, ".vouch", "README.md"), "# changed\n")
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc renamed() {}\n")
	writeFile(t, filepath.Join(ws.Root, "vendor", "dep.go"), "package vendor\nfunc changed() {}\n")
	git(t, ws.Root, "add", ".")
	msgPath := filepath.Join(ws.Root, "COMMIT_EDITMSG")
	writeFile(t, msgPath, "feat: mixed changes\n")

	count, err := AppendInvalidationTrailers(ctx, ws, DefaultConfig(), msgPath, "HEAD", "self")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	message := readFile(t, msgPath)
	if !strings.Contains(message, "Vouch-Invalidated-Scope: main.go#L2-L2") {
		t.Fatalf("source invalidation missing:\n%s", message)
	}
	if strings.Contains(message, ".vouch.yaml") || strings.Contains(message, ".vouch/README.md") || strings.Contains(message, "vendor/dep.go") {
		t.Fatalf("metadata or ignored path was invalidated:\n%s", message)
	}
}

func TestReportRebindsInvalidationBeforeClearingMovedLines(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	ws := newGitWorkspace(t)
	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc tracked() {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "initial")
	endorseScope(t, ctx, ws, "main.go", 2, 2)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc   tracked()   {}\n")
	git(t, ws.Root, "add", "main.go")
	msgPath := filepath.Join(ws.Root, "COMMIT_EDITMSG")
	writeFile(t, msgPath, "style: format tracked line\n")
	count, err := AppendInvalidationTrailers(ctx, ws, DefaultConfig(), msgPath, "HEAD", "self")
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("count = %d, want 1", count)
	}
	git(t, ws.Root, "commit", "-F", msgPath)

	writeFile(t, filepath.Join(ws.Root, "main.go"), "package main\nfunc inserted() {}\nfunc   tracked()   {}\n")
	git(t, ws.Root, "add", "main.go")
	git(t, ws.Root, "commit", "-m", "move formatted line")

	report, err := BuildReport(ctx, ws, permissiveConfig(), IgnoreRules{}, ReportOptions{Person: "Ada Lovelace <ada@example.com>"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Coverage.Endorsed != 0 || report.Coverage.Reviewed != 0 || report.Coverage.Unknown != 3 {
		t.Fatalf("coverage = %#v", report.Coverage)
	}
	for _, scope := range report.Scopes {
		if scope.Path == "main.go" && scope.StartLine <= 3 && scope.EndLine >= 3 && scope.State != "unknown/unreviewed" {
			t.Fatalf("moved invalidated line should be unknown: %#v", scope)
		}
	}
}

func endorseScope(t *testing.T, ctx context.Context, ws *Workspace, pathName string, start, end int) {
	t.Helper()
	lines, err := ws.ReadFile(ctx, "HEAD", pathName)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := HashLines(lines, start, end)
	if err != nil {
		t.Fatal(err)
	}
	message, err := RenderRecord(RecordPayload{
		Type:           RecordEndorsement,
		Human:          "Ada Lovelace <ada@example.com>",
		Agent:          "none",
		Head:           ws.Head(ctx),
		EndorsedScopes: []SourceScope{{Path: pathName, StartLine: start, EndLine: end, Hash: hash}},
		Session:        "test-endorsement",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachRecord(ctx, ws, AttachEmptyCommit, message); err != nil {
		t.Fatal(err)
	}
}

func withdrawScope(t *testing.T, ctx context.Context, ws *Workspace, pathName string, start, end int) {
	t.Helper()
	lines, err := ws.ReadFile(ctx, "HEAD", pathName)
	if err != nil {
		t.Fatal(err)
	}
	hash, err := HashLines(lines, start, end)
	if err != nil {
		t.Fatal(err)
	}
	message, err := RenderRecord(RecordPayload{
		Type:            RecordWithdrawal,
		Human:           "Ada Lovelace <ada@example.com>",
		Agent:           "none",
		Head:            ws.Head(ctx),
		WithdrawnScopes: []SourceScope{{Path: pathName, StartLine: start, EndLine: end, Hash: hash}},
		Session:         "test-withdrawal",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AttachRecord(ctx, ws, AttachEmptyCommit, message); err != nil {
		t.Fatal(err)
	}
}

func permissiveConfig() Config {
	cfg := DefaultConfig()
	cfg.Defaults = Thresholds{MinReviewed: 0, MinEndorsed: 0, MaxUnknown: 1, MinEndorsers: 1}
	return cfg
}

func newGitWorkspace(t *testing.T) *Workspace {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init")
	git(t, dir, "config", "user.name", "Ada Lovelace")
	git(t, dir, "config", "user.email", "ada@example.com")
	ctx := context.Background()
	ws, err := OpenWorkspace(ctx, dir, dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return ws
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

func writeFile(t *testing.T, pathName, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(pathName), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pathName, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, pathName string) string {
	t.Helper()
	data, err := os.ReadFile(pathName)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
