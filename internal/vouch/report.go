package vouch

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type ReportOptions struct {
	Person string
	Path   string
	Policy string
}

type Report struct {
	Version      int               `json:"version"`
	Head         string            `json:"head"`
	Policy       string            `json:"policy"`
	Scope        string            `json:"scope"`
	Coverage     Coverage          `json:"coverage"`
	Thresholds   Thresholds        `json:"thresholds"`
	People       []PersonCoverage  `json:"people,omitempty"`
	Paths        []PathCoverage    `json:"paths,omitempty"`
	Scopes       []ReportScope     `json:"scopes,omitempty"`
	Silos        []Silo            `json:"silos,omitempty"`
	StaleRecords []StaleRecord     `json:"staleRecords,omitempty"`
	Gaps         []Gap             `json:"gaps,omitempty"`
	Result       string            `json:"result"`
	Meta         map[string]string `json:"meta,omitempty"`
}

type Coverage struct {
	Ignored  int `json:"ignored"`
	Unknown  int `json:"unknown"`
	Reviewed int `json:"reviewed"`
	Endorsed int `json:"endorsed"`
	Total    int `json:"total"`
}

type PersonCoverage struct {
	Person   string `json:"person"`
	Reviewed int    `json:"reviewed"`
	Endorsed int    `json:"endorsed"`
	Unknown  int    `json:"unknown"`
}

type PathCoverage struct {
	Path     string `json:"path"`
	Ignored  int    `json:"ignored"`
	Unknown  int    `json:"unknown"`
	Reviewed int    `json:"reviewed"`
	Endorsed int    `json:"endorsed"`
}

type Silo struct {
	Scope      string `json:"scope"`
	EndorsedBy string `json:"endorsedBy"`
	Endorsers  int    `json:"endorsers"`
	Required   int    `json:"required"`
}

type ReportScope struct {
	Path      string   `json:"path"`
	StartLine int      `json:"startLine"`
	EndLine   int      `json:"endLine"`
	Hash      string   `json:"hash"`
	State     string   `json:"state"`
	Ignored   bool     `json:"ignored"`
	Reviewers []string `json:"reviewers,omitempty"`
	Endorsers []string `json:"endorsers,omitempty"`
	Policies  []string `json:"policies,omitempty"`
}

type StaleRecord struct {
	Commit string `json:"commit,omitempty"`
	Type   string `json:"type"`
	Human  string `json:"human,omitempty"`
	Scope  string `json:"scope"`
	Reason string `json:"reason"`
}

type Gap struct {
	Policy  string  `json:"policy"`
	Scope   string  `json:"scope"`
	Metric  string  `json:"metric"`
	Actual  float64 `json:"actual"`
	Require float64 `json:"required"`
}

type lineState struct {
	Ignored bool
	People  map[string]int
}

func BuildReport(ctx context.Context, ws *Workspace, cfg Config, ignores IgnoreRules, opts ReportOptions) (Report, error) {
	policy, ok := PolicyByName(cfg, opts.Policy)
	if !ok {
		return Report{}, fmt.Errorf("unknown policy %q", opts.Policy)
	}
	policyName := policy.Name
	if policyName == "" {
		policyName = "defaults"
	}
	files, err := ws.ListFiles(ctx, "HEAD")
	if err != nil {
		return Report{}, fmt.Errorf("list files: %w", err)
	}
	states := map[string][]lineState{}
	for _, file := range files {
		if !includeFile(file, opts.Path, policy, policyName) {
			continue
		}
		lines, err := ws.ReadFile(ctx, "HEAD", file)
		if err != nil {
			continue
		}
		items := make([]lineState, len(lines))
		for i := range items {
			items[i] = lineState{Ignored: ignores.Matches(file), People: map[string]int{}}
		}
		states[file] = items
	}
	records, err := ReadGitRecords(ctx, ws)
	if err != nil {
		return Report{}, err
	}
	var staleRecords []StaleRecord
	for _, record := range records {
		staleRecords = append(staleRecords, applyRecord(ctx, ws, states, record)...)
	}
	report := Report{
		Version:    1,
		Head:       ws.Head(ctx),
		Policy:     policyName,
		Scope:      reportScope(opts),
		Thresholds: policy.Thresholds,
		Meta:       map[string]string{"person": opts.Person},
	}
	report.Coverage = aggregateCoverage(states, opts.Person)
	report.People = aggregatePeople(states)
	report.Paths = aggregatePaths(states, opts.Person)
	report.Scopes = aggregateReportScopes(ctx, ws, cfg, states, opts.Person)
	report.Silos = aggregateSilos(states, policy.Thresholds.MinEndorsers)
	report.StaleRecords = staleRecords
	report.Gaps = aggregateGaps(report, policy.Thresholds)
	if len(report.Gaps) == 0 {
		report.Result = "pass"
	} else {
		report.Result = "fail"
	}
	return report, nil
}

