# analyzer-lsp Requirements

This document captures all explicit and implicit requirements for the analyzer-lsp project. All source code, comments, and documentation must be written exclusively in English. No emojis shall be used in any documentation files.

## 1. Overview

Build a Language Server Protocol (LSP) server written in Go that acts as a generic dispatcher for external static analysis tools (e.g. PHPStan, Psalm, Mago). The server receives LSP text document events from editors, runs configured analysis tools, parses their output, and publishes diagnostics back to the client.

## 2. Explicit Requirements

### 2.1 Language and Environment
- Written in Go, targeting the latest available Go version.
- New project initialized in the current working directory (`/home/mark/src/analyzer-lsp`).

### 2.2 Trigger Events
- Support two LSP document events as triggers:
  - `textDocument/didChange` — fires tools configured with `onChange`.
  - `textDocument/didSave` — fires tools configured with `onSave`.
- It must be configurable per tool which event(s) trigger it.

### 2.3 Debounce Behavior
- A global debounce duration applies to all `onChange` tools by default.
- Each tool may override the global debounce with its own value.
- `onSave` tools execute immediately without any debounce.

### 2.4 Tool Execution Concurrency
- A given tool name must never have more than one running instance at a time.
- If a new event arrives while the tool is already running, the running process must be terminated (via context cancellation) and restarted.
- Results from a cancelled run must be discarded.

### 2.5 Tool Invocation
- Tools are executed as external commands.
- Configuration provides the command, arguments, and a `${INPUT}` placeholder that is replaced with the absolute file path before execution.

### 2.6 Output Parsing
- Two parsing modes must be supported:
  1. **JSON mode**: The tool outputs JSON containing an array of diagnostic objects. A configurable field mapping maps JSON keys to internal fields (`file`, `line`, `column`, `message`, `severity`).
  2. **Custom mode**: The tool outputs plain text per line. A configurable `lint_format` string (simplified Vim errorformat) defines how to extract fields using placeholders.
- Supported placeholders for custom mode: `%f` (file), `%l` (line), `%c` (column), `%m` (message), `%t` (type/severity char), `%e` (end line), `%k` (end column), `%n` (error number).
- No multi-line message support, no push/pop stack semantics.

### 2.7 Exit Code Handling
- Per-tool option `ignore_exit_code` (boolean, default `false`).
- When `false`: if the tool exits with a non-zero code and produces no parseable output, the run is considered a failure and no diagnostics are published for that tool.
- When `true`: the output is always parsed regardless of the exit code.

### 2.8 Diagnostics Only
- The server only needs to support publishing diagnostics (`textDocument/publishDiagnostics`).
- No Code Actions, Quick Fixes, Hover, Completion, or other LSP features are required.

### 2.9 Configuration
- Configuration is loaded from a TOML file.
- Global settings: default debounce and default timeout.
- Per-tool settings: command, args, triggers, debounce override, format, stdin flag, timeout override, field mappings, severity mapping, lint format, ignore exit code.

## 3. Implicit Requirements (Derived from Architecture Decisions)

### 3.1 Language Enforcement
- All Go source code comments must be written in English.
- All documentation files (including this one) must be written in English.
- No emojis in any project documentation or comments.

### 3.2 LSP Protocol Compliance
- Communicate via JSON-RPC 2.0 over standard input/output (stdio transport).
- Implement LSP lifecycle methods: `initialize`, `initialized`, `shutdown`, `exit`.
- Support text document synchronization: `textDocument/didOpen`, `textDocument/didChange`, `textDocument/didSave`, `textDocument/didClose`.
- Use incremental text document sync if the client supports it.
- On initialization, advertise server capabilities. Only `textDocumentSync` capability is required.

### 3.3 In-Memory Document Buffer
- Maintain an in-memory representation of open documents to handle incremental changes.
- Track document version numbers per URI.
- Apply incremental `TextDocumentContentChangeEvent` updates correctly.

### 3.4 stdin and Temporary Files
- Each tool may specify `stdin = true` or `stdin = false`.
- For `onChange` events:
  - If `stdin = true`, the current buffer content is piped to the tool via stdin. The `${INPUT}` placeholder is still replaced with the file path but the tool reads from stdin.
  - If `stdin = false`, the current buffer content is written to a temporary file, and the temporary file path replaces `${INPUT}` in the arguments.
- For `onSave` events:
  - The actual saved file path is used. No temporary file is created.
  - If the tool is configured with `stdin = true`, the file content is still piped to stdin (for tools that prefer stdin even on save).

### 3.5 Timeout Behavior
- A global timeout duration applies to all tools by default. Suggested default: 120 seconds.
- Each tool may override the global timeout.
- If a tool exceeds its timeout, the process is killed and no diagnostics are published for that run.

### 3.6 Severity Mapping
- A per-tool `severity_map` maps the tool's severity values to LSP `DiagnosticSeverity`.
- LSP severity values: `1` = Error, `2` = Warning, `3` = Information, `4` = Hint.
- If `severity_map` is absent, the custom parser uses `%t` where `E`/`e` = Error, `W`/`w` = Warning, `I`/`i` = Information, `N`/`n` = Hint.
- If neither mapping nor `%t` provides severity, diagnostic severity may be omitted (client interprets as Error).

