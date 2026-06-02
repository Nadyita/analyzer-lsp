package config

import (
	"os"
	"testing"
)

func TestLoad_ValidConfig(t *testing.T) {
	content := `
[global]
debounce_ms = 500
timeout_seconds = 120

[[tools]]
name = "phpstan"
command = "phpstan"
args = ["analyse", "--error-format=json", "${INPUT}"]
triggers = ["onSave"]
format = "json"
json_mapping = { file = "file", line = "line", column = "column", message = "message" }

[[tools]]
name = "mago"
command = "mago"
args = ["check", "${INPUT}"]
triggers = ["onChange"]
debounce_ms = 300
format = "custom"
lint_format = "%f:%l:%c: %m"
ignore_exit_code = true
`
	f := writeTempFile(t, content)
	defer os.Remove(f)

	cfg, err := Load(f)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Global.DebounceMs != 500 {
		t.Errorf("Global.DebounceMs = %d, want 500", cfg.Global.DebounceMs)
	}
	if cfg.Global.TimeoutSeconds != 120 {
		t.Errorf("Global.TimeoutSeconds = %d, want 120", cfg.Global.TimeoutSeconds)
	}
	if len(cfg.Tools) != 2 {
		t.Fatalf("len(Tools) = %d, want 2", len(cfg.Tools))
	}

	phpstan := cfg.Tools[0]
	if phpstan.Name != "phpstan" {
		t.Errorf("Tools[0].Name = %q, want %q", phpstan.Name, "phpstan")
	}
	if phpstan.Command != "phpstan" {
		t.Errorf("Tools[0].Command = %q, want %q", phpstan.Command, "phpstan")
	}
	if len(phpstan.Args) != 3 {
		t.Errorf("len(Tools[0].Args) = %d, want 3", len(phpstan.Args))
	}
	if phpstan.Format != FormatJSON {
		t.Errorf("Tools[0].Format = %q, want %q", phpstan.Format, FormatJSON)
	}
	if phpstan.DebounceMs != nil {
		t.Errorf("Tools[0].DebounceMs expected nil, got %d", *phpstan.DebounceMs)
	}
	if phpstan.TimeoutSeconds != nil {
		t.Errorf("Tools[0].TimeoutSeconds expected nil, got %d", *phpstan.TimeoutSeconds)
	}

	mago := cfg.Tools[1]
	if mago.DebounceMs == nil || *mago.DebounceMs != 300 {
		t.Errorf("Tools[1].DebounceMs expected 300")
	}
	if !mago.IgnoreExitCode {
		t.Errorf("Tools[1].IgnoreExitCode expected true")
	}
	if mago.DebounceDuration(500) != 300 {
		t.Errorf("mago.DebounceDuration(500) = %d, want 300", mago.DebounceDuration(500))
	}
	if mago.TimeoutDuration(120) != 120 {
		t.Errorf("mago.TimeoutDuration(120) = %d, want 120", mago.TimeoutDuration(120))
	}
}

func TestLoad_MissingCommand(t *testing.T) {
	content := `
[[tools]]
name = "bad-tool"
triggers = ["onChange"]
format = "json"
json_mapping = { line = "line", message = "message" }
`
	f := writeTempFile(t, content)
	defer os.Remove(f)

	_, err := Load(f)
	if err == nil {
		t.Fatal("expected error for missing command, got nil")
	}
}

func TestLoad_InvalidFormat(t *testing.T) {
	content := `
[[tools]]
name = "bad-tool"
command = "echo"
triggers = ["onChange"]
format = "xml"
`
	f := writeTempFile(t, content)
	defer os.Remove(f)

	_, err := Load(f)
	if err == nil {
		t.Fatal("expected error for invalid format, got nil")
	}
}

func TestLoad_MissingTriggers(t *testing.T) {
	content := `
[[tools]]
name = "bad-tool"
command = "echo"
format = "json"
json_mapping = { line = "line", message = "message" }
`
	f := writeTempFile(t, content)
	defer os.Remove(f)

	_, err := Load(f)
	if err == nil {
		t.Fatal("expected error for missing triggers, got nil")
	}
}

func TestLoad_DuplicateToolName(t *testing.T) {
	content := `
[[tools]]
name = "same"
command = "echo"
triggers = ["onChange"]
format = "custom"
lint_format = "%f:%l:%m"

[[tools]]
name = "same"
command = "cat"
triggers = ["onSave"]
format = "custom"
lint_format = "%f:%l:%m"
`
	f := writeTempFile(t, content)
	defer os.Remove(f)

	_, err := Load(f)
	if err == nil {
		t.Fatal("expected error for duplicate tool name, got nil")
	}
}

func TestTriggeredBy(t *testing.T) {
	tool := Tool{Triggers: []string{"onChange", "onSave", "onStart"}}
	if !tool.TriggeredBy(TriggerOnChange) {
		t.Error("TriggeredBy(onChange) expected true")
	}
	if !tool.TriggeredBy(TriggerOnSave) {
		t.Error("TriggeredBy(onSave) expected true")
	}
	if !tool.TriggeredBy(TriggerOnStart) {
		t.Error("TriggeredBy(onStart) expected true")
	}
	if tool.TriggeredBy("onOpen") {
		t.Error("TriggeredBy(onOpen) expected false")
	}
}

func TestResolveSeverity(t *testing.T) {
	tool := Tool{
		SeverityMap: map[string]string{
			"critical": "Error",
			"minor":    "Information",
		},
	}
	if tool.ResolveSeverity("critical") != SeverityError {
		t.Errorf("ResolveSeverity(critical) = %q, want Error", tool.ResolveSeverity("critical"))
	}
	if tool.ResolveSeverity("minor") != SeverityInformation {
		t.Errorf("ResolveSeverity(minor) = %q, want Information", tool.ResolveSeverity("minor"))
	}
	if tool.ResolveSeverity("warning") != SeverityWarning {
		t.Errorf("ResolveSeverity(warning) = %q, want Warning", tool.ResolveSeverity("warning"))
	}
	if tool.ResolveSeverity("notice") != SeverityHint {
		t.Errorf("ResolveSeverity(notice) = %q, want Hint", tool.ResolveSeverity("notice"))
	}
}

func writeTempFile(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp("", "config-*.toml")
	if err != nil {
		t.Fatalf("failed to create temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}
	f.Close()
	return f.Name()
}
