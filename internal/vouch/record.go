package vouch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	RecordReview       = "review"
	RecordEndorsement  = "endorsement"
	RecordWithdrawal   = "withdrawal"
	RecordInvalidation = "invalidation"
	RecordIgnore       = "ignore"
)

type RecordPayload struct {
	Type              string         `json:"type"`
	Human             string         `json:"human,omitempty"`
	Agent             string         `json:"agent,omitempty"`
	Base              string         `json:"base,omitempty"`
	Head              string         `json:"head"`
	ReviewedScopes    []SourceScope  `json:"reviewedScopes,omitempty"`
	EndorsedScopes    []SourceScope  `json:"endorsedScopes,omitempty"`
	WithdrawnScopes   []SourceScope  `json:"withdrawnScopes,omitempty"`
	InvalidatedScopes []Invalidation `json:"invalidatedScopes,omitempty"`
	IgnoredScopes     []string       `json:"ignoredScopes,omitempty"`
	Reason            string         `json:"reason,omitempty"`
	Session           string         `json:"session,omitempty"`
}

type Invalidation struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	OldHash   string `json:"oldHash"`
	NewHash   string `json:"newHash"`
}

type DirectRecordOptions struct {
	Type   string
	Human  string
	Scope  string
	Base   string
	Head   string
	Path   string
	Lines  string
	Reason string
}

func BuildDirectRecord(ctx context.Context, ws *Workspace, cfg Config, ignores IgnoreRules, opts DirectRecordOptions) (RecordPayload, error) {
	if opts.Type != RecordReview && opts.Type != RecordEndorsement && opts.Type != RecordWithdrawal {
		return RecordPayload{}, fmt.Errorf("unsupported direct record type %q", opts.Type)
	}
	gitName, gitEmail := ws.GitIdentity(ctx)
	human, err := ResolveIdentity(opts.Human, cfg, gitName, gitEmail)
	if err != nil {
		return RecordPayload{}, err
	}
	head := opts.Head
	if head == "" {
		head = "HEAD"
	}
	result, err := ResolveScopes(ctx, ws, cfg, ignores, ResolveOptions{
		Scope: opts.Scope,
		Base:  opts.Base,
		Head:  head,
		Path:  opts.Path,
		Lines: opts.Lines,
	})
	if err != nil {
		return RecordPayload{}, err
	}
	if len(result.Scopes) == 0 {
		return RecordPayload{}, errors.New("no scopes resolved")
	}
	if err := rejectIgnoredResolvedScopes(result.Scopes); err != nil {
		return RecordPayload{}, err
	}
	payload := RecordPayload{
		Type:    opts.Type,
		Human:   human,
		Agent:   "none",
		Base:    result.Base,
		Head:    result.Head,
		Reason:  opts.Reason,
		Session: NewSessionID(time.Now().UTC()),
	}
	switch opts.Type {
	case RecordReview:
		payload.ReviewedScopes = result.Scopes
	case RecordEndorsement:
		payload.EndorsedScopes = result.Scopes
	case RecordWithdrawal:
		payload.WithdrawnScopes = result.Scopes
	}
	return payload, nil
}

func rejectIgnoredResolvedScopes(scopes []SourceScope) error {
	for _, scope := range scopes {
		if scope.Ignored {
			return ignoredScopeError(scope)
		}
	}
	return nil
}

func RejectIgnoredPayloadScopes(payload RecordPayload, ignores IgnoreRules) error {
	if payload.Type == RecordIgnore {
		return nil
	}
	for _, scope := range allPayloadScopes(payload) {
		if ignores.Matches(scope.Path) {
			return ignoredScopeError(scope)
		}
	}
	return nil
}

func ignoredScopeError(scope SourceScope) error {
	return fmt.Errorf("scope %s is ignored; remove the ignore entry before recording review or endorsement", ScopeString(scope))
}

func ReadRecordPayload(pathName string, stdin []byte) (RecordPayload, error) {
	var data []byte
	var err error
	if pathName == "-" {
		data = stdin
	} else {
		data, err = os.ReadFile(pathName)
		if err != nil {
			return RecordPayload{}, fmt.Errorf("read record JSON: %w", err)
		}
	}
	var payload RecordPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return RecordPayload{}, fmt.Errorf("parse record JSON: %w", err)
	}
	if payload.Session == "" {
		payload.Session = NewSessionID(time.Now().UTC())
	}
	return payload, ValidateRecordPayload(payload)
}

