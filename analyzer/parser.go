package analyzer

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"analyzer-lsp/config"
	"analyzer-lsp/protocol"
)

// ParsedDiagnostic holds a diagnostic together with its target URI.
type ParsedDiagnostic struct {
	URI        protocol.DocumentURI
	Diagnostic protocol.Diagnostic
}

// ParseDiagnostics parses the output of a tool into LSP diagnostics.
func ParseDiagnostics(output []byte, tool config.Tool, targetURI protocol.DocumentURI, cwd string) ([]ParsedDiagnostic, error) {
	switch tool.Format {
	case config.FormatJSON:
		return parseJSON(output, tool, targetURI, cwd)
	case config.FormatCustom:
		return parseCustom(output, tool, targetURI, cwd)
	default:
		return nil, fmt.Errorf("unsupported format %q", tool.Format)
	}
}

// parseJSON parses JSON output using configurable field mappings.
func parseJSON(output []byte, tool config.Tool, targetURI protocol.DocumentURI, cwd string) ([]ParsedDiagnostic, error) {
	var raw interface{}
	if err := json.Unmarshal(output, &raw); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON output: %w", err)
	}

	var entries []map[string]interface{}
	switch v := raw.(type) {
	case []interface{}:
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				entries = append(entries, m)
			}
		}
	case map[string]interface{}:
		for _, field := range []string{"files", "errors", "diagnostics", "results", "messages"} {
			if arr, ok := v[field].([]interface{}); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]interface{}); ok {
						entries = append(entries, m)
					}
				}
				break
			}
		}
		if len(entries) == 0 {
			entries = append(entries, v)
		}
	default:
		return nil, fmt.Errorf("unsupported JSON structure")
	}

	var result []ParsedDiagnostic
	for _, entry := range entries {
		diag, uri, err := jsonEntryToDiagnostic(entry, tool, targetURI, cwd)
		if err != nil {
			continue
		}
		result = append(result, ParsedDiagnostic{URI: uri, Diagnostic: diag})
	}
	return result, nil
}

func jsonEntryToDiagnostic(entry map[string]interface{}, tool config.Tool, targetURI protocol.DocumentURI, cwd string) (protocol.Diagnostic, protocol.DocumentURI, error) {
	var diag protocol.Diagnostic
	m := tool.JSONMapping

	// File (optional) - if present, resolve to absolute URI. Otherwise fall back to targetURI.
	uri := targetURI
	if fileKey, ok := m["file"]; ok && fileKey != "" {
		if fileVal, ok := entry[fileKey]; ok {
			if fileStr, ok := fileVal.(string); ok && fileStr != "" {
				uri = resolveFileURI(fileStr, cwd)
			}
		}
	}

	line := uint32(0)
	if lineKey, ok := m["line"]; ok && lineKey != "" {
		if lineVal, ok := entry[lineKey]; ok {
			line = extractUint32(lineVal)
		}
	}
	if line > 0 {
		line--
	}

	col := uint32(0)
	hasColumn := false
	if colKey, ok := m["column"]; ok && colKey != "" {
		if colVal, ok := entry[colKey]; ok {
			col = extractUint32(colVal)
			hasColumn = true
		}
	}
	if col > 0 {
		col--
	}

	msg := ""
	if msgKey, ok := m["message"]; ok && msgKey != "" {
		if msgVal, ok := entry[msgKey]; ok {
			msg = extractString(msgVal)
		}
	}
	if msg == "" {
		return diag, uri, fmt.Errorf("missing message")
	}

	if sevKey, ok := m["severity"]; ok && sevKey != "" {
		if sevVal, ok := entry[sevKey]; ok {
			sevStr := extractString(sevVal)
			if sevStr != "" {
				sev := protocol.DiagnosticSeverity(tool.ResolveSeverity(sevStr).ToProtocolSeverity())
				diag.Severity = &sev
			}
		}
	}

	endCol := col
	if !hasColumn {
		endCol = 999999
	}

	diag.Range = protocol.Range{
		Start: protocol.Position{Line: line, Character: col},
		End:   protocol.Position{Line: line, Character: endCol},
	}
	diag.Message = msg
	diag.Source = tool.Name

	return diag, uri, nil
}

func resolveFileURI(fileStr, cwd string) protocol.DocumentURI {
	if !filepath.IsAbs(fileStr) {
		fileStr = filepath.Join(cwd, fileStr)
	}
	return protocol.DocumentURI("file://" + fileStr)
}

func extractUint32(v interface{}) uint32 {
	switch val := v.(type) {
	case float64:
		return uint32(val)
	case int:
		return uint32(val)
	case int64:
		return uint32(val)
	case uint32:
		return val
	case string:
		if i, err := strconv.Atoi(val); err == nil {
			return uint32(i)
		}
	}
	return 0
}

