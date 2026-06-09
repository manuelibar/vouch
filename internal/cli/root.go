package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/manuelibar/vouch/internal/vouch"
	"github.com/spf13/cobra"
)

type App struct {
	root   *cobra.Command
	in     io.Reader
	out    io.Writer
	errOut io.Writer
	opts   globalOptions
}

type globalOptions struct {
	repo   string
	human  string
	config string
	format string
}

func New(in io.Reader, out, errOut io.Writer) *App {
	app := &App{in: in, out: out, errOut: errOut}
	root := &cobra.Command{
		Use:           "vouch",
		Short:         "Track line-level human knowledge coverage with Git trailers",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&app.opts.repo, "repo", "", "repository root")
	root.PersistentFlags().StringVar(&app.opts.human, "human", "", `human identity as "Name <email>"`)
	root.PersistentFlags().StringVar(&app.opts.config, "config", "", "path to .vouch.yaml")
	root.PersistentFlags().StringVar(&app.opts.format, "format", "", "output format")
	root.SetIn(in)
	root.SetOut(out)
	root.SetErr(errOut)
	root.AddCommand(app.initCmd())
	root.AddCommand(app.configCmd())
	root.AddCommand(app.scopeCmd())
	root.AddCommand(app.recordCmd())
	root.AddCommand(app.reportCmd())
	root.AddCommand(app.ignoreCmd())
	app.root = root
	return app
}

func (a *App) Execute() error {
	if err := a.root.Execute(); err != nil {
		fmt.Fprintln(a.errOut, "vouch:", err)
		return err
	}
	return nil
}

type env struct {
	ctx     context.Context
	ws      *vouch.Workspace
	cfg     vouch.Config
	hasCfg  bool
	ignores vouch.IgnoreRules
}

func (a *App) load() (env, error) {
	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		return env{}, err
	}
	ws, err := vouch.OpenWorkspace(ctx, cwd, a.opts.repo, a.opts.config)
	if err != nil {
		return env{}, err
	}
	cfg, hasCfg, err := vouch.LoadConfig(ws.ConfigPath)
	if err != nil {
		return env{}, err
	}
	ignores, _, err := vouch.LoadIgnore(pathInRepo(ws, vouch.IgnoreFileName))
	if err != nil {
		return env{}, err
	}
	patterns, err := vouch.CurrentIgnorePatterns(ctx, ws, ignores)
	if err != nil {
		return env{}, err
	}
	ignores = vouch.IgnoreRules{Patterns: patterns}
	return env{ctx: ctx, ws: ws, cfg: cfg, hasCfg: hasCfg, ignores: ignores}, nil
}

func (a *App) initCmd() *cobra.Command {
	var opts vouch.InitOptions
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create or repair VOUCH repository files and hooks",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			result, err := vouch.InitWorkspace(loaded.ctx, loaded.ws, opts)
			if err != nil {
				return err
			}
			for _, action := range result.Actions {
				fmt.Fprintln(a.out, action)
			}
			for _, warning := range result.Warnings {
				fmt.Fprintln(a.out, "warning:", warning)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&opts.NoHooks, "no-hooks", false, "skip managed commit-msg hook installation")
	cmd.Flags().BoolVar(&opts.Repair, "repair", false, "repair missing or outdated VOUCH-managed files")
	return cmd
}

