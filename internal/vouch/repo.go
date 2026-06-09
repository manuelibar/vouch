package vouch

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Workspace struct {
	Root       string
	ConfigPath string
	GitDir     string
}

func OpenWorkspace(ctx context.Context, cwd, repoArg, configArg string) (*Workspace, error) {
	root := repoArg
	var gitDir string
	if root == "" {
		if top, err := runGitRaw(ctx, cwd, "rev-parse", "--show-toplevel"); err == nil {
			root = strings.TrimSpace(top)
		} else {
			root = cwd
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve repo path: %w", err)
	}
	if out, err := runGitRaw(ctx, absRoot, "rev-parse", "--git-dir"); err == nil {
		gitDir = strings.TrimSpace(out)
		if !filepath.IsAbs(gitDir) {
			gitDir = filepath.Join(absRoot, gitDir)
		}
	}
	configPath := configArg
	if configPath == "" {
		configPath = filepath.Join(absRoot, ConfigFileName)
	} else if !filepath.IsAbs(configPath) {
		configPath = filepath.Join(cwd, configPath)
	}
	return &Workspace{Root: absRoot, ConfigPath: configPath, GitDir: gitDir}, nil
}

func (w *Workspace) RequireGit() error {
	if w.GitDir == "" {
		return fmt.Errorf("%s is not a Git repository", w.Root)
	}
	return nil
}

func (w *Workspace) Git(ctx context.Context, args ...string) (string, error) {
	if err := w.RequireGit(); err != nil {
		return "", err
	}
	return runGitRaw(ctx, w.Root, args...)
}

func (w *Workspace) GitBytes(ctx context.Context, args ...string) ([]byte, error) {
	if err := w.RequireGit(); err != nil {
		return nil, err
	}
	return runRaw(ctx, w.Root, "git", args...)
}

func (w *Workspace) Head(ctx context.Context) string {
	head, err := w.Git(ctx, "rev-parse", "--short=12", "HEAD")
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(head)
}

func (w *Workspace) ResolveRevision(ctx context.Context, rev string) (string, error) {
	if rev == "" {
		rev = "HEAD"
	}
	if rev == "self" {
		return rev, nil
	}
	out, err := w.Git(ctx, "rev-parse", rev)
	if err != nil {
		return "", fmt.Errorf("resolve revision %q: %w", rev, err)
	}
	return strings.TrimSpace(out), nil
}

func (w *Workspace) GitIdentity(ctx context.Context) (string, string) {
	name, _ := w.Git(ctx, "config", "--get", "user.name")
	email, _ := w.Git(ctx, "config", "--get", "user.email")
	return strings.TrimSpace(name), strings.TrimSpace(email)
}

func (w *Workspace) ListFiles(ctx context.Context, rev string) ([]string, error) {
	if w.GitDir != "" && rev != "" && rev != "WORKTREE" {
		out, err := w.GitBytes(ctx, "ls-tree", "-r", "--name-only", "-z", rev)
		if err == nil {
			return splitNUL(out), nil
		}
	}
	if w.GitDir != "" {
		out, err := w.GitBytes(ctx, "ls-files", "-z")
		if err == nil {
			return splitNUL(out), nil
		}
	}
	var files []string
	err := filepath.WalkDir(w.Root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".vouch":
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(w.Root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	return files, err
}

func (w *Workspace) ReadFile(ctx context.Context, rev, path string) ([]string, error) {
	var data []byte
	var err error
	if w.GitDir != "" && rev != "" && rev != "WORKTREE" {
		data, err = w.GitBytes(ctx, "show", rev+":"+path)
	} else {
		data, err = os.ReadFile(filepath.Join(w.Root, filepath.FromSlash(path)))
	}
	if err != nil {
		return nil, err
	}
	if bytes.Contains(data, []byte{0}) {
		return nil, fmt.Errorf("%s is binary", path)
	}
	return splitLines(data), nil
}

func (w *Workspace) ReadStagedFile(ctx context.Context, path string) ([]string, error) {
	data, err := w.GitBytes(ctx, "show", ":"+path)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(data, []byte{0}) {
		return nil, fmt.Errorf("%s is binary", path)
	}
	return splitLines(data), nil
}

func (w *Workspace) FileExists(path string) bool {
	_, err := os.Stat(filepath.Join(w.Root, filepath.FromSlash(path)))
	return err == nil
}

func runGitRaw(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := runRaw(ctx, dir, "git", args...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

func runRaw(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return out, nil
}

func splitNUL(data []byte) []string {
	raw := bytes.Split(data, []byte{0})
	files := make([]string, 0, len(raw))
	for _, item := range raw {
		if len(item) == 0 {
			continue
		}
		files = append(files, filepath.ToSlash(string(item)))
	}
	return files
}

func splitLines(data []byte) []string {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if strings.HasSuffix(text, "\n") {
		text = strings.TrimSuffix(text, "\n")
	}
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}
