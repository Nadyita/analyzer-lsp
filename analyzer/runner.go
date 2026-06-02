package analyzer

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"analyzer-lsp/config"
	"analyzer-lsp/logger"
	"analyzer-lsp/protocol"
)

// Run executes a single analysis tool and returns the parsed diagnostics with their target URIs.
func Run(ctx context.Context, tool config.Tool, uri protocol.DocumentURI, content string) ([]ParsedDiagnostic, error) {
	// Build the command arguments, replacing ${INPUT} with the actual file path.
	filePath := string(uri)
	if strings.HasPrefix(filePath, "file://") {
		filePath = filePath[len("file://"):]
	}

	logger.Infof("Preparing tool %s for file %s", tool.Name, filePath)

	// For onChange with stdin=false, write content to a temp file.
	var tempFile string
	var cleanup func()

	isTemp := content != "" && !tool.Stdin
	if isTemp {
		f, err := os.CreateTemp("", fmt.Sprintf("analyzer-lsp-%s-*.tmp", tool.Name))
		if err != nil {
			return nil, fmt.Errorf("failed to create temp file: %w", err)
		}
		if _, err := f.WriteString(content); err != nil {
			f.Close()
			os.Remove(f.Name())
			return nil, fmt.Errorf("failed to write temp file: %w", err)
		}
		f.Close()
		tempFile = f.Name()
		cleanup = func() { os.Remove(tempFile) }
		defer cleanup()
		filePath = tempFile
		logger.Infof("Wrote temp file for tool %s: %s", tool.Name, tempFile)
	}

	args := make([]string, len(tool.Args))
	for i, arg := range tool.Args {
		args[i] = strings.ReplaceAll(arg, "${INPUT}", filePath)
	}

	logger.Infof("Executing: %s %v", tool.Command, args)

	cmd := exec.CommandContext(ctx, tool.Command, args...)

	if tool.Stdin {
		cmd.Stdin = strings.NewReader(content)
		logger.Infof("Piping stdin to tool %s (%d bytes)", tool.Name, len(content))
	}

	output, err := cmd.CombinedOutput()

	logger.Infof("Tool %s finished, output length: %d bytes, err=%v", tool.Name, len(output), err)

	// If context was cancelled (e.g. by a newer trigger), return no diagnostics.
	if ctx.Err() != nil {
		logger.Errorf("Tool %s context error: %v", tool.Name, ctx.Err())
		return nil, ctx.Err()
	}

	// Handle timeout.
	if ctx.Err() == context.DeadlineExceeded {
		return nil, fmt.Errorf("tool %q exceeded timeout", tool.Name)
	}

	// Handle exit code.
	if err != nil {
		if !tool.IgnoreExitCode {
			if len(output) == 0 {
				return nil, fmt.Errorf("tool %q exited with error and no output: %w", tool.Name, err)
			}
			logger.Infof("Tool %q exited with non-zero code, but has output to parse", tool.Name)
			// Non-zero exit code but we have output; parse what we can.
		} else {
			// Even when ignoring exit codes, log the error for diagnostics.
			logger.Infof("Tool %q exited with error (ignored): %v", tool.Name, err)
		}
	}

	// Parse diagnostics.
	cwd, _ := os.Getwd()
	diagnostics, parseErr := ParseDiagnostics(output, tool, uri, cwd)
	if parseErr != nil {
		return nil, fmt.Errorf("tool %q output parse error: %w", tool.Name, parseErr)
	}

	return diagnostics, nil
}

// RunWithTimeout wraps Run with a configurable timeout.
func RunWithTimeout(tool config.Tool, uri protocol.DocumentURI, content string) ([]ParsedDiagnostic, error) {
	timeout := time.Duration(tool.TimeoutDuration(120)) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return Run(ctx, tool, uri, content)
}