func (a *App) configCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "config", Short: "Manage VOUCH configuration"}
	identity := &cobra.Command{Use: "identity", Short: "Manage human identity defaults"}
	var name, email string
	set := &cobra.Command{
		Use:   "set",
		Short: "Set default human identity in .vouch.yaml",
		RunE: func(cmd *cobra.Command, args []string) error {
			if name == "" || email == "" {
				return fmt.Errorf("--name and --email are required")
			}
			loaded, err := a.load()
			if err != nil {
				return err
			}
			loaded.cfg.Identity = vouch.Identity{Name: name, Email: email}
			if err := vouch.SaveConfig(loaded.ws.ConfigPath, loaded.cfg); err != nil {
				return err
			}
			fmt.Fprintln(a.out, "updated identity")
			return nil
		},
	}
	set.Flags().StringVar(&name, "name", "", "human display name")
	set.Flags().StringVar(&email, "email", "", "human email")
	show := &cobra.Command{
		Use:   "show",
		Short: "Show resolved human identity",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			gitName, gitEmail := loaded.ws.GitIdentity(loaded.ctx)
			human, err := vouch.ResolveIdentity(a.opts.human, loaded.cfg, gitName, gitEmail)
			if err != nil {
				return err
			}
			fmt.Fprintln(a.out, human)
			return nil
		},
	}
	identity.AddCommand(set, show)
	policy := &cobra.Command{Use: "policy", Short: "Inspect policies"}
	policy.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List configured policies",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			return a.printPolicies(loaded.cfg)
		},
	})
	validate := &cobra.Command{
		Use:   "validate",
		Short: "Validate VOUCH config, ignore rules, and hook state",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			issues := vouch.ValidateWorkspace(loaded.ctx, loaded.ws, loaded.cfg)
			if len(issues) == 0 {
				fmt.Fprintln(a.out, "valid")
				return nil
			}
			for _, issue := range issues {
				fmt.Fprintln(a.out, "invalid:", issue)
			}
			return fmt.Errorf("validation failed")
		},
	}
	cmd.AddCommand(identity, policy, validate)
	return cmd
}

func (a *App) scopeCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "scope", Short: "Resolve source scopes"}
	var opts vouch.ResolveOptions
	resolve := &cobra.Command{
		Use:   "resolve",
		Short: "Resolve selectors into canonical line ranges and hashes",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			result, err := vouch.ResolveScopes(loaded.ctx, loaded.ws, loaded.cfg, loaded.ignores, opts)
			if err != nil {
				return err
			}
			return a.printScopes(result)
		},
	}
	resolve.Flags().StringVar(&opts.Scope, "scope", "", "explicit source scope path#Lstart-Lend")
	resolve.Flags().StringVar(&opts.Base, "base", "", "base revision")
	resolve.Flags().StringVar(&opts.Head, "head", "", "head revision")
	resolve.Flags().StringVar(&opts.Branch, "branch", "", "branch name used as base when --base is omitted")
	resolve.Flags().StringVar(&opts.Path, "path", "", "path or Git-style glob")
	resolve.Flags().StringVar(&opts.Lines, "lines", "", "line range start:end")
	resolve.Flags().StringVar(&opts.Policy, "policy", "", "policy name")
	cmd.AddCommand(resolve)
	return cmd
}

func (a *App) recordCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "record", Short: "Create VOUCH Git trailer records"}
	cmd.AddCommand(a.directRecordCmd("review"))
	cmd.AddCommand(a.directRecordCmd("endorsement"))
	cmd.AddCommand(a.directRecordCmd("withdrawal"))
	cmd.AddCommand(a.recordCreateCmd())
	cmd.AddCommand(a.recordInvalidationCmd())
	return cmd
}

