package vouch

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type SourceScope struct {
	Path      string   `json:"path"`
	StartLine int      `json:"startLine"`
	EndLine   int      `json:"endLine"`
	Hash      string   `json:"hash"`
	Ignored   bool     `json:"ignored,omitempty"`
	Policies  []string `json:"policies,omitempty"`
}

type ScopeSelector struct {
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Policy string `json:"policy,omitempty"`
}

type ScopeResult struct {
	Version  int           `json:"version"`
	Head     string        `json:"head"`
	Base     string        `json:"base,omitempty"`
	Selector ScopeSelector `json:"selector"`
	Scopes   []SourceScope `json:"scopes"`
}

type ResolveOptions struct {
	Scope  string
	Base   string
	Head   string
	Branch string
	Path   string
	Lines  string
	Policy string
}

func ResolveScopes(ctx context.Context, ws *Workspace, cfg Config, ignores IgnoreRules, opts ResolveOptions) (ScopeResult, error) {
	head := opts.Head
	if head == "" {
		head = "HEAD"
	}
	if opts.Branch != "" && opts.Base == "" {
		opts.Base = opts.Branch
	}
	base := opts.Base
	if base == "" && opts.Scope == "" && opts.Path == "" {
		base = cfg.DefaultBase
	}
	result := ScopeResult{
		Version: 1,
		Head:    ws.Head(ctx),
		Base:    base,
	}
	if ws.GitDir != "" && head != "WORKTREE" {
		if resolved, err := ws.ResolveRevision(ctx, head); err == nil {
			result.Head = shortRevision(resolved)
		}
	}
	if opts.Scope != "" {
		scope, err := ParseScope(opts.Scope)
		if err != nil {
			return ScopeResult{}, err
		}
		result.Selector = ScopeSelector{Kind: "explicit", Path: scope.Path, Policy: opts.Policy}
		scope, err = hydrateScope(ctx, ws, cfg, ignores, head, scope)
		if err != nil {
			return ScopeResult{}, err
		}
		result.Scopes = []SourceScope{scope}
		return result, nil
	}
	lineStart, lineEnd, hasLines, err := parseLineFilter(opts.Lines)
	if err != nil {
		return ScopeResult{}, err
	}
	policy, hasPolicy := PolicyByName(cfg, opts.Policy)
	if opts.Policy != "" && !hasPolicy {
		return ScopeResult{}, fmt.Errorf("unknown policy %q", opts.Policy)
	}
	if base != "" {
		result.Selector = ScopeSelector{Kind: "diff", Path: opts.Path, Policy: opts.Policy}
		scopes, err := diffScopes(ctx, ws, cfg, ignores, base, head, opts.Path, opts.Policy, lineStart, lineEnd, hasLines)
		if err == nil {
			result.Scopes = scopes
			return result, nil
		}
		return ScopeResult{}, err
	}
	result.Selector = ScopeSelector{Kind: "path", Path: opts.Path, Policy: opts.Policy}
	files, err := ws.ListFiles(ctx, head)
	if err != nil {
		return ScopeResult{}, fmt.Errorf("list files: %w", err)
	}
	var scopes []SourceScope
	for _, file := range files {
		if !includeFile(file, opts.Path, policy, opts.Policy) {
			continue
		}
		lines, err := ws.ReadFile(ctx, head, file)
		if err != nil || len(lines) == 0 {
			continue
		}
		start, end := 1, len(lines)
		if hasLines {
			start, end = lineStart, lineEnd
		}
		if start > len(lines) {
			continue
		}
		if end > len(lines) {
			end = len(lines)
		}
		scope, err := hydrateScope(ctx, ws, cfg, ignores, head, SourceScope{Path: file, StartLine: start, EndLine: end})
		if err != nil {
			return ScopeResult{}, err
		}
		scopes = append(scopes, scope)
	}
	sortScopes(scopes)
	result.Scopes = scopes
	return result, nil
}

