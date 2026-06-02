package lsp

import (
	"encoding/json"

	"analyzer-lsp/analyzer"
	"analyzer-lsp/config"
	"analyzer-lsp/logger"
	"analyzer-lsp/protocol"
)

// MethodHandler implements the Handler interface.
type MethodHandler struct {
	Config  *config.Config
	Store   *DocumentStore
	Manager *analyzer.Manager
	Writer  *NotificationWriter
}

// NewMethodHandler creates a new MethodHandler.
func NewMethodHandler(cfg *config.Config, store *DocumentStore, writer *NotificationWriter) *MethodHandler {
	publish := func(uri protocol.DocumentURI, version int32, diags []protocol.Diagnostic) {
		// Ensure we never send nil as diagnostics; clients expect [] not null.
		if diags == nil {
			diags = []protocol.Diagnostic{}
		}
		logger.Infof("Publishing %d diagnostics for %s (version %d)", len(diags), uri, version)
		err := writer.WriteNotification("textDocument/publishDiagnostics", protocol.PublishDiagnosticsParams{
			URI:         uri,
			Version:     &version,
			Diagnostics: diags,
		})
		if err != nil {
			logger.Errorf("Failed to publish diagnostics: %v", err)
		}
	}
	mgr := analyzer.NewManager(cfg, store, publish)
	return &MethodHandler{
		Config:  cfg,
		Store:   store,
		Manager: mgr,
		Writer:  writer,
	}
}

// Initialize handles the initialize request.
func (h *MethodHandler) Initialize(id *json.RawMessage, params protocol.InitializeParams) protocol.ResponseMessage {
	logger.Infof("Handling initialize request")
	var resp protocol.ResponseMessage
	resp.JSONRPC = "2.0"
	resp.ID = id
	resp.Result = protocol.InitializeResult{
		Capabilities: protocol.ServerCapabilities{
			TextDocumentSync: &protocol.TextDocumentSyncOptions{
				OpenClose: true,
				Change:    protocol.Incremental,
				Save:      &protocol.SaveOptions{IncludeText: true},
			},
		},
		ServerInfo: &protocol.ServerInfo{
			Name:    "analyzer-lsp",
			Version: "0.1.0",
		},
	}
	return resp
}

// Initialized handles the initialized notification.
func (h *MethodHandler) Initialized(params protocol.InitializedParams) {
	logger.Infof("Client initialized")
	// Run startup commands before any triggers.
	h.Manager.RunStartupCommands()
	// Trigger onStart tools after initialization is complete.
	h.Manager.TriggerOnStart()
}

// DidOpen handles the textDocument/didOpen notification.
func (h *MethodHandler) DidOpen(params protocol.DidOpenTextDocumentParams) {
	logger.Infof("Document opened: %s (language=%s version=%d)", params.TextDocument.URI, params.TextDocument.LanguageID, params.TextDocument.Version)
	h.Store.Open(params.TextDocument.URI, params.TextDocument.LanguageID, params.TextDocument.Version, params.TextDocument.Text)
	// No tool triggers here; onStart tools were already triggered during initialization.
}

// DidChange handles the textDocument/didChange notification.
func (h *MethodHandler) DidChange(params protocol.DidChangeTextDocumentParams) {
	logger.Infof("Document changed: %s (version=%d changes=%d)", params.TextDocument.URI, params.TextDocument.Version, len(params.ContentChanges))
	if ok := h.Store.ApplyChanges(params.TextDocument.URI, params.TextDocument.Version, params.ContentChanges); !ok {
		logger.Errorf("Failed to apply changes for %s", params.TextDocument.URI)
		return
	}
	h.Manager.Trigger(params.TextDocument.URI, config.TriggerOnChange)
}

// DidSave handles the textDocument/didSave notification.
func (h *MethodHandler) DidSave(params protocol.DidSaveTextDocumentParams) {
	logger.Infof("Document saved: %s", params.TextDocument.URI)
	if params.Text != nil {
		if doc, ok := h.Store.Get(params.TextDocument.URI); ok {
			doc.Content = *params.Text
		}
	}
	h.Manager.Trigger(params.TextDocument.URI, config.TriggerOnSave)
}

// DidClose handles the textDocument/didClose notification.
func (h *MethodHandler) DidClose(params protocol.DidCloseTextDocumentParams) {
	logger.Infof("Document closed: %s", params.TextDocument.URI)
	h.Store.Close(params.TextDocument.URI)
	h.Manager.ClearDiagnostics(params.TextDocument.URI)
}

// Shutdown handles the shutdown request.
func (h *MethodHandler) Shutdown(id *json.RawMessage) protocol.ResponseMessage {
	logger.Infof("Handling shutdown request")
	var resp protocol.ResponseMessage
	resp.JSONRPC = "2.0"
	resp.ID = id
	resp.Result = nil
	return resp
}