func (a *App) directRecordCmd(recordType string) *cobra.Command {
	var opts vouch.DirectRecordOptions
	var attach string
	opts.Type = recordType
	cmd := &cobra.Command{
		Use:   recordType,
		Short: "Create a " + recordType + " record",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			opts.Human = a.opts.human
			payload, err := vouch.BuildDirectRecord(loaded.ctx, loaded.ws, loaded.cfg, loaded.ignores, opts)
			if err != nil {
				return err
			}
			payload, err = vouch.CanonicalizeRecordPayload(loaded.ctx, loaded.ws, payload)
			if err != nil {
				return err
			}
			if err := vouch.RejectIgnoredPayloadScopes(payload, loaded.ignores); err != nil {
				return err
			}
			message, err := vouch.RenderRecord(payload)
			if err != nil {
				return err
			}
			mode := attach
			if mode == "" {
				mode = loaded.cfg.Records.DefaultAttach
			}
			out, err := vouch.AttachRecord(loaded.ctx, loaded.ws, mode, message)
			if err != nil {
				return err
			}
			fmt.Fprint(a.out, out)
			if !strings.HasSuffix(out, "\n") {
				fmt.Fprintln(a.out)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Scope, "scope", "", "explicit source scope path#Lstart-Lend")
	cmd.Flags().StringVar(&opts.Base, "base", "", "base revision")
	cmd.Flags().StringVar(&opts.Head, "head", "", "head revision")
	cmd.Flags().StringVar(&opts.Path, "path", "", "path or Git-style glob")
	cmd.Flags().StringVar(&opts.Lines, "lines", "", "line range start:end")
	cmd.Flags().StringVar(&attach, "attach", "", "empty-commit, amend, or print")
	if recordType == "withdrawal" {
		cmd.Flags().StringVar(&opts.Reason, "reason", "", "withdrawal reason")
	}
	return cmd
}

func (a *App) recordCreateCmd() *cobra.Command {
	var fromJSON, attach string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a record from structured JSON",
		RunE: func(cmd *cobra.Command, args []string) error {
			if fromJSON == "" {
				return fmt.Errorf("--from-json is required")
			}
			loaded, err := a.load()
			if err != nil {
				return err
			}
			var stdin []byte
			if fromJSON == "-" {
				stdin, err = io.ReadAll(a.in)
				if err != nil {
					return err
				}
			}
			payload, err := vouch.ReadRecordPayload(fromJSON, stdin)
			if err != nil {
				return err
			}
			payload, err = vouch.CanonicalizeRecordPayload(loaded.ctx, loaded.ws, payload)
			if err != nil {
				return err
			}
			if err := vouch.RejectIgnoredPayloadScopes(payload, loaded.ignores); err != nil {
				return err
			}
			message, err := vouch.RenderRecord(payload)
			if err != nil {
				return err
			}
			mode := attach
			if mode == "" {
				mode = loaded.cfg.Records.DefaultAttach
			}
			out, err := vouch.AttachRecord(loaded.ctx, loaded.ws, mode, message)
			if err != nil {
				return err
			}
			fmt.Fprint(a.out, out)
			if !strings.HasSuffix(out, "\n") {
				fmt.Fprintln(a.out)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&fromJSON, "from-json", "", "record payload path or - for stdin")
	cmd.Flags().StringVar(&attach, "attach", "", "empty-commit, amend, or print")
	return cmd
}

func (a *App) recordInvalidationCmd() *cobra.Command {
	var staged bool
	var commitMsg, base, head string
	cmd := &cobra.Command{
		Use:   "invalidation",
		Short: "Append source-change invalidation trailers to a commit message",
		RunE: func(cmd *cobra.Command, args []string) error {
			if !staged {
				return fmt.Errorf("--staged is required")
			}
			loaded, err := a.load()
			if err != nil {
				return err
			}
			count, err := vouch.AppendInvalidationTrailers(loaded.ctx, loaded.ws, loaded.cfg, commitMsg, base, head)
			if err != nil {
				return err
			}
			fmt.Fprintf(a.out, "appended %d invalidation scope(s)\n", count)
			return nil
		},
	}
	cmd.Flags().BoolVar(&staged, "staged", false, "read staged diff")
	cmd.Flags().StringVar(&commitMsg, "commit-msg", "", "commit message path")
	cmd.Flags().StringVar(&base, "base", "", "base revision")
	cmd.Flags().StringVar(&head, "head", "", "self or concrete head revision")
	return cmd
}

func (a *App) reportCmd() *cobra.Command {
	var opts vouch.ReportOptions
	var noFail bool
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Report current VOUCH knowledge coverage",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			report, err := vouch.BuildReport(loaded.ctx, loaded.ws, loaded.cfg, loaded.ignores, opts)
			if err != nil {
				return err
			}
			if err := a.printReport(report); err != nil {
				return err
			}
			if report.Result != "pass" && !noFail {
				return fmt.Errorf("policy %s failed", report.Policy)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.Person, "person", "", "person identity")
	cmd.Flags().StringVar(&opts.Path, "path", "", "path or Git-style glob")
	cmd.Flags().StringVar(&opts.Policy, "policy", "", "policy name")
	cmd.Flags().BoolVar(&noFail, "no-fail", false, "print report without returning non-zero for threshold failures")
	return cmd
}

func (a *App) ignoreCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "ignore", Short: "Manage strategic ignorance entries"}
	var pattern, reason, attach string
	add := &cobra.Command{
		Use:   "add",
		Short: "Add a pattern to .vouchignore",
		RunE: func(cmd *cobra.Command, args []string) error {
			if pattern == "" {
				return fmt.Errorf("--pattern is required")
			}
			loaded, err := a.load()
			if err != nil {
				return err
			}
			if err := vouch.AddIgnorePattern(pathInRepo(loaded.ws, vouch.IgnoreFileName), pattern); err != nil {
				return err
			}
			fmt.Fprintf(a.out, "ignored %s\n", pattern)
			if reason != "" {
				head, err := loaded.ws.ResolveRevision(loaded.ctx, "HEAD")
				if err != nil {
					return fmt.Errorf("resolve HEAD for ignore record: %w", err)
				}
				payload := vouch.RecordPayload{
					Type:          vouch.RecordIgnore,
					Head:          head,
					IgnoredScopes: []string{pattern},
					Reason:        reason,
					Session:       vouch.NewSessionID(time.Now().UTC()),
				}
				message, err := vouch.RenderRecord(payload)
				if err != nil {
					return err
				}
				mode := attach
				if mode == "" {
					mode = loaded.cfg.Records.DefaultAttach
				}
				out, err := vouch.AttachRecord(loaded.ctx, loaded.ws, mode, message)
				if err != nil {
					return err
				}
				fmt.Fprintf(a.out, "reason: %s\n", reason)
				fmt.Fprint(a.out, out)
				if out != "" && !strings.HasSuffix(out, "\n") {
					fmt.Fprintln(a.out)
				}
			}
			return nil
		},
	}
	add.Flags().StringVar(&pattern, "pattern", "", "Git-style glob relative to repo root")
	add.Flags().StringVar(&reason, "reason", "", "optional reason")
	add.Flags().StringVar(&attach, "attach", "", "empty-commit, amend, or print when --reason is set")
	var pathFilter string
	list := &cobra.Command{
		Use:   "list",
		Short: "List ignored patterns",
		RunE: func(cmd *cobra.Command, args []string) error {
			loaded, err := a.load()
			if err != nil {
				return err
			}
			patterns, err := vouch.CurrentIgnorePatterns(loaded.ctx, loaded.ws, loaded.ignores)
			if err != nil {
				return err
			}
			if pathFilter != "" {
				filtered := patterns[:0]
				for _, pattern := range patterns {
					if vouch.MatchGlob(pattern, pathFilter) || vouch.MatchGlob(pathFilter, pattern) || pattern == pathFilter {
						filtered = append(filtered, pattern)
					}
				}
				patterns = filtered
			}
			return a.printIgnore(patterns)
		},
	}
	list.Flags().StringVar(&pathFilter, "path", "", "path or pattern filter")
	cmd.AddCommand(add, list)
	return cmd
}

