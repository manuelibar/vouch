package vouch

import (
	"bufio"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type IgnoreRules struct {
	Patterns []string `json:"patterns"`
}

func LoadIgnore(path string) (IgnoreRules, bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return IgnoreRules{}, false, nil
		}
		return IgnoreRules{}, false, fmt.Errorf("read ignore file: %w", err)
	}
	defer file.Close()
	var patterns []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, normalizePattern(line))
	}
	if err := scanner.Err(); err != nil {
		return IgnoreRules{}, true, fmt.Errorf("scan ignore file: %w", err)
	}
	return IgnoreRules{Patterns: patterns}, true, nil
}

func AddIgnorePattern(pathName, pattern string) error {
	pattern = normalizePattern(pattern)
	if pattern == "" {
		return fmt.Errorf("ignore pattern is required")
	}
	rules, _, err := LoadIgnore(pathName)
	if err != nil {
		return err
	}
	for _, existing := range rules.Patterns {
		if existing == pattern {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(pathName), 0o755); err != nil {
		return fmt.Errorf("create ignore directory: %w", err)
	}
	file, err := os.OpenFile(pathName, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open ignore file: %w", err)
	}
	defer file.Close()
	if len(rules.Patterns) > 0 {
		if _, err := file.WriteString("\n"); err != nil {
			return err
		}
	}
	_, err = file.WriteString(pattern + "\n")
	return err
}

func (r IgnoreRules) Matches(file string) bool {
	for _, pattern := range r.Patterns {
		if MatchGlob(pattern, file) {
			return true
		}
	}
	return false
}

func MatchGlob(pattern, file string) bool {
	pattern = normalizePattern(pattern)
	file = normalizePattern(file)
	if pattern == "" || file == "" {
		return false
	}
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return file == prefix || strings.HasPrefix(file, prefix+"/")
	}
	if !strings.Contains(pattern, "/") {
		if ok, _ := path.Match(pattern, path.Base(file)); ok {
			return true
		}
	}
	if !strings.Contains(pattern, "**") {
		ok, _ := path.Match(pattern, file)
		return ok
	}
	re, err := regexp.Compile("^" + globToRegex(pattern) + "$")
	if err != nil {
		return false
	}
	return re.MatchString(file)
}

func normalizePattern(value string) string {
	value = strings.TrimSpace(value)
	value = filepath.ToSlash(value)
	value = strings.TrimPrefix(value, "./")
	return value
}

func globToRegex(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); i++ {
		ch := pattern[i]
		switch ch {
		case '*':
			if i+1 < len(pattern) && pattern[i+1] == '*' {
				out.WriteString(".*")
				i++
			} else {
				out.WriteString("[^/]*")
			}
		case '?':
			out.WriteString("[^/]")
		default:
			out.WriteString(regexp.QuoteMeta(string(ch)))
		}
	}
	return out.String()
}