type GitRecord struct {
	Commit      string
	Type        string
	Human       string
	Head        string
	HeadIssue   string
	Reason      string
	Reviewed    []SourceScope
	Endorsed    []SourceScope
	Withdrawn   []SourceScope
	Invalidated []Invalidation
	Ignored     []string
}

func ReadGitRecords(ctx context.Context, ws *Workspace) ([]GitRecord, error) {
	if ws.GitDir == "" {
		return nil, nil
	}
	raw, err := ws.Git(ctx, "log", "--reverse", "--format=%H%x1f%B%x1e")
	if err != nil {
		if strings.Contains(err.Error(), "does not have any commits yet") || strings.Contains(err.Error(), "ambiguous argument") {
			return nil, nil
		}
		return nil, fmt.Errorf("read git log: %w", err)
	}
	var records []GitRecord
	for _, entry := range strings.Split(raw, "\x1e") {
		entry = strings.TrimSpace(entry)
		if entry == "" || !strings.Contains(entry, "Vouch-Record: v1") {
			continue
		}
		commit, body, ok := strings.Cut(entry, "\x1f")
		if !ok {
			continue
		}
		record := parseRecordMessage(strings.TrimSpace(commit), body)
		if record.Type != "" {
			records = append(records, record)
		}
	}
	return records, nil
}

func CurrentIgnorePatterns(ctx context.Context, ws *Workspace, rules IgnoreRules) ([]string, error) {
	seen := map[string]bool{}
	var patterns []string
	for _, pattern := range rules.Patterns {
		if !seen[pattern] {
			seen[pattern] = true
			patterns = append(patterns, pattern)
		}
	}
	records, err := ReadGitRecords(ctx, ws)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if record.Type != RecordIgnore {
			continue
		}
		for _, pattern := range record.Ignored {
			if !seen[pattern] {
				seen[pattern] = true
				patterns = append(patterns, pattern)
			}
		}
	}
	slices.Sort(patterns)
	return patterns, nil
}