### 3.7 Diagnostic Aggregation
- Diagnostics from all tools for a given URI are aggregated into a single list.
- Each diagnostic's `source` field must identify the originating tool name.
- Every time any tool finishes (or is cancelled), the aggregated diagnostics for that URI must be re-published via `textDocument/publishDiagnostics`.
- A tool that cancels must clear its previous diagnostics from the aggregated list before re-publishing.

### 3.8 Process Lifecycle and Cancellation
- Use Go's `context.Context` with `cancel` to manage process lifetimes.
- On cancellation, send SIGKILL (or rely on `exec.CommandContext` behavior) to ensure the child process terminates.
- After cancellation, wait for the process to fully exit before starting a new instance.

### 3.9 Custom Parser Regex Construction
- Convert `lint_format` strings into anchored regular expressions.
- Each `%X` placeholder becomes a named capture group.
- `%f` must match file paths including optional drive letters (`C:\`) and escaped spaces.
- Example: `%f:%l:%c: %m` becomes `^(?P<f>(?:[[:alpha:]]:)?(?:\\ |[^ ])+?):(?P<l>\d+):(?P<c>\d+): (?P<m>.+)$`.
- Only full-line matches are considered; partial line matches are ignored.

### 3.10 JSON Parser Behavior
- Parse the tool's stdout as JSON. Expect either an array of objects or an object with a known array field.
- If `json_mapping` specifies a `file` key, use it; otherwise assume the diagnostics apply to the trigger document's URI.
- Line and column values from JSON are 1-based in most tools; convert to 0-based LSP positions.
- If line is 0 or missing, default to line 0 (start of file). If column is 0 or missing, default to column 0.

### 3.11 Build and Deployment
- Produce a single statically-linked binary named `analyzer-lsp` (or with `.exe` on Windows).
- Accept a `-c` command-line flag pointing to the TOML configuration file.
- If no config file is provided, search for a default location (e.g. `analyzer-lsp.toml` in the current working directory).

### 3.12 Error Handling
- Log errors to stderr (or a configured log file) but do not crash the server for tool-execution failures.
- Misconfigurations (missing command, invalid format strings) should be detected at startup and reported before accepting LSP connections.
- Invalid TOML or missing required fields must result in a fatal startup error with a clear message.

### 3.13 Testing
- Unit tests must cover:
  - TOML configuration parsing (valid and invalid cases).
  - Custom format string to regex conversion.
  - JSON diagnostic parsing with various mappings.
  - Debounce timer behavior (multiple triggers within debounce window result in single execution).
  - Manager's guarantee that only one instance of a tool runs concurrently.
  - LSP message framing (Content-Length header parsing).
- Integration tests are encouraged but not strictly required for the initial build.

## 4. Non-Requirements

- No support for multi-line errorformat (`%A`, `%C`, `%Z`).
- No support for filename stack push/pop (`%P`, `%Q`, `%O`, `%D`, `%X`).
- No support for CodeActions, CodeLens, Hover, Completion, Formatting, Rename, or any other LSP feature beyond diagnostics and text document sync.
- No support for Pull Diagnostics (`textDocument/diagnostic`); only Push Diagnostics (`textDocument/publishDiagnostics`).
- No workspace-level analysis; analysis scope is the single file that triggered the event.
- No language-specific knowledge is hardcoded; all behavior is driven by configuration.

## 5. Example Configuration

```toml
[global]
debounce_ms = 500
timeout_seconds = 120

[[tools]]
name = "phpstan"
command = "phpstan"
args = ["analyse", "--error-format=json", "${INPUT}"]
triggers = ["onSave"]
debounce_ms = 2000
timeout_seconds = 300
format = "json"
stdin = false
json_mapping = { file = "file", line = "line", column = "column", message = "message", severity = "severity" }
severity_map = { error = "Error", warning = "Warning", notice = "Information" }
ignore_exit_code = false

[[tools]]
name = "mago"
command = "mago"
args = ["check", "${INPUT}"]
triggers = ["onChange"]
timeout_seconds = 60
format = "custom"
stdin = true
lint_format = "%f:%l:%c: %m"
severity_map = { notice = "Information" }
ignore_exit_code = true
```

## 6. Project Structure

```
analyzer-lsp/
├── go.mod
├── go.sum
├── main.go
├── config/
│   ├── config.go
│   └── config_test.go
├── lsp/
│   ├── server.go
│   ├── handler.go
│   ├── types.go
│   └── sync.go
├── analyzer/
│   ├── runner.go
│   ├── manager.go
│   ├── parser.go
│   └── parser_test.go
├── debounce/
│   └── debounce.go
└── AGENTS.md
```

## 7. Acceptance Criteria

- [ ] The server initializes successfully with any LSP client.
- [ ] `textDocument/didOpen` stores the document in memory.
- [ ] `textDocument/didChange` triggers configured `onChange` tools after the configured debounce.
- [ ] `textDocument/didSave` triggers configured `onSave` tools immediately.
- [ ] Diagnostics from all tools for a URI are published as a single `textDocument/publishDiagnostics` notification.
- [ ] Only one instance of a tool runs at a time; new events cancel and restart it.
- [ ] A tool exceeding its timeout is killed and produces no diagnostics.
- [ ] JSON output is parsed correctly using configurable field mappings.
- [ ] Custom text output is parsed correctly using configurable `lint_format` strings.
- [ ] Temporary files are created for `onChange` tools with `stdin = false`.
- [ ] The binary accepts a `-c` flag for configuration.
- [ ] All source code comments are in English.
- [ ] No emojis appear in any project documentation.
