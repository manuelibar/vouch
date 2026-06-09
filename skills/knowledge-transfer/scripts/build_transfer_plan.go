package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type report struct {
	Head         string            `json:"head"`
	Policy       string            `json:"policy"`
	Scope        string            `json:"scope"`
	Meta         map[string]string `json:"meta"`
	Scopes       []reportScope     `json:"scopes"`
	StaleRecords []map[string]any  `json:"staleRecords"`
}

type reportScope struct {
	Path      string   `json:"path"`
	StartLine int      `json:"startLine"`
	EndLine   int      `json:"endLine"`
	Hash      string   `json:"hash"`
	State     string   `json:"state"`
	Ignored   bool     `json:"ignored"`
	Policies  []string `json:"policies"`
	Reviewers []string `json:"reviewers"`
	Endorsers []string `json:"endorsers"`
}

type transferNode struct {
	ID              string
	Path            string
	StartLine       int
	EndLine         int
	Hash            string
	SourceState     string
	TargetState     string
	Priority        int
	Policies        []string
	SourceEndorsers []string
	TargetReviewers []string
	TargetEndorsers []string
}

type scopeKey struct {
	Path      string
	StartLine int
	EndLine   int
}

func (n transferNode) Scope() string {
	return fmt.Sprintf("%s#L%d-L%d", n.Path, n.StartLine, n.EndLine)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var sourceReportPath, targetReportPath, sourcePerson, targetPerson, outPath, format string
	var limit int

	fs := flag.NewFlagSet("build_transfer_plan", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&sourceReportPath, "source-report", "", "Source person's vouch report JSON.")
	fs.StringVar(&targetReportPath, "target-report", "", "Target person's vouch report JSON.")
	fs.StringVar(&sourcePerson, "source", "", "Source person. Defaults to source report meta.person.")
	fs.StringVar(&targetPerson, "target", "", "Target person. Defaults to target report meta.person.")
	fs.StringVar(&outPath, "out", "", "Output JSON or Markdown path.")
	fs.StringVar(&format, "format", "json", "json or markdown")
	fs.IntVar(&limit, "limit", 50, "Maximum transfer nodes.")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if sourceReportPath == "" || targetReportPath == "" || outPath == "" {
		return errors.New("--source-report, --target-report, and --out are required")
	}
	if format != "json" && format != "markdown" {
		return errors.New("--format must be json or markdown")
	}

	sourceReport, err := readReport(sourceReportPath)
	if err != nil {
		return err
	}
	targetReport, err := readReport(targetReportPath)
	if err != nil {
		return err
	}
	if sourcePerson == "" {
		sourcePerson = sourceReport.Meta["person"]
	}
	if sourcePerson == "" {
		sourcePerson = "source"
	}
	if targetPerson == "" {
		targetPerson = targetReport.Meta["person"]
	}
	if targetPerson == "" {
		targetPerson = "target"
	}
	nodes, err := selectTransferNodes(sourceReport, targetReport, sourcePerson, targetPerson, limit)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if format == "json" {
		if err := writeJSON(outPath, renderPlanJSON(sourceReport, targetReport, sourcePerson, targetPerson, nodes)); err != nil {
			return err
		}
	} else {
		if err := os.WriteFile(outPath, []byte(renderMarkdown(sourceReport, targetReport, sourcePerson, targetPerson, nodes)), 0o644); err != nil {
			return fmt.Errorf("write transfer plan: %w", err)
		}
	}
	return printJSON(os.Stdout, map[string]any{
		"plan":  outPath,
		"nodes": len(nodes),
	})
}

func readReport(path string) (report, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return report{}, fmt.Errorf("read report JSON: %w", err)
	}
	var rep report
	if err := json.Unmarshal(data, &rep); err != nil {
		return report{}, fmt.Errorf("parse report JSON: %w", err)
	}
	return rep, nil
}

func selectTransferNodes(sourceReport, targetReport report, sourcePerson, targetPerson string, limit int) ([]transferNode, error) {
	if sourceReport.Head != targetReport.Head {
		return nil, errors.New("source and target reports must use the same head")
	}
	sourceScopes := indexScopes(sourceReport)
	targetScopes := indexScopes(targetReport)
	var nodes []transferNode
	for key, sourceScope := range sourceScopes {
		if sourceScope.Ignored {
			continue
		}
		targetScope, ok := targetScopes[key]
		if !ok || targetScope.Ignored {
			continue
		}
		sourceState := defaultState(sourceScope.State)
		targetState := defaultState(targetScope.State)
		sourceEndorsers := sortedStrings(sourceScope.Endorsers)
		targetReviewers := sortedStrings(targetScope.Reviewers)
		targetEndorsers := sortedStrings(targetScope.Endorsers)
		sourceHasKnowledge := sourceState == "endorsed" || slices.Contains(sourceEndorsers, sourcePerson)
		targetNeedsTransfer := targetState != "endorsed" && !slices.Contains(targetEndorsers, targetPerson)
		if !sourceHasKnowledge || !targetNeedsTransfer {
			continue
		}
		nodes = append(nodes, transferNode{
			Path:            key.Path,
			StartLine:       key.StartLine,
			EndLine:         key.EndLine,
			Hash:            sourceScope.Hash,
			SourceState:     sourceState,
			TargetState:     targetState,
			Priority:        priorityFor(targetState, len(sourceEndorsers)),
			Policies:        sortedStrings(sourceScope.Policies),
			SourceEndorsers: sourceEndorsers,
			TargetReviewers: targetReviewers,
			TargetEndorsers: targetEndorsers,
		})
	}
	slices.SortFunc(nodes, func(a, b transferNode) int {
		if a.Priority != b.Priority {
			return a.Priority - b.Priority
		}
		if a.Path != b.Path {
			return strings.Compare(a.Path, b.Path)
		}
		if a.StartLine != b.StartLine {
			return a.StartLine - b.StartLine
		}
		return a.EndLine - b.EndLine
	})
	if limit < 0 {
		limit = 0
	}
	if len(nodes) > limit {
		nodes = nodes[:limit]
	}
	for i := range nodes {
		nodes[i].ID = fmt.Sprintf("%02d-%s-l%d-%d", i+1, slug(nodes[i].Path), nodes[i].StartLine, nodes[i].EndLine)
	}
	return nodes, nil
}

