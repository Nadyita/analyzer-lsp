package analyzer

import (
	"testing"

	"analyzer-lsp/config"
	"analyzer-lsp/protocol"
)

func TestCompileLintFormat_Basic(t *testing.T) {
	tests := []struct {
		name     string
		format   string
		input    string
		wantErr  bool
		wantMsg  string
		wantLine uint32
		wantCol  uint32
		wantFile string
	}{
		{
			name:     "file line column message",
			format:   "%f:%l:%c: %m",
			input:    "/home/user/file.go:10:5: expected identifier",
			wantErr:  false,
			wantMsg:  "expected identifier",
			wantLine: 9, // 0-based
			wantCol:  4, // 0-based
			wantFile: "/home/user/file.go",
		},
		{
			name:     "file line message no column",
			format:   "%f:%l: %m",
			input:    "/home/user/file.go:10: expected identifier",
			wantErr:  false,
			wantMsg:  "expected identifier",
			wantLine: 9,
			wantCol:  0,
			wantFile: "/home/user/file.go",
		},
		{
			name:     "with severity type",
			format:   "%f:%l:%c: %t: %m",
			input:    "/home/user/file.go:10:5: E: syntax error",
			wantErr:  false,
			wantMsg:  "syntax error",
			wantLine: 9,
			wantCol:  4,
			wantFile: "/home/user/file.go",
		},
		{
			name:    "no match wrong format",
			format:  "%f:%l:%c: %m",
			input:   "some random text without proper format",
			wantErr: true,
		},
		{
			name:     "windows path",
			format:   "%f:%l:%c: %m",
			input:    `C:\Users\file.go:10:5: expected identifier`,
			wantErr:  false,
			wantMsg:  "expected identifier",
			wantLine: 9,
			wantCol:  4,
			wantFile: `C:\Users\file.go`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			re, err := compileLintFormat(tt.format)
			if err != nil {
				t.Fatalf("compileLintFormat() error = %v", err)
			}

			matches := re.FindStringSubmatch(tt.input)
			if tt.wantErr {
				if matches != nil {
					t.Fatalf("expected no match, got %v", matches)
				}
				return
			}
			if matches == nil {
				t.Fatalf("expected match for input %q with format %q", tt.input, tt.format)
			}

			groups := make(map[string]string)
			for i, name := range re.SubexpNames() {
				if i < len(matches) && name != "" {
					groups[name] = matches[i]
				}
			}

			if groups["m"] != tt.wantMsg {
				t.Errorf("message = %q, want %q", groups["m"], tt.wantMsg)
			}
			if groups["f"] != tt.wantFile {
				t.Errorf("file = %q, want %q", groups["f"], tt.wantFile)
			}
		})
	}
}

func TestParseJSON_Basic(t *testing.T) {
	data := []byte(`[
		{"file": "main.go", "line": 10, "column": 5, "message": "syntax error", "severity": "error"},
		{"file": "main.go", "line": 20, "column": 1, "message": "unused import", "severity": "warning"}
	]`)

	tool := config.Tool{
		Name: "test-linter",
		JSONMapping: map[string]string{
			"file":     "file",
			"line":     "line",
			"column":   "column",
			"message":  "message",
			"severity": "severity",
		},
		SeverityMap: map[string]string{
			"error":   "Error",
			"warning": "Warning",
		},
	}

	parsed, err := parseJSON(data, tool, "file:///test.go", "/project")
	if err != nil {
		t.Fatalf("parseJSON() error = %v", err)
	}

	if len(parsed) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(parsed))
	}

	d0 := parsed[0].Diagnostic
	if d0.Message != "syntax error" {
		t.Errorf("d0.Message = %q, want %q", d0.Message, "syntax error")
	}
	if d0.Range.Start.Line != 9 {
		t.Errorf("d0.Line = %d, want %d", d0.Range.Start.Line, 9)
	}
	if d0.Range.Start.Character != 4 {
		t.Errorf("d0.Col = %d, want %d", d0.Range.Start.Character, 4)
	}
	if d0.Source != "test-linter" {
		t.Errorf("d0.Source = %q, want %q", d0.Source, "test-linter")
	}
	if d0.Severity == nil {
		t.Errorf("d0.Severity is nil, want non-nil")
	} else if *d0.Severity != protocol.SeverityError {
		t.Errorf("d0.Severity = %d, want %d", *d0.Severity, protocol.SeverityError)
	}
	expectedURI := protocol.DocumentURI("file:///project/main.go")
	if parsed[0].URI != expectedURI {
		t.Errorf("d0.URI = %q, want %q", parsed[0].URI, expectedURI)
	}
}