func (a *App) printPolicies(cfg vouch.Config) error {
	type policyView struct {
		Name        string           `json:"name"`
		Paths       []string         `json:"paths,omitempty"`
		Entrypoints []string         `json:"entrypoints,omitempty"`
		Thresholds  vouch.Thresholds `json:"thresholds"`
	}
	views := []policyView{{Name: "defaults", Thresholds: cfg.Defaults}}
	for _, policy := range cfg.Policies {
		views = append(views, policyView{Name: policy.Name, Paths: policy.Paths, Entrypoints: policy.Entrypoints, Thresholds: policy.Thresholds})
	}
	selected, err := selectedFormat(a.opts.format, "table", "table", "json")
	if err != nil {
		return err
	}
	switch selected {
	case "json":
		return printJSON(a.out, views)
	default:
		fmt.Fprintln(a.out, "POLICY             MIN_REVIEWED MIN_ENDORSED MAX_UNKNOWN MIN_ENDORSERS")
		for _, policy := range views {
			fmt.Fprintf(a.out, "%-18s %.2f         %.2f         %.2f        %d\n", policy.Name, policy.Thresholds.MinReviewed, policy.Thresholds.MinEndorsed, policy.Thresholds.MaxUnknown, policy.Thresholds.MinEndorsers)
		}
		return nil
	}
}

