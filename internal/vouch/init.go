package vouch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	hookBegin = "# BEGIN VOUCH MANAGED COMMIT-MSG HOOK"
	hookEnd   = "# END VOUCH MANAGED COMMIT-MSG HOOK"
)

type InitOptions struct {
	NoHooks bool
	Repair  bool
}

type InitResult struct {
	Actions  []string `json:"actions"`
	Warnings []string `json:"warnings"`
}

func InitWorkspace(ctx context.Context, ws *Workspace, opts InitOptions) (InitResult, error) {
	var result InitResult
	if _, exists, err := LoadConfig(ws.ConfigPath); err != nil {
		return InitResult{}, err
	} else if !exists {
		cfg := DefaultConfig()
		if ws.GitDir != "" {
			name, email := ws.GitIdentity(ctx)
			cfg.Identity = Identity{Name: name, Email: email}
		}
		if err := SaveConfig(ws.ConfigPath, cfg); err != nil {
			return InitResult{}, err
		}
		result.Actions = append(result.Actions, "created .vouch.yaml")
	} else if opts.Repair {
		result.Actions = append(result.Actions, "kept existing .vouch.yaml")
	}
	ignorePath := filepath.Join(ws.Root, IgnoreFileName)
	if _, err := os.Stat(ignorePath); os.IsNotExist(err) {
		if err := os.WriteFile(ignorePath, []byte("# Add Git-style globs for generated, vendored, or intentionally ignored code.\n"), 0o644); err != nil {
			return InitResult{}, fmt.Errorf("create .vouchignore: %w", err)
		}
		result.Actions = append(result.Actions, "created .vouchignore")
	} else if err != nil {
		return InitResult{}, fmt.Errorf("inspect .vouchignore: %w", err)
	} else if opts.Repair {
		result.Actions = append(result.Actions, "kept existing .vouchignore")
	}
	if err := writeDocsPointer(ws.Root); err != nil {
		return InitResult{}, err
	}
	result.Actions = append(result.Actions, "created documentation pointer")
	if opts.NoHooks {
		result.Warnings = append(result.Warnings, `hook installation skipped; configure your hook manager to run: vouch record invalidation --staged --commit-msg "$1" --head self`)
		return result, nil
	}
	action, warning, err := InstallManagedHook(ws)
	if err != nil {
		return InitResult{}, err
	}
	if action != "" {
		result.Actions = append(result.Actions, action)
	}
	if warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func InstallManagedHook(ws *Workspace) (string, string, error) {
	if err := ws.RequireGit(); err != nil {
		return "", "", err
	}
	hookPath := filepath.Join(ws.GitDir, "hooks", "commit-msg")
	block := managedHookBlock()
	if err := os.MkdirAll(filepath.Dir(hookPath), 0o755); err != nil {
		return "", "", fmt.Errorf("create hooks directory: %w", err)
	}
	data, err := os.ReadFile(hookPath)
	if os.IsNotExist(err) {
		content := "#!/bin/sh\n" + block
		if err := os.WriteFile(hookPath, []byte(content), 0o755); err != nil {
			return "", "", fmt.Errorf("write commit-msg hook: %w", err)
		}
		return "installed VOUCH commit-msg hook", "", nil
	}
	if err != nil {
		return "", "", fmt.Errorf("read commit-msg hook: %w", err)
	}
	text := string(data)
	if strings.Contains(text, hookBegin) && strings.Contains(text, hookEnd) {
		updated := replaceManagedBlock(text, block)
		if updated == text {
			return "VOUCH commit-msg hook already current", "", nil
		}
		if err := os.WriteFile(hookPath, []byte(updated), 0o755); err != nil {
			return "", "", fmt.Errorf("update commit-msg hook: %w", err)
		}
		return "updated VOUCH commit-msg hook", "", nil
	}
	warning := `existing non-managed commit-msg hook left unchanged; add this command to that hook chain: vouch record invalidation --staged --commit-msg "$1" --head self`
	return "", warning, nil
}

func ValidateWorkspace(ctx context.Context, ws *Workspace, cfg Config) []string {
	var issues []string
	if _, err := os.Stat(ws.ConfigPath); os.IsNotExist(err) {
		issues = append(issues, ".vouch.yaml is missing")
	} else if err != nil {
		issues = append(issues, fmt.Sprintf("inspect .vouch.yaml: %v", err))
	}
	if err := ValidateConfig(cfg); err != nil {
		issues = append(issues, err.Error())
	}
	if _, exists, err := LoadIgnore(filepath.Join(ws.Root, IgnoreFileName)); err != nil {
		issues = append(issues, err.Error())
	} else if !exists {
		issues = append(issues, ".vouchignore is missing")
	}
	if cfg.Maintenance.InvalidateOnCommit {
		if err := ws.RequireGit(); err != nil {
			issues = append(issues, err.Error())
		} else {
			hookPath := filepath.Join(ws.GitDir, "hooks", "commit-msg")
			data, err := os.ReadFile(hookPath)
			if os.IsNotExist(err) {
				issues = append(issues, "VOUCH commit-msg hook is missing")
			} else if err != nil {
				issues = append(issues, fmt.Sprintf("read commit-msg hook: %v", err))
			} else if !strings.Contains(string(data), hookBegin) || !strings.Contains(string(data), hookEnd) {
				issues = append(issues, "commit-msg hook exists but is not VOUCH-managed")
			} else if !strings.Contains(string(data), "vouch record invalidation --staged --commit-msg") {
				issues = append(issues, "VOUCH commit-msg hook is outdated")
			}
		}
	}
	_ = ctx
	return issues
}

func managedHookBlock() string {
	return hookBegin + `
if command -v vouch >/dev/null 2>&1; then
  vouch record invalidation --staged --commit-msg "$1" --head self >/dev/null
fi
` + hookEnd + "\n"
}

func replaceManagedBlock(text, block string) string {
	start := strings.Index(text, hookBegin)
	end := strings.Index(text, hookEnd)
	if start == -1 || end == -1 || end < start {
		return text
	}
	end += len(hookEnd)
	return strings.TrimRight(text[:start], "\n") + "\n" + strings.TrimRight(block, "\n") + "\n" + strings.TrimLeft(text[end:], "\n")
}

func writeDocsPointer(root string) error {
	dir := filepath.Join(root, ".vouch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create .vouch directory: %w", err)
	}
	pathName := filepath.Join(dir, "README.md")
	content := "# VOUCH Local State\n\nThis directory is reserved for VOUCH local/session artifacts. Protocol documentation lives in `docs/reference/`.\n"
	if _, err := os.Stat(pathName); err == nil {
		return nil
	}
	return os.WriteFile(pathName, []byte(content), 0o644)
}