func CanonicalizeRecordPayload(ctx context.Context, ws *Workspace, payload RecordPayload) (RecordPayload, error) {
	if ws.GitDir == "" {
		return payload, nil
	}
	if payload.Head != "" && payload.Head != "WORKTREE" {
		head, err := ws.ResolveRevision(ctx, payload.Head)
		if err != nil {
			return RecordPayload{}, fmt.Errorf("resolve record head: %w", err)
		}
		payload.Head = head
	}
	if payload.Base != "" && payload.Base != "WORKTREE" {
		base, err := ws.ResolveRevision(ctx, payload.Base)
		if err != nil {
			return RecordPayload{}, fmt.Errorf("resolve record base: %w", err)
		}
		payload.Base = base
	}
	return payload, ValidateRecordPayload(payload)
}

func ValidateRecordPayload(payload RecordPayload) error {
	switch payload.Type {
	case RecordReview, RecordEndorsement, RecordWithdrawal:
	case RecordIgnore:
	default:
		return fmt.Errorf("record type must be review, endorsement, withdrawal, or ignore")
	}
	if payload.Head == "" {
		return errors.New("record head is required")
	}
	if payload.Head == "self" {
		return errors.New(`record head "self" is only valid for source-change invalidation trailers`)
	}
	if len(payload.InvalidatedScopes) > 0 {
		return errors.New("invalidatedScopes are only created by vouch record invalidation")
	}
	switch payload.Type {
	case RecordReview:
		if err := validateKnowledgeRecordIdentity(payload); err != nil {
			return err
		}
		if len(payload.ReviewedScopes) == 0 {
			return errors.New("review records require at least one reviewedScopes entry")
		}
		if len(payload.WithdrawnScopes) > 0 || len(payload.IgnoredScopes) > 0 {
			return errors.New("review records may only include reviewedScopes and endorsedScopes")
		}
		if err := validateEndorsedScopesAreReviewed(payload.ReviewedScopes, payload.EndorsedScopes); err != nil {
			return err
		}
	case RecordEndorsement:
		if err := validateKnowledgeRecordIdentity(payload); err != nil {
			return err
		}
		if len(payload.EndorsedScopes) == 0 {
			return errors.New("endorsement records require at least one endorsedScopes entry")
		}
		if len(payload.ReviewedScopes) > 0 || len(payload.WithdrawnScopes) > 0 || len(payload.IgnoredScopes) > 0 {
			return errors.New("endorsement records may only include endorsedScopes")
		}
	case RecordWithdrawal:
		if err := validateKnowledgeRecordIdentity(payload); err != nil {
			return err
		}
		if len(payload.WithdrawnScopes) == 0 {
			return errors.New("withdrawal records require at least one withdrawnScopes entry")
		}
		if len(payload.ReviewedScopes) > 0 || len(payload.EndorsedScopes) > 0 || len(payload.IgnoredScopes) > 0 {
			return errors.New("withdrawal records may only include withdrawnScopes")
		}
	case RecordIgnore:
		if payload.Human != "" || payload.Agent != "" {
			return errors.New("ignore records must not include human or agent metadata")
		}
		if len(payload.IgnoredScopes) == 0 {
			return errors.New("ignore records require at least one ignoredScopes entry")
		}
		if len(payload.ReviewedScopes) > 0 || len(payload.EndorsedScopes) > 0 || len(payload.WithdrawnScopes) > 0 {
			return errors.New("ignore records may only include ignoredScopes")
		}
	}
	for _, ignoredScope := range payload.IgnoredScopes {
		if strings.TrimSpace(ignoredScope) == "" {
			return errors.New("ignored scope must not be empty")
		}
	}
	for _, scope := range allPayloadScopes(payload) {
		if err := validateScopeValue(scope); err != nil {
			return err
		}
	}
	return nil
}

func validateKnowledgeRecordIdentity(payload RecordPayload) error {
	if payload.Type != RecordIgnore {
		if _, err := normalizeHuman(payload.Human); err != nil {
			return err
		}
		if payload.Agent == "" {
			return errors.New("record agent is required; use \"none\" for unaided records")
		}
	}
	return nil
}

func validateEndorsedScopesAreReviewed(reviewed, endorsed []SourceScope) error {
	for _, endorsedScope := range endorsed {
		found := false
		for _, reviewedScope := range reviewed {
			if scopeContains(reviewedScope, endorsedScope) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("endorsed scope %s must be contained in reviewedScopes", ScopeString(endorsedScope))
		}
	}
	return nil
}

