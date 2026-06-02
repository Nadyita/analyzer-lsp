package analyzer

import (
	"context"
	"os/exec"
	"strings"
	"sync"
	"time"

	"analyzer-lsp/config"
	"analyzer-lsp/debounce"
	"analyzer-lsp/logger"
	"analyzer-lsp/protocol"
)

// Manager handles the lifecycle of analysis tools and aggregates diagnostics.
type Manager struct {
	cfg         *config.Config
	store       protocol.DocumentStore
	debouncer   *debounce.Debouncer
	runners     map[string]*runnerState // Key = tool.Command (binary path)
	diagnostics map[protocol.DocumentURI]map[string][]protocol.Diagnostic
	mu          sync.Mutex
	publish     func(uri protocol.DocumentURI, version int32, diagnostics []protocol.Diagnostic)
}

type runnerState struct {
	cancel context.CancelFunc
}

// NewManager creates a new Manager.
func NewManager(cfg *config.Config, store protocol.DocumentStore, publish func(uri protocol.DocumentURI, version int32, diagnostics []protocol.Diagnostic)) *Manager {
	return &Manager{
		cfg:         cfg,
		store:       store,
		debouncer:   debounce.NewDebouncer(),
		runners:     make(map[string]*runnerState),
		diagnostics: make(map[protocol.DocumentURI]map[string][]protocol.Diagnostic),
		publish:     publish,
	}
}

// RunStartupCommands runs any configured startup commands before accepting LSP connections.
func (m *Manager) RunStartupCommands() {
	for i := range m.cfg.Tools {
		tool := &m.cfg.Tools[i]
		if tool.StartupCommand == "" {
			continue
		}
		logger.Infof("Running startup command for tool %s: %s", tool.Name, tool.StartupCommand)
		parts := strings.Fields(tool.StartupCommand)
		if len(parts) == 0 {
			continue
		}
		cmd := exec.Command(parts[0], parts[1:]...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			logger.Errorf("Startup command for tool %s failed: %v (output: %s)", tool.Name, err, string(output))
		} else {
			logger.Infof("Startup command for tool %s succeeded", tool.Name)
		}
	}
}

// TriggerOnStart triggers all tools configured with onStart after initialization.
func (m *Manager) TriggerOnStart() {
	logger.Infof("Trigger onStart")
	for i := range m.cfg.Tools {
		tool := &m.cfg.Tools[i]
		if !tool.TriggeredBy(config.TriggerOnStart) {
			continue
		}
		m.execute(tool, "")
	}
}

// Trigger evaluates which tools should run for the given event and dispatches them.
func (m *Manager) Trigger(uri protocol.DocumentURI, trigger config.TriggerType) {
	logger.Infof("Trigger %s for %s", trigger, uri)
	for i := range m.cfg.Tools {
		tool := &m.cfg.Tools[i]
		if !tool.TriggeredBy(trigger) {
			continue
		}

		debounceMs := tool.DebounceDuration(m.cfg.Global.DebounceMs)
		if trigger == config.TriggerOnSave || trigger == config.TriggerOnStart {
			debounceMs = 0
		}

		if debounceMs > 0 {
			logger.Infof("Debouncing tool %s for %dms", tool.Name, debounceMs)
			delay := time.Duration(debounceMs) * time.Millisecond
			m.debouncer.Debounce(tool.Name, delay, func() {
				m.execute(tool, uri)
			})
		} else {
			// Cancel any pending debounce for this tool before immediate execution.
			m.debouncer.Cancel(tool.Name)
			logger.Infof("Executing tool %s immediately", tool.Name)
			m.execute(tool, uri)
		}
	}
}