func parseRecordMessage(commit, body string) GitRecord {
	record := GitRecord{Commit: commit}
	for _, rawLine := range strings.Split(body, "\n") {
		key, value, ok := strings.Cut(rawLine, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		switch key {
		case "Vouch-Type":
			record.Type = value
		case "Vouch-Human":
			record.Human = value
		case "Vouch-Head":
			if value == "self" {
				record.Head = commit
			} else if isConcreteRevision(value) {
				record.Head = value
			} else {
				record.HeadIssue = fmt.Sprintf("record head %q is not a concrete revision", value)
			}
		case "Vouch-Reviewed-Scope":
			if scope, ok := parseScopeTrailer(value); ok {
				record.Reviewed = append(record.Reviewed, scope)
			}
		case "Vouch-Endorsed-Scope":
			if scope, ok := parseScopeTrailer(value); ok {
				record.Endorsed = append(record.Endorsed, scope)
			}
		case "Vouch-Withdrawn-Scope":
			if scope, ok := parseScopeTrailer(value); ok {
				record.Withdrawn = append(record.Withdrawn, scope)
			}
		case "Vouch-Invalidated-Scope":
			if inv, ok := parseInvalidationTrailer(value); ok {
				record.Invalidated = append(record.Invalidated, inv)
			}
		case "Vouch-Ignored-Scope":
			if value != "" {
				record.Ignored = append(record.Ignored, normalizePattern(value))
			}
		case "Vouch-Reason":
			record.Reason = value
		}
	}
	return record
}

func applyRecord(ctx context.Context, ws *Workspace, states map[string][]lineState, record GitRecord) []StaleRecord {
	if record.Type != RecordIgnore {
		if record.HeadIssue != "" {
			return staleRecordsForInvalidRecord(record, record.HeadIssue)
		}
		if record.Head == "" {
			return staleRecordsForInvalidRecord(record, "record head is missing")
		}
	}
	var stale []StaleRecord
	switch record.Type {
	case RecordReview:
		for _, scope := range record.Reviewed {
			if staleRecord, ok := applyPersonScope(ctx, ws, states, record, scope, 1); ok {
				stale = append(stale, staleRecord)
			}
		}
	case RecordEndorsement:
		for _, scope := range record.Endorsed {
			if staleRecord, ok := applyPersonScope(ctx, ws, states, record, scope, 2); ok {
				stale = append(stale, staleRecord)
			}
		}
	case RecordWithdrawal:
		for _, scope := range record.Withdrawn {
			if staleRecord, ok := applyWithdrawalScope(ctx, ws, states, record, scope); ok {
				stale = append(stale, staleRecord)
			}
		}
	case RecordInvalidation:
		for _, scope := range record.Invalidated {
			applyInvalidation(ctx, ws, states, record, scope)
		}
	case RecordIgnore:
		applyIgnoredScopes(states, record.Ignored)
	}
	return stale
}

func staleRecordsForInvalidRecord(record GitRecord, reason string) []StaleRecord {
	var stale []StaleRecord
	add := func(scope string) {
		stale = append(stale, StaleRecord{
			Commit: shortRevision(record.Commit),
			Type:   record.Type,
			Human:  record.Human,
			Scope:  scope,
			Reason: reason,
		})
	}
	for _, scope := range record.Reviewed {
		add(ScopeString(scope))
	}
	for _, scope := range record.Endorsed {
		add(ScopeString(scope))
	}
	for _, scope := range record.Withdrawn {
		add(ScopeString(scope))
	}
	for _, scope := range record.Invalidated {
		add(fmt.Sprintf("%s#L%d-L%d", scope.Path, scope.StartLine, scope.EndLine))
	}
	if len(stale) == 0 {
		add("record")
	}
	return stale
}

func isConcreteRevision(value string) bool {
	if len(value) < 7 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			continue
		}
		return false
	}
	return true
}

func applyIgnoredScopes(states map[string][]lineState, patterns []string) {
	for _, pattern := range patterns {
		for pathName, lines := range states {
			if !MatchGlob(pattern, pathName) && pattern != pathName {
				continue
			}
			for i := range lines {
				lines[i].Ignored = true
				lines[i].People = map[string]int{}
			}
		}
	}
}

func applyPersonScope(ctx context.Context, ws *Workspace, states map[string][]lineState, record GitRecord, scope SourceScope, level int) (StaleRecord, bool) {
	if record.Human == "" || record.Head == "" {
		return StaleRecord{}, false
	}
	currentScope, ok, reason := locateCurrentScope(ctx, ws, states, record.Head, scope)
	if !ok {
		return StaleRecord{Commit: shortRevision(record.Commit), Type: record.Type, Human: record.Human, Scope: ScopeString(scope), Reason: reason}, true
	}
	current, ok := states[currentScope.Path]
	if !ok || currentScope.StartLine < 1 || currentScope.EndLine > len(current) {
		return StaleRecord{Commit: shortRevision(record.Commit), Type: record.Type, Human: record.Human, Scope: ScopeString(scope), Reason: "rebound scope is outside current tree"}, true
	}
	for i := currentScope.StartLine - 1; i < currentScope.EndLine; i++ {
		if current[i].Ignored {
			continue
		}
		current[i].People[record.Human] = level
	}
	return StaleRecord{}, false
}

func applyWithdrawalScope(ctx context.Context, ws *Workspace, states map[string][]lineState, record GitRecord, scope SourceScope) (StaleRecord, bool) {
	if record.Human == "" || record.Head == "" {
		return StaleRecord{}, false
	}
	currentScope, ok, reason := locateCurrentScope(ctx, ws, states, record.Head, scope)
	if !ok {
		return StaleRecord{Commit: shortRevision(record.Commit), Type: record.Type, Human: record.Human, Scope: ScopeString(scope), Reason: reason}, true
	}
	current, ok := states[currentScope.Path]
	if !ok || currentScope.StartLine < 1 || currentScope.EndLine > len(current) {
		return StaleRecord{Commit: shortRevision(record.Commit), Type: record.Type, Human: record.Human, Scope: ScopeString(scope), Reason: "rebound scope is outside current tree"}, true
	}
	for i := currentScope.StartLine - 1; i < currentScope.EndLine; i++ {
		if current[i].Ignored {
			continue
		}
		if current[i].People[record.Human] >= 2 {
			current[i].People[record.Human] = 1
		}
	}
	return StaleRecord{}, false
}