func scopeContains(container, item SourceScope) bool {
	return container.Path == item.Path && container.StartLine <= item.StartLine && container.EndLine >= item.EndLine
}

func RenderRecord(payload RecordPayload) (string, error) {
	if err := ValidateRecordPayload(payload); err != nil {
		return "", err
	}
	var lines []string
	lines = append(lines, fmt.Sprintf("vouch record: %s", payload.Type), "")
	if payload.Reason != "" {
		lines = append(lines, payload.Reason, "")
	}
	lines = append(lines, "Vouch-Record: v1")
	lines = append(lines, "Vouch-Type: "+payload.Type)
	if payload.Session != "" {
		lines = append(lines, "Vouch-Session: "+payload.Session)
	}
	if payload.Type != RecordInvalidation && payload.Type != RecordIgnore {
		lines = append(lines, "Vouch-Human: "+payload.Human)
		lines = append(lines, "Vouch-Agent: "+payload.Agent)
	}
	if payload.Base != "" {
		lines = append(lines, "Vouch-Base: "+payload.Base)
	}
	lines = append(lines, "Vouch-Head: "+payload.Head)
	for _, scope := range payload.ReviewedScopes {
		lines = append(lines, fmt.Sprintf("Vouch-Reviewed-Scope: %s %s", ScopeString(scope), scope.Hash))
	}
	for _, scope := range payload.EndorsedScopes {
		lines = append(lines, fmt.Sprintf("Vouch-Endorsed-Scope: %s %s", ScopeString(scope), scope.Hash))
	}
	for _, scope := range payload.WithdrawnScopes {
		lines = append(lines, fmt.Sprintf("Vouch-Withdrawn-Scope: %s %s", ScopeString(scope), scope.Hash))
	}
	for _, scope := range payload.InvalidatedScopes {
		lines = append(lines, fmt.Sprintf("Vouch-Invalidated-Scope: %s#L%d-L%d old=%s new=%s", scope.Path, scope.StartLine, scope.EndLine, scope.OldHash, scope.NewHash))
	}
	for _, scope := range payload.IgnoredScopes {
		lines = append(lines, "Vouch-Ignored-Scope: "+scope)
	}
	if payload.Reason != "" {
		lines = append(lines, "Vouch-Reason: "+payload.Reason)
	}
	return strings.Join(lines, "\n") + "\n", nil
}

func AttachRecord(ctx context.Context, ws *Workspace, mode, message string) (string, error) {
	if mode == "" {
		mode = AttachEmptyCommit
	}
	if !ValidAttachMode(mode) {
		return "", fmt.Errorf("invalid attach mode %q", mode)
	}
	if mode == AttachPrint {
		return message, nil
	}
	if err := ws.RequireGit(); err != nil {
		return "", err
	}
	file, err := os.CreateTemp("", "vouch-record-*.txt")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	if _, err := file.WriteString(message); err != nil {
		file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	switch mode {
	case AttachEmptyCommit:
		return ws.Git(ctx, "commit", "--allow-empty", "-F", file.Name())
	case AttachAmend:
		current, err := ws.Git(ctx, "log", "-1", "--format=%B")
		if err != nil {
			return "", err
		}
		combined := strings.TrimRight(current, "\n") + "\n\n" + message
		if err := os.WriteFile(file.Name(), []byte(combined), 0o600); err != nil {
			return "", err
		}
		return ws.Git(ctx, "commit", "--amend", "-F", file.Name())
	default:
		return "", fmt.Errorf("invalid attach mode %q", mode)
	}
}

func AppendInvalidationTrailers(ctx context.Context, ws *Workspace, cfg Config, commitMsgPath, base, head string) (int, error) {
	if commitMsgPath == "" {
		return 0, errors.New("--commit-msg is required")
	}
	if base == "" {
		base = "HEAD"
	}
	if head == "" {
		head = "self"
	}
	resolvedBase, err := ws.ResolveRevision(ctx, base)
	if err != nil {
		return 0, err
	}
	diff, err := ws.Git(ctx, "diff", "--cached", "--unified=0", "--no-ext-diff")
	if err != nil {
		return 0, fmt.Errorf("read staged diff: %w", err)
	}
	hunks := parseDiffHunks(diff)
	if len(hunks) == 0 {
		return 0, nil
	}
	ignores, _, err := LoadIgnore(filepath.Join(ws.Root, IgnoreFileName))
	if err != nil {
		return 0, err
	}
	var invalidations []Invalidation
	for _, hunk := range hunks {
		if hunk.NewCount == 0 || !includeFile(hunk.Path, "", Policy{Name: "defaults", Thresholds: cfg.Defaults}, "defaults") || ignores.Matches(hunk.Path) {
			continue
		}
		oldHash := "none"
		if hunk.OldCount > 0 {
			if lines, err := ws.ReadFile(ctx, resolvedBase, hunk.Path); err == nil && hunk.OldStart <= len(lines) {
				end := min(hunk.OldStart+hunk.OldCount-1, len(lines))
				if hash, err := HashLines(lines, hunk.OldStart, end); err == nil {
					oldHash = hash
				}
			}
		}
		newHash := "none"
		if lines, err := ws.ReadStagedFile(ctx, hunk.Path); err == nil && hunk.NewStart <= len(lines) {
			end := min(hunk.NewStart+hunk.NewCount-1, len(lines))
			if hash, err := HashLines(lines, hunk.NewStart, end); err == nil {
				newHash = hash
			}
		}
		invalidations = append(invalidations, Invalidation{
			Path: hunk.Path, StartLine: hunk.NewStart, EndLine: hunk.NewStart + hunk.NewCount - 1, OldHash: oldHash, NewHash: newHash,
		})
	}
	if len(invalidations) == 0 {
		return 0, nil
	}
	payload := RecordPayload{
		Type:              RecordInvalidation,
		Base:              resolvedBase,
		Head:              head,
		InvalidatedScopes: invalidations,
		Session:           NewSessionID(time.Now().UTC()),
	}
	message, err := RenderInvalidationTrailers(payload)
	if err != nil {
		return 0, err
	}
	fullPath := commitMsgPath
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(ws.Root, fullPath)
	}
	file, err := os.OpenFile(fullPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return 0, fmt.Errorf("open commit message: %w", err)
	}
	defer file.Close()
	if _, err := file.WriteString("\n" + message); err != nil {
		return 0, err
	}
	return len(invalidations), nil
}

