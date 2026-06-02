package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

// TriggerType defines the supported trigger events for a tool.
type TriggerType string

const (
	TriggerOnChange TriggerType = "onChange"
	TriggerOnSave   TriggerType = "onSave"
	TriggerOnStart  TriggerType = "onStart"
)

// OutputFormat defines the supported output parsing modes for a tool.
type OutputFormat string

const (
	FormatJSON   OutputFormat = "json"
	FormatCustom OutputFormat = "custom"
)

// Severity defines the supported LSP diagnostic severity levels.
type Severity string

const (
	SeverityError       Severity = "Error"
	SeverityWarning     Severity = "Warning"
	SeverityInformation Severity = "Information"
	SeverityHint        Severity = "Hint"
)

// ToProtocolSeverity converts a config Severity to a protocol DiagnosticSeverity value.
func (s Severity) ToProtocolSeverity() int {
	switch s {
	case SeverityError:
		return 1
	case SeverityWarning:
		return 2
	case SeverityInformation:
		return 3
	case SeverityHint:
		return 4
	default:
		return 1
	}
}

// Global holds server-wide default settings.
type Global struct {
	DebounceMs     int `toml:"debounce_ms"`
	TimeoutSeconds int `toml:"timeout_seconds"`
}

// Tool holds the configuration for a single analysis tool.
type Tool struct {
	Name            string            `toml:"name"`
	Command         string            `toml:"command"`
	Args            []string          `toml:"args"`
	Triggers        []string          `toml:"triggers"`
	DebounceMs      *int              `toml:"debounce_ms,omitempty"`
	TimeoutSeconds  *int              `toml:"timeout_seconds,omitempty"`
	Format          OutputFormat      `toml:"format"`
	Stdin           bool              `toml:"stdin"`
	JSONMapping     map[string]string `toml:"json_mapping,omitempty"`
	SeverityMap     map[string]string `toml:"severity_map,omitempty"`
	LintFormat      string            `toml:"lint_format,omitempty"`
	IgnoreExitCode  bool              `toml:"ignore_exit_code"`
	StartupCommand  string            `toml:"startup_command,omitempty"`
}

// Config is the top-level configuration structure.
type Config struct {
	Global Global `toml:"global"`
	Tools  []Tool `toml:"tools"`
}

// Load reads a TOML configuration file from the given path and returns a parsed Config.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file %q: %w", path, err)
	}

	var cfg Config
	if err := toml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file %q: %w", path, err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	return &cfg, nil
}

// Validate checks that the configuration is well-formed and all tools have required fields.
func (c *Config) Validate() error {
	seenNames := make(map[string]struct{})

	for i, t := range c.Tools {
		if t.Name == "" {
			return fmt.Errorf("tool at index %d: missing required field 'name'", i)
		}
		if _, ok := seenNames[t.Name]; ok {
			return fmt.Errorf("tool at index %d: duplicate tool name %q", i, t.Name)
		}
		seenNames[t.Name] = struct{}{}

		if t.Command == "" {
			return fmt.Errorf("tool %q: missing required field 'command'", t.Name)
		}

		if len(t.Triggers) == 0 {
			return fmt.Errorf("tool %q: must specify at least one trigger", t.Name)
		}
		for _, tr := range t.Triggers {
			lower := strings.ToLower(tr)
			if lower != "onchange" && lower != "onsave" && lower != "onstart" {
				return fmt.Errorf("tool %q: invalid trigger %q (must be 'onChange', 'onSave', or 'onStart')", t.Name, tr)
			}
		}

		if t.Format != FormatJSON && t.Format != FormatCustom {
			return fmt.Errorf("tool %q: invalid format %q (must be 'json' or 'custom')", t.Name, t.Format)
		}

		if t.Format == FormatJSON && len(t.JSONMapping) == 0 {
			return fmt.Errorf("tool %q: format 'json' requires 'json_mapping'", t.Name)
		}

		if t.Format == FormatCustom && t.LintFormat == "" {
			return fmt.Errorf("tool %q: format 'custom' requires 'lint_format'", t.Name)
		}
	}

	return nil
}

// TriggeredBy returns true if the tool should run on the given trigger type.
func (t *Tool) TriggeredBy(trigger TriggerType) bool {
	for _, tr := range t.Triggers {
		if strings.EqualFold(tr, string(trigger)) {
			return true
		}
	}
	return false
}

// DebounceDuration returns the effective debounce in milliseconds for the tool.
func (t *Tool) DebounceDuration(global int) int {
	if t.DebounceMs != nil {
		return *t.DebounceMs
	}
	return global
}

// TimeoutDuration returns the effective timeout in seconds for the tool.
func (t *Tool) TimeoutDuration(global int) int {
	if t.TimeoutSeconds != nil {
		return *t.TimeoutSeconds
	}
	return global
}

// ResolveSeverity maps a raw severity string from the tool to an LSP Severity value.
func (t *Tool) ResolveSeverity(raw string) Severity {
	if t.SeverityMap != nil {
		if mapped, ok := t.SeverityMap[raw]; ok {
			return Severity(mapped)
		}
	}
	// Fallback mapping for common severity strings.
	switch strings.ToLower(raw) {
	case "error":
		return SeverityError
	case "warning", "warn":
		return SeverityWarning
	case "info", "information":
		return SeverityInformation
	case "hint", "notice":
		return SeverityHint
	default:
		return SeverityError
	}
}

// DefaultConfigPath returns the default configuration file path.
func DefaultConfigPath() string {
	return "analyzer-lsp.toml"
}
