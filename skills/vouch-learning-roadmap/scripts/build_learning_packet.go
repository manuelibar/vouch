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
	Head   string            `json:"head"`
	Policy string            `json:"policy"`
	Scope  string            `json:"scope"`
	Meta   map[string]string `json:"meta"`
	Scopes []reportScope     `json:"scopes"`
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

type learningNode struct {
	ID        string
	Title     string
	Path      string
	StartLine int
	EndLine   int
	Hash      string
	State     string
	Priority  int
	Policies  []string
	Reviewers []string
	Endorsers []string
}

func (n learningNode) Scope() string {
	return fmt.Sprintf("%s#L%d-L%d", n.Path, n.StartLine, n.EndLine)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	var reportPath, outPath, person, title string
	var limit int
	var force bool

	fs := flag.NewFlagSet("build_learning_packet", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.StringVar(&reportPath, "report", "", "Path to vouch report JSON.")
	fs.StringVar(&outPath, "out", "", "Output packet directory.")
	fs.StringVar(&person, "person", "", "Target person. Defaults to report meta.person.")
	fs.StringVar(&title, "title", "VOUCH Learning Roadmap", "Packet title.")
	fs.IntVar(&limit, "limit", 25, "Maximum learning nodes.")
	fs.BoolVar(&force, "force", false, "Replace an existing output directory.")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return nil
	} else if err != nil {
		return err
	}
	if reportPath == "" || outPath == "" {
		return errors.New("--report and --out are required")
	}

	rep, err := readReport(reportPath)
	if err != nil {
		return err
	}
	if person == "" {
		person = rep.Meta["person"]
	}
	if person == "" {
		person = "unknown person"
	}
	nodes, err := selectLearningNodes(rep, limit)
	if err != nil {
		return err
	}
	if err := writePacket(outPath, title, person, rep, nodes, force); err != nil {
		return err
	}
	return printJSON(os.Stdout, map[string]any{
		"packet": outPath,
		"nodes":  len(nodes),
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

func selectLearningNodes(rep report, limit int) ([]learningNode, error) {
	var nodes []learningNode
	for _, scope := range rep.Scopes {
		if scope.Ignored {
			continue
		}
		state := scope.State
		if state == "" {
			state = "unknown/unreviewed"
		}
		if state == "endorsed" {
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
		priority := 1
		if state == "unknown/unreviewed" {
			priority = 0
		}
		nodes = append(nodes, learningNode{
			Title:     titleFor(scope.Path, scope.StartLine, scope.EndLine, state),
			Path:      scope.Path,
			StartLine: scope.StartLine,
			EndLine:   scope.EndLine,
			Hash:      scope.Hash,
			State:     state,
			Priority:  priority,
			Policies:  sortedStrings(scope.Policies),
			Reviewers: sortedStrings(scope.Reviewers),
			Endorsers: sortedStrings(scope.Endorsers),
		})
	}
	slices.SortFunc(nodes, func(a, b learningNode) int {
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

func writePacket(outPath, title, person string, rep report, nodes []learningNode, force bool) error {
	if _, err := os.Stat(outPath); err == nil {
		if !force {
			return fmt.Errorf("%s already exists; pass --force to replace it", outPath)
		}
		if err := os.RemoveAll(outPath); err != nil {
			return fmt.Errorf("replace output directory: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("inspect output directory: %w", err)
	}
	refDir := filepath.Join(outPath, "references")
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		return fmt.Errorf("create references directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(outPath, "SKILL.md"), []byte(renderSkill(title, person, rep, nodes)), 0o644); err != nil {
		return fmt.Errorf("write packet skill: %w", err)
	}
	for i, node := range nodes {
		filename := fmt.Sprintf("%02d-%s-l%d-%d.md", i+1, slug(node.Path), node.StartLine, node.EndLine)
		if err := os.WriteFile(filepath.Join(refDir, filename), []byte(renderReference(node, person)), 0o644); err != nil {
			return fmt.Errorf("write reference %s: %w", filename, err)
		}
	}
	return writeJSON(filepath.Join(outPath, "plan.json"), map[string]any{
		"version": 1,
		"kind":    "vouch.learning_packet",
		"person":  person,
		"head":    rep.Head,
		"policy":  rep.Policy,
		"scope":   rep.Scope,
		"nodes":   learningNodesJSON(nodes),
	})
}

func renderSkill(title, person string, rep report, nodes []learningNode) string {
	var lines []string
	lines = append(lines,
		"---",
		"name: "+slug(title),
		"description: Learning packet for "+person+" generated from VOUCH report JSON.",
		"---",
		"",
		"# "+title,
		"",
		"Target person: "+person,
		"Head: "+rep.Head,
		"Policy: "+rep.Policy,
		"Scope: "+rep.Scope,
		"",
		"## Ordered Nodes",
		"",
	)
	if len(nodes) == 0 {
		lines = append(lines, "No unknown or reviewed scopes were selected.")
	}
	for i, node := range nodes {
		filename := fmt.Sprintf("references/%02d-%s-l%d-%d.md", i+1, slug(node.Path), node.StartLine, node.EndLine)
		lines = append(lines, fmt.Sprintf("%d. [%s](%s)", i+1, node.Title, filename))
	}
	lines = append(lines,
		"",
		"## Stop Conditions",
		"",
		"- Stop when the human cannot explain the scope behavior back.",
		"- Stop when evidence commands fail or contradict the explanation.",
		"- Re-run `vouch report --format json --no-fail` if records or source changed.",
		"",
		"## Evidence Expectations",
		"",
		"- Use exact source ranges and hashes from each reference.",
		"- Run the suggested evidence commands before endorsement.",
		"- Record review or endorsement only after explicit human confirmation.",
		"",
	)
	return strings.Join(lines, "\n")
}

func renderReference(node learningNode, person string) string {
	suggested := "endorsement"
	if node.State == "unknown/unreviewed" {
		suggested = "review"
	}
	return strings.Join([]string{
		"# " + node.Title,
		"",
		"Source:",
		fmt.Sprintf("- %s %s", node.Scope(), node.Hash),
		"",
		"Current State:",
		"- " + node.State,
		"- policies: " + fallbackJoin(node.Policies, "defaults"),
		"- reviewers: " + fallbackJoin(node.Reviewers, "none"),
		"- endorsers: " + fallbackJoin(node.Endorsers, "none"),
		"",
		"Prerequisites:",
		"- None inferred automatically; inspect local dependencies before endorsement.",
		"",
		"Learning Goals:",
		"- Explain what this scope does.",
		"- Explain how this scope is reached from relevant entrypoints.",
		"- Identify tests or commands that exercise the behavior.",
		"",
		"Evidence Commands:",
		"- git show HEAD -- " + node.Path,
		"- vouch report --format json --no-fail",
		"",
		"Suggested Record:",
		fmt.Sprintf("`vouch record %s --human %q --scope %s --attach empty-commit`", suggested, person, node.Scope()),
		"",
	}, "\n")
}

func learningNodesJSON(nodes []learningNode) []map[string]any {
	out := make([]map[string]any, 0, len(nodes))
	for i, node := range nodes {
		commandType := "endorsement"
		if node.State == "unknown/unreviewed" {
			commandType = "review"
		}
		out = append(out, map[string]any{
			"id":    node.ID,
			"order": i + 1,
			"title": node.Title,
			"source": map[string]any{
				"path":      node.Path,
				"startLine": node.StartLine,
				"endLine":   node.EndLine,
				"hash":      node.Hash,
			},
			"state":            node.State,
			"policies":         node.Policies,
			"reviewers":        node.Reviewers,
			"endorsers":        node.Endorsers,
			"suggestedCommand": fmt.Sprintf("vouch record %s --scope %s --attach empty-commit", commandType, node.Scope()),
		})
	}
	return out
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

func fallbackJoin(values []string, fallback string) string {
	if len(values) == 0 {
		return fallback
	}
	return strings.Join(values, ", ")
}

func titleFor(path string, start, end int, state string) string {
	return fmt.Sprintf("%s L%d-L%d (%s)", filepath.Base(path), start, end, state)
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