func extractString(v interface{}) string {
	switch val := v.(type) {
	case string:
		return val
	case float64:
		if val == float64(int64(val)) {
			return strconv.FormatInt(int64(val), 10)
		}
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case bool:
		return strconv.FormatBool(val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// parseCustom parses plain text output using a configurable lint_format regex.
func parseCustom(output []byte, tool config.Tool, targetURI protocol.DocumentURI, cwd string) ([]ParsedDiagnostic, error) {
	re, err := compileLintFormat(tool.LintFormat)
	if err != nil {
		return nil, fmt.Errorf("failed to compile lint_format %q: %w", tool.LintFormat, err)
	}

	var result []ParsedDiagnostic
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}

		matches := re.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		diag, uri, err := matchToDiagnostic(matches, re.SubexpNames(), tool, targetURI, cwd)
		if err != nil {
			continue
		}
		result = append(result, ParsedDiagnostic{URI: uri, Diagnostic: diag})
	}
	return result, nil
}

// compileLintFormat converts an efm-like format string into a compiled regular expression.
func compileLintFormat(format string) (*regexp.Regexp, error) {
	var sb strings.Builder

	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			runeVal := format[i]
			switch runeVal {
			case '.', '+', '*', '?', '(', ')', '[', ']', '{', '}', '^', '$', '|', '\\':
				sb.WriteByte('\\')
			}
			sb.WriteByte(runeVal)
			continue
		}

		if i+1 >= len(format) {
			sb.WriteString("%")
			continue
		}

		if format[i+1] == '%' {
			sb.WriteString("%")
			i++
			continue
		}

		placeholder := format[i+1]
		i++

		switch placeholder {
		case 'f':
			sb.WriteString(efmFilePattern())
		case 'l':
			sb.WriteString(`(?P<l>\d+)`)
		case 'c':
			sb.WriteString(`(?P<c>\d+)`)
		case 'e':
			sb.WriteString(`(?P<e>\d+)`)
		case 'k':
			sb.WriteString(`(?P<k>\d+)`)
		case 'n':
			sb.WriteString(`(?P<n>\d+)`)
		case 't':
			sb.WriteString(`(?P<t>.)`)
		case 'm':
			sb.WriteString(`(?P<m>.+)`)
		default:
			sb.WriteString("%")
			sb.WriteByte(placeholder)
		}
	}

	pattern := "^(?:" + sb.String() + ")$"
	return regexp.Compile(pattern)
}

// efmFilePattern returns a regex pattern for matching file paths.
func efmFilePattern() string {
	return `(?P<f>(?:[A-Za-z]:)?(?:\\ |[^\s])+)`
}

// matchToDiagnostic converts regex match groups into an LSP diagnostic.
func matchToDiagnostic(matches []string, names []string, tool config.Tool, targetURI protocol.DocumentURI, cwd string) (protocol.Diagnostic, protocol.DocumentURI, error) {
	groups := make(map[string]string)
	for i, name := range names {
		if i < len(matches) && name != "" {
			groups[name] = matches[i]
		}
	}

	msg := groups["m"]
	if msg == "" {
		return protocol.Diagnostic{}, targetURI, fmt.Errorf("missing message")
	}

	// Resolve URI from %f if present, otherwise use targetURI.
	uri := targetURI
	if fileStr, ok := groups["f"]; ok && fileStr != "" {
		uri = resolveFileURI(fileStr, cwd)
	}

	line := uint32(0)
	if v, ok := groups["l"]; ok {
		if i, err := strconv.Atoi(v); err == nil && i > 0 {
			line = uint32(i - 1)
		}
	}

	col := uint32(0)
	hasColumn := false
	if v, ok := groups["c"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil && i > 0 {
			col = uint32(i - 1)
			hasColumn = true
		}
	}

	endLine := line
	if v, ok := groups["e"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil && i > 0 {
			endLine = uint32(i - 1)
		}
	}

	endCol := uint32(0)
	if v, ok := groups["k"]; ok && v != "" {
		if i, err := strconv.Atoi(v); err == nil && i > 0 {
			endCol = uint32(i - 1)
		}
	} else if hasColumn {
		endCol = col
	}

	var diag protocol.Diagnostic
	if !hasColumn {
		diag.Range = protocol.Range{
			Start: protocol.Position{Line: line, Character: col},
			End:   protocol.Position{Line: endLine, Character: 999999},
		}
	} else {
		diag.Range = protocol.Range{
			Start: protocol.Position{Line: line, Character: col},
			End:   protocol.Position{Line: endLine, Character: endCol},
		}
	}
	diag.Message = msg
	diag.Source = tool.Name

	if sevChar, ok := groups["t"]; ok && sevChar != "" {
		sev := mapSeverityChar(sevChar[0])
		diag.Severity = &sev
	}

	return diag, uri, nil
}

func mapSeverityChar(c byte) protocol.DiagnosticSeverity {
	switch c {
	case 'E', 'e':
		return protocol.SeverityError
	case 'W', 'w':
		return protocol.SeverityWarning
	case 'I', 'i':
		return protocol.SeverityInformation
	case 'N', 'n':
		return protocol.SeverityHint
	default:
		return protocol.SeverityError
	}
}