func ParseScope(value string) (SourceScope, error) {
	pathPart, linePart, ok := strings.Cut(value, "#L")
	if !ok || pathPart == "" || linePart == "" {
		return SourceScope{}, fmt.Errorf("scope must look like path#Lstart-Lend")
	}
	startText, endText, ok := strings.Cut(linePart, "-L")
	if !ok {
		return SourceScope{}, fmt.Errorf("scope must look like path#Lstart-Lend")
	}
	start, err := strconv.Atoi(startText)
	if err != nil || start < 1 {
		return SourceScope{}, fmt.Errorf("invalid scope start line %q", startText)
	}
	end, err := strconv.Atoi(endText)
	if err != nil || end < start {
		return SourceScope{}, fmt.Errorf("invalid scope end line %q", endText)
	}
	return SourceScope{Path: normalizePattern(pathPart), StartLine: start, EndLine: end}, nil
}

func ScopeString(scope SourceScope) string {
	return fmt.Sprintf("%s#L%d-L%d", scope.Path, scope.StartLine, scope.EndLine)
}

func HashLines(lines []string, start, end int) (string, error) {
	if start < 1 || end < start || end > len(lines) {
		return "", fmt.Errorf("line range %d:%d is outside file with %d lines", start, end, len(lines))
	}
	canonical := strings.Join(lines[start-1:end], "\n") + "\n"
	sum := sha256.Sum256([]byte(canonical))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func NormalizedHashLines(lines []string, start, end int) (string, error) {
	if start < 1 || end < start || end > len(lines) {
		return "", fmt.Errorf("line range %d:%d is outside file with %d lines", start, end, len(lines))
	}
	normalized := make([]string, 0, end-start+1)
	for _, line := range lines[start-1 : end] {
		normalized = append(normalized, strings.Join(strings.Fields(line), " "))
	}
	canonical := strings.Join(normalized, "\n") + "\n"
	sum := sha256.Sum256([]byte(canonical))
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func hydrateScope(ctx context.Context, ws *Workspace, cfg Config, ignores IgnoreRules, head string, scope SourceScope) (SourceScope, error) {
	lines, err := ws.ReadFile(ctx, head, scope.Path)
	if err != nil {
		return SourceScope{}, fmt.Errorf("read %s at %s: %w", scope.Path, head, err)
	}
	hash, err := HashLines(lines, scope.StartLine, scope.EndLine)
	if err != nil {
		return SourceScope{}, err
	}
	scope.Hash = hash
	scope.Ignored = ignores.Matches(scope.Path)
	scope.Policies = matchingPolicies(cfg, scope.Path)
	return scope, nil
}

func diffScopes(ctx context.Context, ws *Workspace, cfg Config, ignores IgnoreRules, base, head, pathFilter, policyName string, lineStart, lineEnd int, hasLines bool) ([]SourceScope, error) {
	if err := ws.RequireGit(); err != nil {
		return nil, err
	}
	diff, err := ws.Git(ctx, "diff", "--unified=0", "--no-ext-diff", base, head)
	if err != nil {
		return nil, fmt.Errorf("git diff %s..%s: %w", base, head, err)
	}
	policy, hasPolicy := PolicyByName(cfg, policyName)
	if policyName != "" && !hasPolicy {
		return nil, fmt.Errorf("unknown policy %q", policyName)
	}
	hunks := parseDiffHunks(diff)
	var scopes []SourceScope
	for _, hunk := range hunks {
		if hunk.NewCount == 0 || !includeFile(hunk.Path, pathFilter, policy, policyName) {
			continue
		}
		start := hunk.NewStart
		end := hunk.NewStart + hunk.NewCount - 1
		if hasLines {
			start = max(start, lineStart)
			end = min(end, lineEnd)
			if start > end {
				continue
			}
		}
		scope := SourceScope{Path: hunk.Path, StartLine: start, EndLine: end}
		scope, err := hydrateScope(ctx, ws, cfg, ignores, head, scope)
		if err != nil {
			continue
		}
		scopes = append(scopes, scope)
	}
	sortScopes(scopes)
	return scopes, nil
}

type DiffHunk struct {
	Path     string
	OldStart int
	OldCount int
	NewStart int
	NewCount int
}

func parseDiffHunks(diff string) []DiffHunk {
	var hunks []DiffHunk
	currentPath := ""
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+++ ") {
			pathText := strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			if strings.HasPrefix(pathText, "b/") {
				currentPath = normalizePattern(strings.TrimPrefix(pathText, "b/"))
			} else if pathText != "/dev/null" {
				currentPath = normalizePattern(pathText)
			}
			continue
		}
		if !strings.HasPrefix(line, "@@ ") || currentPath == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 3 {
			continue
		}
		oldStart, oldCount, okOld := parseDiffRange(parts[1], '-')
		newStart, newCount, okNew := parseDiffRange(parts[2], '+')
		if okOld && okNew {
			hunks = append(hunks, DiffHunk{Path: currentPath, OldStart: oldStart, OldCount: oldCount, NewStart: newStart, NewCount: newCount})
		}
	}
	return hunks
}