func indexScopes(rep report) map[scopeKey]reportScope {
	indexed := make(map[scopeKey]reportScope, len(rep.Scopes))
	for _, scope := range rep.Scopes {
		if scope.Path == "" || scope.StartLine == 0 || scope.EndLine == 0 {
			continue
		}
		indexed[scopeKey{Path: scope.Path, StartLine: scope.StartLine, EndLine: scope.EndLine}] = scope
	}
	return indexed
}

func defaultState(state string) string {
	if state == "" {
		return "unknown/unreviewed"
	}
	return state
}

func priorityFor(targetState string, sourceEndorsers int) int {
	if targetState == "unknown/unreviewed" && sourceEndorsers == 1 {
		return 0
	}
	if targetState == "unknown/unreviewed" {
		return 1
	}
	if targetState == "reviewed" {
		return 2
	}
	return 3
}

func renderPlanJSON(sourceReport, targetReport report, sourcePerson, targetPerson string, nodes []transferNode) map[string]any {
	return map[string]any{
		"version":            1,
		"kind":               "vouch.transfer_plan",
		"head":               sourceReport.Head,
		"policy":             sourceReport.Policy,
		"scope":              sourceReport.Scope,
		"source":             sourcePerson,
		"target":             targetPerson,
		"nodes":              transferNodesJSON(nodes, targetPerson),
		"sourceStaleRecords": sourceReport.StaleRecords,
		"targetStaleRecords": targetReport.StaleRecords,
	}
}

func transferNodesJSON(nodes []transferNode, targetPerson string) []map[string]any {
	out := make([]map[string]any, 0, len(nodes))
	for i, node := range nodes {
		out = append(out, map[string]any{
			"id":    node.ID,
			"order": i + 1,
			"source": map[string]any{
				"path":      node.Path,
				"startLine": node.StartLine,
				"endLine":   node.EndLine,
				"hash":      node.Hash,
			},
			"scope":            node.Scope(),
			"sourceState":      node.SourceState,
			"targetState":      node.TargetState,
			"policies":         node.Policies,
			"sourceEndorsers":  node.SourceEndorsers,
			"targetReviewers":  node.TargetReviewers,
			"targetEndorsers":  node.TargetEndorsers,
			"suggestedCommand": fmt.Sprintf("vouch record endorsement --human %q --scope %s --attach empty-commit", targetPerson, node.Scope()),
		})
	}
	return out
}

func renderMarkdown(sourceReport, targetReport report, sourcePerson, targetPerson string, nodes []transferNode) string {
	var lines []string
	lines = append(lines,
		"# VOUCH Transfer Plan",
		"",
		"Source: "+sourcePerson,
		"Target: "+targetPerson,
		"Head: "+sourceReport.Head,
		"Policy: "+sourceReport.Policy,
		"Scope: "+sourceReport.Scope,
		"",
		"| Order | Scope | Source | Target | Why | Suggested Command |",
		"| ---: | --- | --- | --- | --- | --- |",
	)
	for i, node := range nodes {
		why := "source endorsed, target not endorsed"
		if len(node.SourceEndorsers) == 1 {
			why = "single-person silo"
		}
		command := fmt.Sprintf("vouch record endorsement --human %q --scope %s --attach empty-commit", targetPerson, node.Scope())
		lines = append(lines, fmt.Sprintf("| %d | `%s` | %s | %s | %s | `%s` |", i+1, node.Scope(), node.SourceState, node.TargetState, why, command))
	}
	if len(nodes) == 0 {
		lines = append(lines, "|  | No transfer nodes selected. |  |  |  |  |")
	}
	lines = append(lines, "")
	if len(sourceReport.StaleRecords) > 0 || len(targetReport.StaleRecords) > 0 {
		lines = append(lines,
			"## Stale Records",
			"",
			"Re-run review or endorsement for stale records before treating them as current knowledge.",
			"",
		)
	}
	return strings.Join(lines, "\n")
}

func sortedStrings(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	slices.Sort(out)
	return out
}

var slugRE = regexp.MustCompile(`[^a-z0-9-]+`)
var dashRE = regexp.MustCompile(`-+`)

func slug(value string) string {
	value = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(value, "/", "-"), "_", "-"))
	value = slugRE.ReplaceAllString(value, "-")
	value = strings.Trim(dashRE.ReplaceAllString(value, "-"), "-")
	if value == "" {
		return "vouch-node"
	}
	return value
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