func (a *App) printScopes(result vouch.ScopeResult) error {
	selected, err := selectedFormat(a.opts.format, "table", "table", "json", "porcelain")
	if err != nil {
		return err
	}
	switch selected {
	case "json":
		data, err := vouch.ScopesJSON(result)
		if err != nil {
			return err
		}
		fmt.Fprintln(a.out, string(data))
	case "porcelain":
		fmt.Fprintf(a.out, "vouch.scope.version %d\n", result.Version)
		fmt.Fprintf(a.out, "vouch.scope.head %s\n", result.Head)
		if result.Base != "" {
			fmt.Fprintf(a.out, "vouch.scope.base %s\n", result.Base)
		}
		fmt.Fprintf(a.out, "vouch.scope.count %d\n", len(result.Scopes))
		for i, scope := range result.Scopes {
			prefix := fmt.Sprintf("vouch.scope.%d", i)
			fmt.Fprintf(a.out, "%s.path %s\n", prefix, scope.Path)
			fmt.Fprintf(a.out, "%s.start %d\n", prefix, scope.StartLine)
			fmt.Fprintf(a.out, "%s.end %d\n", prefix, scope.EndLine)
			fmt.Fprintf(a.out, "%s.hash %s\n", prefix, scope.Hash)
			fmt.Fprintf(a.out, "%s.ignored %t\n", prefix, scope.Ignored)
		}
	default:
		fmt.Fprintln(a.out, "SCOPE                           HASH")
		for _, scope := range result.Scopes {
			fmt.Fprintf(a.out, "%-31s %s\n", vouch.ScopeString(scope), scope.Hash)
		}
	}
	return nil
}

func (a *App) printReport(report vouch.Report) error {
	selected, err := selectedFormat(a.opts.format, "table", "table", "markdown", "json", "porcelain")
	if err != nil {
		return err
	}
	switch selected {
	case "json":
		data, err := vouch.ReportJSON(report)
		if err != nil {
			return err
		}
		fmt.Fprintln(a.out, string(data))
	case "porcelain":
		fmt.Fprint(a.out, vouch.PorcelainReport(report))
	case "markdown":
		fmt.Fprint(a.out, vouch.MarkdownReport(report))
	default:
		fmt.Fprint(a.out, vouch.TableReport(report))
	}
	return nil
}

func (a *App) printIgnore(patterns []string) error {
	selected, err := selectedFormat(a.opts.format, "table", "table", "markdown", "json")
	if err != nil {
		return err
	}
	switch selected {
	case "json":
		return printJSON(a.out, struct {
			Version  int      `json:"version"`
			Patterns []string `json:"patterns"`
		}{Version: 1, Patterns: patterns})
	case "markdown":
		fmt.Fprintln(a.out, "| Pattern |")
		fmt.Fprintln(a.out, "| --- |")
		for _, pattern := range patterns {
			fmt.Fprintf(a.out, "| `%s` |\n", pattern)
		}
	default:
		fmt.Fprintln(a.out, "PATTERN")
		for _, pattern := range patterns {
			fmt.Fprintln(a.out, pattern)
		}
	}
	return nil
}

func printJSON(out io.Writer, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(out, string(data))
	return nil
}

func selectedFormat(value, fallback string, allowed ...string) (string, error) {
	if value == "" {
		value = fallback
	}
	if slices.Contains(allowed, value) {
		return value, nil
	}
	return "", fmt.Errorf("unsupported --format %q; supported values: %s", value, strings.Join(allowed, ", "))
}

func pathInRepo(ws *vouch.Workspace, pathName string) string {
	if filepath.IsAbs(pathName) {
		return pathName
	}
	return filepath.Join(ws.Root, pathName)
}
