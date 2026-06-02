# analyzer-lsp Project Guide

 analyzer-lsp is a Language Server Protocol (LSP) server written in Go that acts as a generic dispatcher for external static analysis tools (e.g. PHPStan, Psalm, Mago, and others). It receives LSP text document events, runs configured tools, parses their output, and publishes diagnostics back to the editor.

## Project Structure

```
analyzer-lsp/
├── go.mod / go.sum           # Go module definition
├── main.go                   # CLI entry point, bootstraps the LSP server
├── config/                   # TOML configuration parsing and validation
│   ├── config.go
│   └── config_test.go
├── protocol/                 # Shared LSP types (DocumentURI, Diagnostic, etc.)
│   ├── types.go              # JSON-RPC and LSP 3.17 Go structs
│   └── document.go           # Document and DocumentStore interfaces
├── lsp/                      # JSON-RPC transport and LSP method handlers
│   ├── server.go             # stdio JSON-RPC message loop
│   ├── handler.go            # initialize, didOpen, didChange, didSave, didClose
│   └── sync.go               # In-memory text document buffer with incremental updates
├── debounce/                 # Per-key debounce timer logic
│   ├── debounce.go
│   └── debounce_test.go
├── analyzer/                 # Tool execution, output parsing, and lifecycle management
│   ├── runner.go             # Executes external commands, handles temp files / stdin / timeouts
│   ├── manager.go            # Guarantees single tool concurrency, aggregates diagnostics
│   ├── parser.go             # JSON and custom (efm-style) output parsing
│   └── parser_test.go
└── zed-extension/            # Zed editor extension
    ├── Cargo.toml            # Rust extension manifest
    ├── extension.toml        # Zed extension metadata
    ├── src/lib.rs            # Extension entry point
    └── README.md             # Extension documentation
```

## Build and Run

```bash
# Build the binary
go build -o analyzer-lsp

# Run with a configuration file
./analyzer-lsp -c /path/to/config.toml
```

The server communicates via JSON-RPC over stdin/stdout (standard LSP transport).

## Configuration (TOML)

Example `analyzer-lsp.toml`:

```toml
[global]
debounce_ms = 500          # default debounce for onChange tools
timeout_seconds = 120      # default process timeout

[[tools]]
name = "phpstan"
command = "phpstan"
args = ["analyse", "--error-format=json", "${INPUT}"]
triggers = ["onSave"]
debounce_ms = 2000         # overrides global
timeout_seconds = 300      # overrides global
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

### Key Configuration Options

- `triggers`: Array of `"onChange"` and/or `"onSave"`.
- `format`: `"json"` or `"custom"`.
- `stdin`: If `true`, the current buffer content is piped to the tool via stdin. If `false` and the trigger is `onChange`, a temporary file is created with the buffer content.
- `lint_format`: Simplified efm-style format string for custom parsing. Supported placeholders:
  - `%f` - file path
  - `%l` - line number
  - `%c` - column number
  - `%m` - message
  - `%t` - single-character severity (E/W/I/N)
  - `%e` - end line (optional)
  - `%k` - end column (optional)
  - `%n` - error number (optional)
- `json_mapping`: Maps JSON keys to internal fields (`file`, `line`, `column`, `message`, `severity`).
- `severity_map`: Maps tool-specific severity strings to LSP severity values (`Error`, `Warning`, `Information`, `Hint`).

## Architecture Overview

### JSON-RPC Server (`lsp/server.go`)
- Reads LSP messages from `stdin` using the standard `Content-Length` header format.
- Dispatches requests (`initialize`, `shutdown`) and notifications (`didOpen`, `didChange`, `didSave`, `didClose`) to the `Handler`.
- Sends responses and notifications back to `stdout`.

### Document Sync (`lsp/sync.go`)
- `DocumentStore` keeps an in-memory copy of opened documents.
- Supports both full-document replacement and incremental text edits.
- Implements `protocol.DocumentStore` so the analyzer manager can read documents.

### Method Handler (`lsp/handler.go`)
- `Initialize` announces server capabilities (only text document sync).
- `DidOpen` opens the document and triggers `onSave` tools (so diagnostics appear immediately).
- `DidChange` applies incremental edits and triggers `onChange` tools (with debounce).
- `DidSave` triggers `onSave` tools immediately.
- `DidClose` removes the document and clears diagnostics.

### Analyzer Manager (`analyzer/manager.go`)
- For every trigger event, evaluates which tools should run.
- For `onChange`: fires after the configured debounce. If a tool is already running, cancels it and restarts.
- For `onSave`: runs immediately, no debounce.
- Ensures only one instance of a given tool runs at a time using a `sync.Mutex` and per-tool `context.CancelFunc`.
- Aggregates diagnostics from all tools per URI and publishes a single `textDocument/publishDiagnostics` notification.

### Tool Runner (`analyzer/runner.go`)
- Executes the tool command with `exec.CommandContext`.
- Replaces `${INPUT}` in arguments with the file path (or a temporary file path for `onChange` + `stdin=false`).
- Pipes buffer content via stdin when `stdin=true`.
- Respects `timeout_seconds` and `ignore_exit_code`.

### Parser (`analyzer/parser.go`)
- **JSON mode**: Parses JSON arrays or objects, extracting fields via configurable mappings. Converts 1-based line/column numbers to 0-based LSP positions.
- **Custom mode**: Compiles `lint_format` strings into anchored regular expressions with named capture groups and extracts diagnostics line by line.

## Important Design Decisions

- **All source code, comments, and documentation must be written exclusively in English.**
- No emojis in any project files.
- The `protocol` package contains shared types used by both `lsp` and `analyzer` to avoid import cycles.
- Diagnostics are **pushed** to the client via `textDocument/publishDiagnostics`; pull diagnostics are not supported.
- Multi-line errorformat (`%A`/`%C`/`%Z`) and filename stack push/pop (`%P`/`%Q`) are **not implemented**.
- The current scope is single-file analysis; workspace-wide analysis is not supported.
- Tools are identified by their **binary path** (`command`) for concurrency control, not by name. This means `mago-fast` and `mago-workspace` (same binary) cannot run at the same time, but `phpstan` and `psalm` can.
- `startup_command` runs synchronously before accepting LSP connections.
- `onStart` tools trigger once after the `initialized` handshake, before any document events.

## Running Tests

```bash
go test ./...
```

## Adding a New Tool

1. Add a `[[tools]]` section to your TOML configuration.
2. Determine whether the tool should trigger on `onChange`, `onSave`, or both.
3. Choose `format = "json"` or `"custom"` based on the tool's output.
4. For JSON, define `json_mapping` to map the tool's field names to the required fields.
5. For custom, define `lint_format` with appropriate `%` placeholders.
6. Set `stdin = true` if the tool can read from stdin; otherwise a temp file will be written for `onChange` events.

## Zed Extension

A Zed editor extension is provided in the `zed-extension/` directory. It locates the `analyzer-lsp` binary (from PATH, workspace root, or configured path) and starts it as a language server. See `zed-extension/README.md` for installation and configuration instructions.

## Future Enhancements (Not Implemented)

- Pull diagnostics (`textDocument/diagnostic`) support.
- Code actions or quick fixes based on tool output.
- Workspace-wide analysis (multiple files / project-level).
- Full Vim errorformat compatibility (multi-line, stack traces, push/pop).