func parseDiffRange(value string, prefix byte) (int, int, bool) {
	if len(value) < 2 || value[0] != prefix {
		return 0, 0, false
	}
	value = value[1:]
	startText, countText, ok := strings.Cut(value, ",")
	start, err := strconv.Atoi(startText)
	if err != nil {
		return 0, 0, false
	}
	if !ok {
		return start, 1, true
	}
	count, err := strconv.Atoi(countText)
	if err != nil {
		return 0, 0, false
	}
	return start, count, true
}

func parseLineFilter(value string) (int, int, bool, error) {
	if value == "" {
		return 0, 0, false, nil
	}
	startText, endText, ok := strings.Cut(value, ":")
	if !ok {
		return 0, 0, false, fmt.Errorf("--lines must look like start:end")
	}
	start, err := strconv.Atoi(startText)
	if err != nil || start < 1 {
		return 0, 0, false, fmt.Errorf("invalid --lines start %q", startText)
	}
	end, err := strconv.Atoi(endText)
	if err != nil || end < start {
		return 0, 0, false, fmt.Errorf("invalid --lines end %q", endText)
	}
	return start, end, true, nil
}

func includeFile(file, pathFilter string, policy Policy, policyName string) bool {
	file = normalizePattern(file)
	if path.Base(file) == ConfigFileName || path.Base(file) == IgnoreFileName || strings.HasPrefix(file, ".vouch/") {
		return false
	}
	if filepath.Ext(file) == "" && !strings.Contains(path.Base(file), ".") {
		return false
	}
	if pathFilter != "" && !MatchGlob(pathFilter, file) && pathFilter != file && !strings.HasPrefix(file, strings.TrimSuffix(normalizePattern(pathFilter), "/")+"/") {
		return false
	}
	if policyName == "" || policyName == "defaults" {
		return true
	}
	for _, pattern := range policy.Paths {
		if MatchGlob(pattern, file) {
			return true
		}
	}
	for _, entrypoint := range policy.Entrypoints {
		if normalizePattern(entrypoint) == file || MatchGlob(entrypoint, file) {
			return true
		}
	}
	return false
}

func matchingPolicies(cfg Config, file string) []string {
	var names []string
	for _, policy := range cfg.Policies {
		if includeFile(file, "", policy, policy.Name) {
			names = append(names, policy.Name)
		}
	}
	slices.Sort(names)
	return names
}

func sortScopes(scopes []SourceScope) {
	slices.SortFunc(scopes, func(a, b SourceScope) int {
		if a.Path != b.Path {
			return strings.Compare(a.Path, b.Path)
		}
		if a.StartLine != b.StartLine {
			return a.StartLine - b.StartLine
		}
		return a.EndLine - b.EndLine
	})
}

func shortRevision(rev string) string {
	if len(rev) <= 12 {
		return rev
	}
	return rev[:12]
}

func ScopesJSON(result ScopeResult) ([]byte, error) {
	return json.MarshalIndent(result, "", "  ")
}