func locateCurrentScope(ctx context.Context, ws *Workspace, states map[string][]lineState, head string, scope SourceScope) (SourceScope, bool, string) {
	if scope.StartLine < 1 || scope.EndLine < scope.StartLine || scope.Hash == "" {
		return SourceScope{}, false, "recorded scope is invalid"
	}
	if lines, ok := readCurrentFile(ctx, ws, states, scope.Path); ok && scope.EndLine <= len(lines) {
		hash, err := HashLines(lines, scope.StartLine, scope.EndLine)
		if err == nil && hash == scope.Hash {
			return scope, true, ""
		}
	}
	matches := findCurrentScopes(ctx, ws, states, scope, scope.Hash, exactScopeHash)
	if len(matches) == 1 {
		return matches[0], true, ""
	}
	if len(matches) > 1 {
		return SourceScope{}, false, "recorded content has multiple exact current matches"
	}
	recordedLines, err := ws.ReadFile(ctx, head, scope.Path)
	if err != nil {
		return SourceScope{}, false, "recorded scope cannot be read at recorded head"
	}
	normalizedHash, err := NormalizedHashLines(recordedLines, scope.StartLine, scope.EndLine)
	if err != nil {
		return SourceScope{}, false, "recorded scope cannot be normalized"
	}
	matches = findCurrentScopes(ctx, ws, states, scope, normalizedHash, normalizedScopeHash)
	if len(matches) == 1 {
		return matches[0], true, ""
	}
	if len(matches) > 1 {
		return SourceScope{}, false, "recorded content has multiple normalized current matches"
	}
	return SourceScope{}, false, "recorded content is not present in the current tree"
}

type scopeHashFunc func([]string, int, int) (string, error)

func findCurrentScopes(ctx context.Context, ws *Workspace, states map[string][]lineState, original SourceScope, targetHash string, hashScope scopeHashFunc) []SourceScope {
	lineCount := original.EndLine - original.StartLine + 1
	var matches []SourceScope
	for _, pathName := range sortedStatePaths(states) {
		lines, ok := readCurrentFile(ctx, ws, states, pathName)
		if !ok || len(lines) < lineCount {
			continue
		}
		for start := 1; start <= len(lines)-lineCount+1; start++ {
			end := start + lineCount - 1
			hash, err := hashScope(lines, start, end)
			if err != nil || hash != targetHash {
				continue
			}
			matches = append(matches, SourceScope{Path: pathName, StartLine: start, EndLine: end, Hash: targetHash})
		}
	}
	return matches
}

func exactScopeHash(lines []string, start, end int) (string, error) {
	return HashLines(lines, start, end)
}

func normalizedScopeHash(lines []string, start, end int) (string, error) {
	return NormalizedHashLines(lines, start, end)
}

func readCurrentFile(ctx context.Context, ws *Workspace, states map[string][]lineState, pathName string) ([]string, bool) {
	if _, ok := states[pathName]; !ok {
		return nil, false
	}
	lines, err := ws.ReadFile(ctx, "HEAD", pathName)
	return lines, err == nil
}

func sortedStatePaths(states map[string][]lineState) []string {
	paths := make([]string, 0, len(states))
	for pathName := range states {
		paths = append(paths, pathName)
	}
	slices.Sort(paths)
	return paths
}

func applyInvalidation(ctx context.Context, ws *Workspace, states map[string][]lineState, record GitRecord, scope Invalidation) {
	if scope.NewHash != "" && scope.NewHash != "none" && record.Head != "" {
		currentScope, ok, _ := locateCurrentScope(ctx, ws, states, record.Head, SourceScope{
			Path:      scope.Path,
			StartLine: scope.StartLine,
			EndLine:   scope.EndLine,
			Hash:      scope.NewHash,
		})
		if ok {
			clearPeople(states, currentScope)
			return
		}
		return
	}
	clearPeople(states, SourceScope{Path: scope.Path, StartLine: scope.StartLine, EndLine: scope.EndLine})
}

