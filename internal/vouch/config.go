package vouch

import (
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	ConfigFileName = ".vouch.yaml"
	IgnoreFileName = ".vouchignore"

	AttachEmptyCommit = "empty-commit"
	AttachAmend       = "amend"
	AttachPrint       = "print"
)

type Identity struct {
	Name  string `json:"name" yaml:"name"`
	Email string `json:"email" yaml:"email"`
}

type RecordsConfig struct {
	DefaultAttach string `json:"defaultAttach" yaml:"default_attach"`
}

type MaintenanceConfig struct {
	InvalidateOnCommit bool `json:"invalidateOnCommit" yaml:"invalidate_on_commit"`
}

type Thresholds struct {
	MinReviewed  float64 `json:"min_reviewed" yaml:"min_reviewed"`
	MinEndorsed  float64 `json:"min_endorsed" yaml:"min_endorsed"`
	MaxUnknown   float64 `json:"max_unknown" yaml:"max_unknown"`
	MinEndorsers int     `json:"min_endorsers" yaml:"min_endorsers"`
}

type Policy struct {
	Name        string   `json:"name" yaml:"name"`
	Paths       []string `json:"paths" yaml:"paths"`
	Entrypoints []string `json:"entrypoints" yaml:"entrypoints"`
	Thresholds  `yaml:",inline"`
}

type Config struct {
	Version     int               `json:"version" yaml:"version"`
	DefaultBase string            `json:"default_base" yaml:"default_base"`
	Identity    Identity          `json:"identity" yaml:"identity"`
	Records     RecordsConfig     `json:"records" yaml:"records"`
	Maintenance MaintenanceConfig `json:"maintenance" yaml:"maintenance"`
	Defaults    Thresholds        `json:"defaults" yaml:"defaults"`
	Policies    []Policy          `json:"policies" yaml:"policies"`
}

func DefaultConfig() Config {
	return Config{
		Version:     1,
		DefaultBase: "main",
		Records: RecordsConfig{
			DefaultAttach: AttachEmptyCommit,
		},
		Maintenance: MaintenanceConfig{
			InvalidateOnCommit: true,
		},
		Defaults: Thresholds{
			MinReviewed:  0.80,
			MinEndorsed:  0.80,
			MaxUnknown:   0.20,
			MinEndorsers: 1,
		},
	}
}

func LoadConfig(path string) (Config, bool, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, false, nil
		}
		return Config{}, false, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, true, fmt.Errorf("parse config: %w", err)
	}
	applyConfigDefaults(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return Config{}, true, err
	}
	return cfg, true, nil
}