func RenderInvalidationTrailers(payload RecordPayload) (string, error) {
	if payload.Type != RecordInvalidation {
		return "", errors.New("payload is not an invalidation record")
	}
	var lines []string
	lines = append(lines, "Vouch-Record: v1")
	lines = append(lines, "Vouch-Type: invalidation")
	if payload.Session != "" {
		lines = append(lines, "Vouch-Session: "+payload.Session)
	}
	if payload.Base != "" {
		lines = append(lines, "Vouch-Base: "+payload.Base)
	}
	lines = append(lines, "Vouch-Head: "+payload.Head)
	for _, scope := range payload.InvalidatedScopes {
		lines = append(lines, fmt.Sprintf("Vouch-Invalidated-Scope: %s#L%d-L%d old=%s new=%s", scope.Path, scope.StartLine, scope.EndLine, scope.OldHash, scope.NewHash))
	}
	return strings.Join(lines, "\n") + "\n", nil
}

func NewSessionID(now time.Time) string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return now.Format("20060102T150405Z")
	}
	return now.Format("20060102T150405Z") + "-" + hex.EncodeToString(b[:])
}

func allPayloadScopes(payload RecordPayload) []SourceScope {
	total := len(payload.ReviewedScopes) + len(payload.EndorsedScopes) + len(payload.WithdrawnScopes)
	scopes := make([]SourceScope, 0, total)
	scopes = append(scopes, payload.ReviewedScopes...)
	scopes = append(scopes, payload.EndorsedScopes...)
	scopes = append(scopes, payload.WithdrawnScopes...)
	slices.SortFunc(scopes, func(a, b SourceScope) int {
		if a.Path != b.Path {
			return strings.Compare(a.Path, b.Path)
		}
		if a.StartLine != b.StartLine {
			return a.StartLine - b.StartLine
		}
		return a.EndLine - b.EndLine
	})
	return scopes
}

func validateScopeValue(scope SourceScope) error {
	if scope.Path == "" {
		return errors.New("scope path is required")
	}
	if scope.StartLine < 1 || scope.EndLine < scope.StartLine {
		return fmt.Errorf("invalid line range for %s", scope.Path)
	}
	if scope.Hash == "" {
		return fmt.Errorf("scope %s is missing hash", ScopeString(scope))
	}
	if !strings.HasPrefix(scope.Hash, "sha256:") {
		return fmt.Errorf("scope %s hash must start with sha256:", ScopeString(scope))
	}
	return nil
}