func clearPeople(states map[string][]lineState, scope SourceScope) {
	lines, ok := states[scope.Path]
	if !ok || scope.StartLine < 1 {
		return
	}
	start := scope.StartLine
	end := min(scope.EndLine, len(lines))
	for i := start - 1; i < end; i++ {
		lines[i].People = map[string]int{}
	}
}

func aggregateCoverage(states map[string][]lineState, person string) Coverage {
	var coverage Coverage
	for _, lines := range states {
		for _, state := range lines {
			coverage.Total++
			if state.Ignored {
				coverage.Ignored++
				continue
			}
			level := maxLevel(state.People, person)
			switch level {
			case 2:
				coverage.Endorsed++
			case 1:
				coverage.Reviewed++
			default:
				coverage.Unknown++
			}
		}
	}
	return coverage
}

func aggregatePeople(states map[string][]lineState) []PersonCoverage {
	people := map[string]PersonCoverage{}
	totalKnown := 0
	for _, lines := range states {
		for _, state := range lines {
			if state.Ignored {
				continue
			}
			totalKnown++
			for person, level := range state.People {
				item := people[person]
				item.Person = person
				if level >= 2 {
					item.Endorsed++
				} else if level == 1 {
					item.Reviewed++
				}
				people[person] = item
			}
		}
	}
	out := make([]PersonCoverage, 0, len(people))
	for person, item := range people {
		item.Unknown = totalKnown - item.Reviewed - item.Endorsed
		item.Person = person
		out = append(out, item)
	}
	slices.SortFunc(out, func(a, b PersonCoverage) int {
		return strings.Compare(a.Person, b.Person)
	})
	return out
}

func aggregatePaths(states map[string][]lineState, person string) []PathCoverage {
	paths := make([]string, 0, len(states))
	for pathName := range states {
		paths = append(paths, pathName)
	}
	slices.Sort(paths)
	out := make([]PathCoverage, 0, len(paths))
	for _, pathName := range paths {
		coverage := aggregateCoverage(map[string][]lineState{pathName: states[pathName]}, person)
		out = append(out, PathCoverage{Path: pathName, Ignored: coverage.Ignored, Unknown: coverage.Unknown, Reviewed: coverage.Reviewed, Endorsed: coverage.Endorsed})
	}
	return out
}

func aggregateSilos(states map[string][]lineState, required int) []Silo {
	if required <= 1 {
		return nil
	}
	var silos []Silo
	paths := make([]string, 0, len(states))
	for pathName := range states {
		paths = append(paths, pathName)
	}
	slices.Sort(paths)
	for _, pathName := range paths {
		for i, state := range states[pathName] {
			if state.Ignored {
				continue
			}
			var endorsers []string
			for person, level := range state.People {
				if level >= 2 {
					endorsers = append(endorsers, person)
				}
			}
			if len(endorsers) == 1 {
				silos = append(silos, Silo{Scope: fmt.Sprintf("%s#L%d-L%d", pathName, i+1, i+1), EndorsedBy: endorsers[0], Endorsers: 1, Required: required})
			}
		}
	}
	return silos
}

func aggregateReportScopes(ctx context.Context, ws *Workspace, cfg Config, states map[string][]lineState, person string) []ReportScope {
	paths := make([]string, 0, len(states))
	for pathName := range states {
		paths = append(paths, pathName)
	}
	slices.Sort(paths)
	var scopes []ReportScope
	for _, pathName := range paths {
		lines, err := ws.ReadFile(ctx, "HEAD", pathName)
		if err != nil || len(lines) == 0 {
			continue
		}
		statesForPath := states[pathName]
		start := 1
		var current reportScopeSignature
		for i, state := range statesForPath {
			signature := makeReportScopeSignature(state, person)
			if i == 0 {
				current = signature
				continue
			}
			if signature != current {
				scopes = append(scopes, buildReportScope(lines, cfg, pathName, start, i, current))
				start = i + 1
				current = signature
			}
		}
		scopes = append(scopes, buildReportScope(lines, cfg, pathName, start, len(statesForPath), current))
	}
	return scopes
}

type reportScopeSignature struct {
	State     string
	Ignored   bool
	Reviewers string
	Endorsers string
}