func SaveConfig(path string, cfg Config) error {
	applyConfigDefaults(&cfg)
	if err := ValidateConfig(cfg); err != nil {
		return err
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("serialize config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

func ValidateConfig(cfg Config) error {
	if cfg.Version != 1 {
		return fmt.Errorf("config version must be 1, got %d", cfg.Version)
	}
	if cfg.DefaultBase == "" {
		return errors.New("default_base is required")
	}
	if cfg.Records.DefaultAttach == "" {
		return errors.New("records.default_attach is required")
	}
	if !ValidAttachMode(cfg.Records.DefaultAttach) {
		return fmt.Errorf("records.default_attach must be one of %s, %s, %s", AttachEmptyCommit, AttachAmend, AttachPrint)
	}
	if err := validateThresholds("defaults", cfg.Defaults); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, policy := range cfg.Policies {
		if policy.Name == "" {
			return errors.New("policy name is required")
		}
		if seen[policy.Name] {
			return fmt.Errorf("duplicate policy %q", policy.Name)
		}
		seen[policy.Name] = true
		if len(policy.Paths) == 0 && len(policy.Entrypoints) == 0 {
			return fmt.Errorf("policy %q must include paths or entrypoints", policy.Name)
		}
		if err := validateThresholds("policy "+policy.Name, policy.Thresholds); err != nil {
			return err
		}
	}
	if cfg.Identity.Email != "" {
		if _, err := mail.ParseAddress(formatIdentity(cfg.Identity)); err != nil {
			return fmt.Errorf("identity email is invalid: %w", err)
		}
	}
	return nil
}

func ValidAttachMode(mode string) bool {
	switch mode {
	case AttachEmptyCommit, AttachAmend, AttachPrint:
		return true
	default:
		return false
	}
}

func PolicyByName(cfg Config, name string) (Policy, bool) {
	if name == "" || name == "defaults" {
		return Policy{Name: "defaults", Thresholds: cfg.Defaults}, true
	}
	for _, policy := range cfg.Policies {
		if policy.Name == name {
			return policy, true
		}
	}
	return Policy{}, false
}

func ResolveIdentity(explicit string, cfg Config, gitName, gitEmail string) (string, error) {
	if explicit != "" {
		return normalizeHuman(explicit)
	}
	if cfg.Identity.Name != "" || cfg.Identity.Email != "" {
		return normalizeHuman(formatIdentity(cfg.Identity))
	}
	if gitName != "" || gitEmail != "" {
		return normalizeHuman(formatIdentity(Identity{Name: gitName, Email: gitEmail}))
	}
	return "", errors.New("human identity is required; pass --human, configure .vouch.yaml, or set git user.name and user.email")
}

func ParseHuman(human string) (Identity, error) {
	normalized, err := normalizeHuman(human)
	if err != nil {
		return Identity{}, err
	}
	addr, err := mail.ParseAddress(normalized)
	if err != nil {
		return Identity{}, err
	}
	return Identity{Name: addr.Name, Email: addr.Address}, nil
}

func applyConfigDefaults(cfg *Config) {
	defaults := DefaultConfig()
	if cfg.Version == 0 {
		cfg.Version = defaults.Version
	}
	if cfg.DefaultBase == "" {
		cfg.DefaultBase = defaults.DefaultBase
	}
	if cfg.Records.DefaultAttach == "" {
		cfg.Records.DefaultAttach = defaults.Records.DefaultAttach
	}
	if cfg.Defaults.MinEndorsers == 0 {
		cfg.Defaults.MinEndorsers = defaults.Defaults.MinEndorsers
	}
	if cfg.Defaults.MinReviewed == 0 && cfg.Defaults.MinEndorsed == 0 && cfg.Defaults.MaxUnknown == 0 {
		cfg.Defaults = defaults.Defaults
	}
	for i := range cfg.Policies {
		if cfg.Policies[i].MinEndorsers == 0 {
			cfg.Policies[i].MinEndorsers = cfg.Defaults.MinEndorsers
		}
	}
}

func validateThresholds(name string, thresholds Thresholds) error {
	if thresholds.MinReviewed < 0 || thresholds.MinReviewed > 1 {
		return fmt.Errorf("%s min_reviewed must be between 0 and 1", name)
	}
	if thresholds.MinEndorsed < 0 || thresholds.MinEndorsed > 1 {
		return fmt.Errorf("%s min_endorsed must be between 0 and 1", name)
	}
	if thresholds.MaxUnknown < 0 || thresholds.MaxUnknown > 1 {
		return fmt.Errorf("%s max_unknown must be between 0 and 1", name)
	}
	if thresholds.MinEndorsers < 0 {
		return fmt.Errorf("%s min_endorsers must be non-negative", name)
	}
	return nil
}

func formatIdentity(identity Identity) string {
	if identity.Name == "" {
		return identity.Email
	}
	if identity.Email == "" {
		return identity.Name
	}
	return fmt.Sprintf("%s <%s>", identity.Name, identity.Email)
}

func normalizeHuman(human string) (string, error) {
	human = strings.TrimSpace(human)
	if human == "" {
		return "", errors.New("human identity is empty")
	}
	addr, err := mail.ParseAddress(human)
	if err != nil {
		return "", fmt.Errorf("human identity must look like \"Name <email>\": %w", err)
	}
	if addr.Name == "" {
		return "", errors.New("human identity must include a display name")
	}
	return fmt.Sprintf("%s <%s>", addr.Name, addr.Address), nil
}
