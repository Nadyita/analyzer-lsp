# analyzer-lsp Zed Extension

This Zed extension integrates [analyzer-lsp](https://github.com/nadybot/analyzer-lsp) as a language server for PHP (and other configurable languages). It provides diagnostics from external static analysis tools like PHPStan, Psalm, and Mago.

## Features

- Runs external analysis tools on file save or change.
- Aggregates diagnostics from multiple tools into a single unified view.
- Supports per-tool debounce and timeout configuration.
- No binary downloads -- builds from source or uses local binary.

## Installation

### Building from source

1. Build the `analyzer-lsp` binary in the project root:
   ```bash
   go build -o analyzer-lsp
   ```

2. Install the Zed extension:
   - Copy or symlink the `zed-extension` directory into your Zed extensions folder:
     - **Linux/macOS:** `~/.config/zed/extensions/`
     - **Windows:** `%LOCALAPPDATA%\Zed\extensions\`

### Using a system-wide binary

If `analyzer-lsp` is in your `PATH`, the extension will find it automatically.

### Using a custom path

Configure a custom binary path in your Zed settings (`~/.config/zed/settings.json`):

```json
{
  "lsp": {
    "analyzer-lsp": {
      "binary": {
        "path": "/absolute/path/to/analyzer-lsp"
      }
    }
  }
}
```

## Configuration

The extension looks for an `analyzer-lsp.toml` configuration file. You can specify a custom path in Zed settings:

```json
{
  "lsp": {
    "analyzer-lsp": {
      "settings": {
        "configPath": "/path/to/analyzer-lsp.toml"
      }
    }
  }
}
```

If no `configPath` is specified, the language server will search for `analyzer-lsp.toml` in the current working directory.

## Example analyzer-lsp.toml

See `analyzer-lsp.toml.example` in the project root for a complete example with PHPStan, Psalm, and Mago.

## Building the Extension

The extension is written in Rust and compiled to WebAssembly for Zed's extension runtime.

Requirements:
- Rust toolchain with `wasm32-wasip1` target: `rustup target add wasm32-wasip1`

Build:
```bash
cd zed-extension
cargo build --release --target wasm32-wasip1
cp target/wasm32-wasip1/release/analyzer_lsp_extension.wasm extension.wasm
```
