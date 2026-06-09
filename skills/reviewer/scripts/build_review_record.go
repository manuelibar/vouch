package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

type stringList []string

func (s *stringList) String() string {
	return fmt.Sprint([]string(*s))
}

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

type scopeResult struct {
	Base   string          `json:"base,omitempty"`
	Head   string          `json:"head"`
	Scopes []resolvedScope `json:"scopes"`
}

type resolvedScope struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Hash      string `json:"hash"`
	Ignored   bool   `json:"ignored,omitempty"`
}

type recordPayload struct {
	Type           string        `json:"type"`
	Human          string        `json:"human"`
	Agent          string        `json:"agent"`
	Base           string        `json:"base,omitempty"`
	Head           string        `json:"head"`
	ReviewedScopes []recordScope `json:"reviewedScopes"`
	EndorsedScopes []recordScope `json:"endorsedScopes,omitempty"`
	Reason         string        `json:"reason,omitempty"`
}

type recordScope struct {
	Path      string `json:"path"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Hash      string `json:"hash"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var scopesPath, outPath, human, agent, reason string
	var endorsedScopes stringList
	var endorseAll bool

	fs := flag.NewFlagSet("build_review_record", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&scopesPath, "scopes", "", "Path to vouch scope resolve JSON.")
	fs.StringVar(&outPath, "out", "", "Output record payload JSON.")
	fs.StringVar(&human, "human", "", `Human identity as "Name <email>".`)
	fs.StringVar(&agent, "agent", "", `Agent metadata, or "none" for unaided records.`)
	fs.Var(&endorsedScopes, "endorsed-scope", "Scope string to endorse, e.g. path.go#L1-L4. Repeatable.")
	fs.BoolVar(&endorseAll, "endorse-all", false, "Put every non-ignored resolved scope in endorsedScopes.")
	fs.StringVar(&reason, "reason", "", "Optional note for the record body.")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if scopesPath == "" || outPath == "" || human == "" || agent == "" {
		return errors.New("--scopes, --out, --human, and --agent are required")
	}

	result, err := readScopeResult(scopesPath)
	if err != nil {
		return err
	}
	reviewed, err := nonIgnoredScopes(result)
	if err != nil {
		return err
	}
	endorsed, err := selectEndorsed(reviewed, endorsedScopes, endorseAll)
	if err != nil {
		return err
	}
	payload := recordPayload{
		Type:           "review",
		Human:          human,
		Agent:          agent,
		Base:           result.Base,
		Head:           result.Head,
		ReviewedScopes: reviewed,
		EndorsedScopes: endorsed,
		Reason:         reason,
	}
	if err := writeJSON(outPath, payload); err != nil {
		return err
	}
	return printJSON(os.Stdout, map[string]any{
		"payload":        outPath,
		"reviewedScopes": len(reviewed),
		"endorsedScopes": len(endorsed),
	})
}

func readScopeResult(path string) (scopeResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return scopeResult{}, fmt.Errorf("read scope JSON: %w", err)
	}
	var result scopeResult
	if err := json.Unmarshal(data, &result); err != nil {
		return scopeResult{}, fmt.Errorf("parse scope JSON: %w", err)
	}
	if result.Head == "" {
		return scopeResult{}, errors.New("missing string field 'head'")
	}
	return result, nil
}

func nonIgnoredScopes(result scopeResult) ([]recordScope, error) {
	var scopes []recordScope
	for _, scope := range result.Scopes {
		if scope.Ignored {
			continue
		}
		if scope.Path == "" {
			return nil, errors.New("scope is missing string field 'path'")
		}
		if scope.StartLine == 0 {
			return nil, errors.New("scope is missing integer field 'startLine'")
		}
		if scope.EndLine == 0 {
			return nil, errors.New("scope is missing integer field 'endLine'")
		}
		if scope.Hash == "" {
			return nil, errors.New("scope is missing string field 'hash'")
		}
		scopes = append(scopes, recordScope{
			Path:      scope.Path,
			StartLine: scope.StartLine,
			EndLine:   scope.EndLine,
			Hash:      scope.Hash,
		})
	}
	return scopes, nil
}

func selectEndorsed(scopes []recordScope, requested []string, endorseAll bool) ([]recordScope, error) {
	if endorseAll && len(requested) > 0 {
		return nil, errors.New("use either --endorse-all or --endorsed-scope, not both")
	}
	if endorseAll {
		return slices.Clone(scopes), nil
	}
	if len(requested) == 0 {
		return nil, nil
	}
	indexed := make(map[string]recordScope, len(scopes))
	for _, scope := range scopes {
		indexed[scopeString(scope)] = scope
	}
	var missing []string
	for _, item := range requested {
		if _, ok := indexed[item]; !ok {
			missing = append(missing, item)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return nil, fmt.Errorf("endorsed scope was not resolved or is ignored: %s", joinComma(missing))
	}
	slices.Sort(requested)
	endorsed := make([]recordScope, 0, len(requested))
	for _, item := range requested {
		endorsed = append(endorsed, indexed[item])
	}
	return endorsed, nil
}

func scopeString(scope recordScope) string {
	return fmt.Sprintf("%s#L%d-L%d", scope.Path, scope.StartLine, scope.EndLine)
}

func joinComma(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ", "
		}
		out += value
	}
	return out
}

func writeJSON(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create output JSON: %w", err)
	}
	defer file.Close()
	return printJSON(file, value)
}

func printJSON(file *os.File, value any) error {
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}
