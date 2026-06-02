package lsp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"analyzer-lsp/logger"
	"analyzer-lsp/protocol"
)

// Server handles JSON-RPC communication over stdio.
type Server struct {
	reader  *bufio.Reader
	writer  *bufio.Writer
	handler Handler
}

// NotificationWriter provides a way to send notifications from the handler.
type NotificationWriter struct {
	Server *Server
}

// WriteNotification sends a JSON-RPC notification.
func (nw *NotificationWriter) WriteNotification(method string, params interface{}) error {
	msg := struct {
		JSONRPC string      `json:"jsonrpc"`
		Method  string      `json:"method"`
		Params  interface{} `json:"params"`
	}{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
	}
	return nw.Server.writeMessage(msg)
}

// Handler processes LSP requests and notifications.
type Handler interface {
	Initialize(id *json.RawMessage, params protocol.InitializeParams) protocol.ResponseMessage
	Initialized(params protocol.InitializedParams)
	DidOpen(params protocol.DidOpenTextDocumentParams)
	DidChange(params protocol.DidChangeTextDocumentParams)
	DidSave(params protocol.DidSaveTextDocumentParams)
	DidClose(params protocol.DidCloseTextDocumentParams)
	Shutdown(id *json.RawMessage) protocol.ResponseMessage
}

// noopHandler is a no-op implementation of Handler used as default.
type noopHandler struct{}

func (noopHandler) Initialize(id *json.RawMessage, params protocol.InitializeParams) protocol.ResponseMessage {
	return protocol.ResponseMessage{JSONRPC: "2.0", ID: id}
}
func (noopHandler) Initialized(params protocol.InitializedParams)                              {}
func (noopHandler) DidOpen(params protocol.DidOpenTextDocumentParams)                           {}
func (noopHandler) DidChange(params protocol.DidChangeTextDocumentParams)                     {}
func (noopHandler) DidSave(params protocol.DidSaveTextDocumentParams)                         {}
func (noopHandler) DidClose(params protocol.DidCloseTextDocumentParams)                       {}
func (noopHandler) Shutdown(id *json.RawMessage) protocol.ResponseMessage                   { return protocol.ResponseMessage{JSONRPC: "2.0", ID: id} }

// NewServer creates a new LSP server reading from in and writing to out.
func NewServer(in io.Reader, out io.Writer) *Server {
	return &Server{
		reader:  bufio.NewReader(in),
		writer:  bufio.NewWriter(out),
		handler: noopHandler{},
	}
}

// SetHandler sets the LSP method handler on the server.
func (s *Server) SetHandler(handler Handler) {
	s.handler = handler
}

// Run starts the JSON-RPC message loop.
func (s *Server) Run() error {
	for {
		msg, err := s.readMessage()
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		if msg.ID != nil {
			// Request
			resp := s.handleRequest(msg)
			if err := s.writeMessage(resp); err != nil {
				logger.Errorf("failed to write response: %v", err)
			}
		} else {
			// Notification
			s.handleNotification(msg)
		}
	}
}

// readMessage reads a single JSON-RPC message from the input.
func (s *Server) readMessage() (protocol.RequestMessage, error) {
	var contentLength int

	// Read headers.
	for {
		line, err := s.reader.ReadString('\n')
		if err != nil {
			return protocol.RequestMessage{}, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			break
		}
		if strings.HasPrefix(line, "Content-Length:") {
			val := strings.TrimSpace(line[len("Content-Length:"):])
			contentLength, _ = strconv.Atoi(val)
		}
	}

	if contentLength <= 0 {
		return protocol.RequestMessage{}, fmt.Errorf("invalid or missing Content-Length")
	}

	body := make([]byte, contentLength)
	if _, err := io.ReadFull(s.reader, body); err != nil {
		return protocol.RequestMessage{}, fmt.Errorf("failed to read message body: %w", err)
	}

	var msg protocol.RequestMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		return protocol.RequestMessage{}, fmt.Errorf("failed to unmarshal JSON-RPC message: %w", err)
	}

	return msg, nil
}

// writeMessage writes a JSON-RPC message with proper Content-Length header.
func (s *Server) writeMessage(msg interface{}) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	header := fmt.Sprintf("Content-Length: %d\r\n\r\n", len(body))
	if _, err := s.writer.WriteString(header); err != nil {
		return err
	}
	if _, err := s.writer.Write(body); err != nil {
		return err
	}
	return s.writer.Flush()
}

// handleRequest dispatches JSON-RPC requests to the handler.
func (s *Server) handleRequest(msg protocol.RequestMessage) protocol.ResponseMessage {
	var resp protocol.ResponseMessage
	resp.JSONRPC = "2.0"
	resp.ID = msg.ID

	switch msg.Method {
	case "initialize":
		var params protocol.InitializeParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			resp.Error = &protocol.ResponseError{
				Code:    protocol.InvalidParams,
				Message: fmt.Sprintf("invalid initialize params: %v", err),
			}
			return resp
		}
		return s.handler.Initialize(msg.ID, params)
	case "shutdown":
		return s.handler.Shutdown(msg.ID)
	default:
		resp.Error = &protocol.ResponseError{
			Code:    protocol.MethodNotFound,
			Message: fmt.Sprintf("method not found: %s", msg.Method),
		}
		return resp
	}
}

// handleNotification dispatches JSON-RPC notifications to the handler.
func (s *Server) handleNotification(msg protocol.RequestMessage) {
	switch msg.Method {
	case "initialized":
		var params protocol.InitializedParams
		_ = json.Unmarshal(msg.Params, &params)
		s.handler.Initialized(params)
	case "textDocument/didOpen":
		var params protocol.DidOpenTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			logger.Errorf("failed to unmarshal didOpen: %v", err)
			return
		}
		s.handler.DidOpen(params)
	case "textDocument/didChange":
		var params protocol.DidChangeTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			logger.Errorf("failed to unmarshal didChange: %v", err)
			return
		}
		s.handler.DidChange(params)
	case "textDocument/didSave":
		var params protocol.DidSaveTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			logger.Errorf("failed to unmarshal didSave: %v", err)
			return
		}
		s.handler.DidSave(params)
	case "textDocument/didClose":
		var params protocol.DidCloseTextDocumentParams
		if err := json.Unmarshal(msg.Params, &params); err != nil {
			logger.Errorf("failed to unmarshal didClose: %v", err)
			return
		}
		s.handler.DidClose(params)
	case "$/cancelRequest":
		// No-op for now.
	default:
		// Ignore unknown notifications.
	}
}
