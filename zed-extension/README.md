# Zed Extension - analyzer-lsp

This Zed extension integrates the `analyzer-lsp` language server. It provides diagnostics from external static analysis tools like PHPStan, Psalm, and Mago.

## Features

- **Automatic installation**: Downloads the correct binary for your platform from GitHub Releases
- Supports PHP and other configurable languages
- Runs external analysis tools on file save or change
- Aggregates diagnostics from multiple tools into a single unified view

## Installation

Simply install the extension from Zed's extension marketplace:

1. Open Zed
2. Press `Ctrl+Shift+X` (or `Cmd+Shift+X` on macOS)
3. Search for "analyzer-lsp"
4. Click Install

The extension will automatically download and install the correct binary for your platform.

## How It Works

On first run, the extension:

1. Detects your platform and architecture
2. Downloads the matching asset from the **latest** GitHub release via:
   ```
   https://github.com/Nadyita/analyzer-lsp/releases/latest/download/analyzer-lsp-{arch}-{os}.{ext}
   ```
3. Extracts and installs the binary
4. Caches it for future use

GitHub automatically redirects `/latest/download/` to the actual newest release.

## Binary Resolution Order

The extension looks for `analyzer-lsp` in this order:

1. **User-configured path** (from Zed settings)
2. **System PATH**
3. **Cached download** (from previous automatic install)
4. **Local workspace binary** (`analyzer-lsp` in project root)
5. **GitHub latest release** (automatic download)

## Configuration

### Custom Binary Path

If you want to use your own build, add to your Zed settings (`~/.config/zed/settings.json`):

```json
{
  "lsp": {
    "analyzer-lsp": {
      "binary": {
        "path": "/absolute/path/to/analyzer-lsp"
      },
      "settings": {
        "configPath": "/absolute/path/to/analyzer-lsp.toml"
      }
    }
  }
}
```

### Custom Configuration File

If no `configPath` is specified, the language server searches for `analyzer-lsp.toml` in the current working directory.

See `analyzer-lsp.toml.example` in the project root for a complete example with PHPStan, Psalm, and Mago.

## Supported Platforms

| Platform | Architecture | Status |
|----------|--------------|--------|
| Linux    | amd64        | ✅     |
| Linux    | arm64        | ✅     |
| macOS    | amd64        | ✅     |
| macOS    | arm64        | ✅     |
| Windows  | amd64        | ✅     |

Asset names follow the pattern: `analyzer-lsp-{arch}-{os}.{ext}`
- Linux: `analyzer-lsp-amd64-linux.tar.gz`, `analyzer-lsp-arm64-linux.tar.gz`
- macOS: `analyzer-lsp-amd64-darwin.tar.gz`, `analyzer-lsp-arm64-darwin.tar.gz`
- Windows: `analyzer-lsp-amd64-windows.zip`

## Troubleshooting

### "Could not find the 'analyzer-lsp' binary"

1. **Check your internet connection** - the extension needs to download the binary
2. **Check Zed logs** for download errors:
   - Linux: `~/.local/share/zed/logs/`
   - macOS: `~/Library/Application Support/Zed/logs/`
3. **Build manually** as fallback:
   ```bash
   cd /path/to/analyzer-lsp
   go build -o analyzer-lsp main.go
   ```
   Then configure the path in Zed settings.

### "no release asset found matching ..."

Your platform/architecture combination might not have a pre-built binary yet. Please:

1. Check [GitHub Releases](https://github.com/nadybot/analyzer-lsp/releases) for available builds
2. Build from source and configure the path manually

## Building from Source

### Prerequisites

- Go 1.20+
- Rust toolchain with `wasm32-wasip1` target:
  ```bash
  rustup target add wasm32-wasip1
  ```

### Build the Go binary

```bash
cd /path/to/analyzer-lsp
go build -ldflags "-s -w" -trimpath -o analyzer-lsp main.go
```

### Build the Zed extension

```bash
cd zed-extension
cargo build --release --target wasm32-wasip1
```

### Development install

```bash
ln -s /path/to/analyzer-lsp/zed-extension ~/.config/zed/extensions/analyzer-lsp
```

## License

This project is licensed under the same terms as `analyzer-lsp`.