func makeReportScopeSignature(state lineState, person string) reportScopeSignature {
	if state.Ignored {
		return reportScopeSignature{State: "ignored", Ignored: true}
	}
	reviewers, endorsers := peopleByLevel(state.People)
	level := maxLevel(state.People, person)
	stateName := "unknown/unreviewed"
	if level == 1 {
		stateName = "reviewed"
	} else if level >= 2 {
		stateName = "endorsed"
	}
	return reportScopeSignature{
		State:     stateName,
		Reviewers: strings.Join(reviewers, "\x00"),
		Endorsers: strings.Join(endorsers, "\x00"),
	}
}

func buildReportScope(lines []string, cfg Config, pathName string, start, end int, signature reportScopeSignature) ReportScope {
	hash, _ := HashLines(lines, start, end)
	scope := ReportScope{
		Path:      pathName,
		StartLine: start,
		EndLine:   end,
		Hash:      hash,
		State:     signature.State,
		Ignored:   signature.Ignored,
		Policies:  matchingPolicies(cfg, pathName),
	}
	if signature.Reviewers != "" {
		scope.Reviewers = strings.Split(signature.Reviewers, "\x00")
	}
	if signature.Endorsers != "" {
		scope.Endorsers = strings.Split(signature.Endorsers, "\x00")
	}
	return scope
}

func peopleByLevel(people map[string]int) ([]string, []string) {
	var reviewers []string
	var endorsers []string
	for person, level := range people {
		if level >= 1 {
			reviewers = append(reviewers, person)
		}
		if level >= 2 {
			endorsers = append(endorsers, person)
		}
	}
	slices.Sort(reviewers)
	slices.Sort(endorsers)
	return reviewers, endorsers
}

func aggregateGaps(report Report, thresholds Thresholds) []Gap {
	denominator := report.Coverage.Total - report.Coverage.Ignored
	if denominator <= 0 {
		return nil
	}
	reviewedRatio := float64(report.Coverage.Reviewed+report.Coverage.Endorsed) / float64(denominator)
	endorsedRatio := float64(report.Coverage.Endorsed) / float64(denominator)
	unknownRatio := float64(report.Coverage.Unknown) / float64(denominator)
	var gaps []Gap
	if reviewedRatio < thresholds.MinReviewed {
		gaps = append(gaps, Gap{Policy: report.Policy, Scope: report.Scope, Metric: "min_reviewed", Actual: reviewedRatio, Require: thresholds.MinReviewed})
	}
	if endorsedRatio < thresholds.MinEndorsed {
		gaps = append(gaps, Gap{Policy: report.Policy, Scope: report.Scope, Metric: "min_endorsed", Actual: endorsedRatio, Require: thresholds.MinEndorsed})
	}
	if unknownRatio > thresholds.MaxUnknown {
		gaps = append(gaps, Gap{Policy: report.Policy, Scope: report.Scope, Metric: "max_unknown", Actual: unknownRatio, Require: thresholds.MaxUnknown})
	}
	if thresholds.MinEndorsers > 1 && len(report.Silos) > 0 {
		gaps = append(gaps, Gap{Policy: report.Policy, Scope: report.Scope, Metric: "min_endorsers", Actual: 1, Require: float64(thresholds.MinEndorsers)})
	}
	return gaps
}

func reportScope(opts ReportOptions) string {
	if opts.Path != "" {
		return opts.Path
	}
	if opts.Policy != "" && opts.Policy != "defaults" {
		return opts.Policy
	}
	return "repo"
}

func maxLevel(people map[string]int, person string) int {
	maximum := 0
	for currentPerson, level := range people {
		if person != "" && currentPerson != person {
			continue
		}
		if level > maximum {
			maximum = level
		}
	}
	return maximum
}

func parseScopeTrailer(value string) (SourceScope, bool) {
	scopeText, hash, ok := strings.Cut(value, " ")
	if !ok {
		return SourceScope{}, false
	}
	scope, err := ParseScope(scopeText)
	if err != nil {
		return SourceScope{}, false
	}
	scope.Hash = strings.TrimSpace(hash)
	return scope, true
}

func parseInvalidationTrailer(value string) (Invalidation, bool) {
	parts := strings.Fields(value)
	if len(parts) < 3 {
		return Invalidation{}, false
	}
	scope, err := ParseScope(parts[0])
	if err != nil {
		return Invalidation{}, false
	}
	inv := Invalidation{Path: scope.Path, StartLine: scope.StartLine, EndLine: scope.EndLine}
	for _, part := range parts[1:] {
		key, val, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		switch key {
		case "old":
			inv.OldHash = val
		case "new":
			inv.NewHash = val
		}
	}
	return inv, true
}