func TestParseJSON_MultipleFiles(t *testing.T) {
	data := []byte(`[
		{"file": "src/A.php", "line": 10, "message": "error in A"},
		{"file": "src/B.php", "line": 5, "message": "error in B"}
	]`)

	tool := config.Tool{
		Name: "workspace-linter",
		JSONMapping: map[string]string{
			"file":    "file",
			"line":    "line",
			"message": "message",
		},
	}

	parsed, err := parseJSON(data, tool, "file:///project/test.php", "/project")
	if err != nil {
		t.Fatalf("parseJSON() error = %v", err)
	}

	if len(parsed) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(parsed))
	}

	if parsed[0].URI != "file:///project/src/A.php" {
		t.Errorf("d0.URI = %q, want %q", parsed[0].URI, "file:///project/src/A.php")
	}
	if parsed[1].URI != "file:///project/src/B.php" {
		t.Errorf("d1.URI = %q, want %q", parsed[1].URI, "file:///project/src/B.php")
	}
}

func TestParseCustom_Basic(t *testing.T) {
	output := []byte("/home/user/file.go:10:5: syntax error\n/home/user/file.go:20:1: unused import\n")

	tool := config.Tool{
		Name:       "test-linter",
		LintFormat: "%f:%l:%c: %m",
	}

	parsed, err := parseCustom(output, tool, "file:///home/user/file.go", "/home/user")
	if err != nil {
		t.Fatalf("parseCustom() error = %v", err)
	}

	if len(parsed) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(parsed))
	}

	d0 := parsed[0].Diagnostic
	if d0.Message != "syntax error" {
		t.Errorf("d0.Message = %q, want %q", d0.Message, "syntax error")
	}
	if d0.Range.Start.Line != 9 {
		t.Errorf("d0.Line = %d, want %d", d0.Range.Start.Line, 9)
	}
	if d0.Range.Start.Character != 4 {
		t.Errorf("d0.Col = %d, want %d", d0.Range.Start.Character, 4)
	}
	if d0.Source != "test-linter" {
		t.Errorf("d0.Source = %q, want %q", d0.Source, "test-linter")
	}
}

func TestParseCustom_MultipleFiles(t *testing.T) {
	output := []byte("src/A.php:10: error in A\nsrc/B.php:5: error in B\n")

	tool := config.Tool{
		Name:       "workspace-linter",
		LintFormat: "%f:%l: %m",
	}

	parsed, err := parseCustom(output, tool, "file:///project/test.php", "/project")
	if err != nil {
		t.Fatalf("parseCustom() error = %v", err)
	}

	if len(parsed) != 2 {
		t.Fatalf("expected 2 diagnostics, got %d", len(parsed))
	}

	if parsed[0].URI != "file:///project/src/A.php" {
		t.Errorf("d0.URI = %q, want %q", parsed[0].URI, "file:///project/src/A.php")
	}
	if parsed[1].URI != "file:///project/src/B.php" {
		t.Errorf("d1.URI = %q, want %q", parsed[1].URI, "file:///project/src/B.php")
	}
}

func TestMapSeverityChar(t *testing.T) {
	tests := []struct {
		input    byte
		expected protocol.DiagnosticSeverity
	}{
		{'E', protocol.SeverityError},
		{'e', protocol.SeverityError},
		{'W', protocol.SeverityWarning},
		{'w', protocol.SeverityWarning},
		{'I', protocol.SeverityInformation},
		{'i', protocol.SeverityInformation},
		{'N', protocol.SeverityHint},
		{'n', protocol.SeverityHint},
		{'X', protocol.SeverityError},
	}

	for _, tt := range tests {
		got := mapSeverityChar(tt.input)
		if got != tt.expected {
			t.Errorf("mapSeverityChar(%q) = %d, want %d", tt.input, got, tt.expected)
		}
	}
}