// execute runs a single tool, cancelling any previous run of the same binary.
func (m *Manager) execute(tool *config.Tool, uri protocol.DocumentURI) {
	var content string
	if uri != "" {
		if doc, ok := m.store.Get(uri); ok {
			content = doc.Content
		} else {
			logger.Errorf("Document not found in store: %s", uri)
			return
		}
	}

	m.mu.Lock()

	// Cancel any existing runner for this binary.
	if existing, ok := m.runners[tool.Command]; ok {
		logger.Infof("Cancelling previous run of binary %s", tool.Command)
		existing.cancel()
	}

	timeout := time.Duration(tool.TimeoutDuration(m.cfg.Global.TimeoutSeconds)) * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	m.runners[tool.Command] = &runnerState{cancel: cancel}
	m.mu.Unlock()

	logger.Infof("Starting tool %s (timeout=%v stdin=%v)", tool.Name, timeout, tool.Stdin)

	// Run asynchronously.
	go func() {
		defer cancel()

		diagnostics, err := Run(ctx, *tool, uri, content)

		m.mu.Lock()
		delete(m.runners, tool.Command)

		if err != nil {
			logger.Errorf("Tool %s failed: %v", tool.Name, err)
			// Clear diagnostics for all URIs this tool previously reported.
			for u := range m.diagnostics {
				if m.diagnostics[u] == nil {
					m.diagnostics[u] = make(map[string][]protocol.Diagnostic)
				}
				m.diagnostics[u][tool.Name] = []protocol.Diagnostic{}
			}
		} else {
			logger.Infof("Tool %s finished with %d diagnostics", tool.Name, len(diagnostics))

			// Group diagnostics by URI from parsed output.
			perURI := make(map[protocol.DocumentURI][]protocol.Diagnostic)
			for _, pd := range diagnostics {
				perURI[pd.URI] = append(perURI[pd.URI], pd.Diagnostic)
			}

			// Track which URIs this tool previously reported to.
			previouslyReported := make(map[protocol.DocumentURI]struct{})
			for u, perToolMap := range m.diagnostics {
				if _, ok := perToolMap[tool.Name]; ok {
					previouslyReported[u] = struct{}{}
				}
			}

			for diagURI, diags := range perURI {
				if m.diagnostics[diagURI] == nil {
					m.diagnostics[diagURI] = make(map[string][]protocol.Diagnostic)
				}
				// Post-process "full line" diagnostics using the document content.
				if doc, ok := m.store.Get(diagURI); ok {
					adjustFullLineRanges(diags, doc.Content)
				}
				m.diagnostics[diagURI][tool.Name] = diags
			}

			// For URIs that this tool previously reported but no longer has diagnostics,
			// clear the diagnostic list so the client removes them.
			for u := range previouslyReported {
				if _, stillPresent := perURI[u]; !stillPresent {
					m.diagnostics[u][tool.Name] = []protocol.Diagnostic{}
				}
			}
		}

		// Publish aggregated diagnostics for each affected URI.
		affectedURIs := make(map[protocol.DocumentURI]struct{})
		if uri != "" {
			// Single-file mode: always publish for the trigger URI.
			affectedURIs[uri] = struct{}{}
		} else {
			// Workspace mode: publish for all URIs that have diagnostics for this tool.
			for u := range m.diagnostics {
				if _, ok := m.diagnostics[u][tool.Name]; ok {
					affectedURIs[u] = struct{}{}
				}
			}
		}
		m.mu.Unlock()

		for u := range affectedURIs {
			var version int32
			if latestDoc, ok := m.store.Get(u); ok {
				version = latestDoc.Version
			}
			aggregated := aggregateDiagnostics(m.diagnostics[u])
			m.publish(u, version, aggregated)
		}
	}()
}

// aggregateDiagnostics flattens per-tool diagnostics into a single list.
func aggregateDiagnostics(perTool map[string][]protocol.Diagnostic) []protocol.Diagnostic {
	result := make([]protocol.Diagnostic, 0)
	for _, diags := range perTool {
		result = append(result, diags...)
	}
	return result
}

// adjustFullLineRanges shifts the start column of "full line" diagnostics
// (End.Character >= 999999) to the first non-whitespace character on that line.
func adjustFullLineRanges(diagnostics []protocol.Diagnostic, content string) {
	lines := strings.Split(content, "\n")
	for i := range diagnostics {
		diag := &diagnostics[i]
		if diag.Range.End.Character < 999999 {
			continue
		}
		lineIdx := int(diag.Range.Start.Line)
		if lineIdx >= len(lines) {
			continue
		}
		line := lines[lineIdx]
		firstNonWs := 0
		for j, ch := range line {
			if ch != ' ' && ch != '\t' {
				firstNonWs = j
				break
			}
		}
		if uint32(firstNonWs) > diag.Range.Start.Character {
			diag.Range.Start.Character = uint32(firstNonWs)
		}
	}
}

// ClearDiagnostics removes all diagnostics for a URI (called on didClose).
func (m *Manager) ClearDiagnostics(uri protocol.DocumentURI) {
	m.mu.Lock()
	delete(m.diagnostics, uri)
	m.mu.Unlock()
}