func ReportJSON(report Report) ([]byte, error) {
	return json.MarshalIndent(report, "", "  ")
}

func formatRatio(numerator, denominator int) string {
	if denominator <= 0 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", float64(numerator)/float64(denominator))
}

func PorcelainReport(report Report) string {
	total := report.Coverage.Total
	peopleTotal := len(report.People)
	lines := []string{
		"vouch.report.version 1",
		"vouch.report.head " + report.Head,
		"vouch.policy " + report.Policy,
		"vouch.scope " + report.Scope,
		"vouch.lines.total " + strconv.Itoa(total),
		"vouch.lines.ignored " + strconv.Itoa(report.Coverage.Ignored),
		"vouch.lines.unknown " + strconv.Itoa(report.Coverage.Unknown),
		"vouch.lines.reviewed " + strconv.Itoa(report.Coverage.Reviewed),
		"vouch.lines.endorsed " + strconv.Itoa(report.Coverage.Endorsed),
		"vouch.people.total " + strconv.Itoa(peopleTotal),
		"vouch.silos.count " + strconv.Itoa(len(report.Silos)),
		"vouch.stale.count " + strconv.Itoa(len(report.StaleRecords)),
		"vouch.gaps.count " + strconv.Itoa(len(report.Gaps)),
		fmt.Sprintf("vouch.threshold.min_reviewed %.2f", report.Thresholds.MinReviewed),
		fmt.Sprintf("vouch.threshold.min_endorsed %.2f", report.Thresholds.MinEndorsed),
		fmt.Sprintf("vouch.threshold.max_unknown %.2f", report.Thresholds.MaxUnknown),
		"vouch.threshold.min_endorsers " + strconv.Itoa(report.Thresholds.MinEndorsers),
		"vouch.result " + report.Result,
	}
	return strings.Join(lines, "\n") + "\n"
}

func TableReport(report Report) string {
	total := report.Coverage.Total
	lines := []string{
		"STATE                 LINES   RATIO",
		fmt.Sprintf("%-20s %6d   %s", "ignored", report.Coverage.Ignored, formatRatio(report.Coverage.Ignored, total)),
		fmt.Sprintf("%-20s %6d   %s", "unknown/unreviewed", report.Coverage.Unknown, formatRatio(report.Coverage.Unknown, total-report.Coverage.Ignored)),
		fmt.Sprintf("%-20s %6d   %s", "reviewed", report.Coverage.Reviewed, formatRatio(report.Coverage.Reviewed, total-report.Coverage.Ignored)),
		fmt.Sprintf("%-20s %6d   %s", "endorsed", report.Coverage.Endorsed, formatRatio(report.Coverage.Endorsed, total-report.Coverage.Ignored)),
		"",
		"stale records: " + strconv.Itoa(len(report.StaleRecords)),
		"result: " + report.Result,
	}
	return strings.Join(lines, "\n") + "\n"
}

func MarkdownReport(report Report) string {
	var out strings.Builder
	out.WriteString("# VOUCH Report\n\n")
	out.WriteString("| State | Lines | Ratio |\n| --- | ---: | ---: |\n")
	total := report.Coverage.Total
	denominator := total - report.Coverage.Ignored
	fmt.Fprintf(&out, "| ignored | %d | %s |\n", report.Coverage.Ignored, formatRatio(report.Coverage.Ignored, total))
	fmt.Fprintf(&out, "| unknown/unreviewed | %d | %s |\n", report.Coverage.Unknown, formatRatio(report.Coverage.Unknown, denominator))
	fmt.Fprintf(&out, "| reviewed | %d | %s |\n", report.Coverage.Reviewed, formatRatio(report.Coverage.Reviewed, denominator))
	fmt.Fprintf(&out, "| endorsed | %d | %s |\n", report.Coverage.Endorsed, formatRatio(report.Coverage.Endorsed, denominator))
	out.WriteString("\n")
	fmt.Fprintf(&out, "Stale records: **%d**\n\n", len(report.StaleRecords))
	fmt.Fprintf(&out, "Result: **%s**\n", report.Result)
	return out.String()
}
