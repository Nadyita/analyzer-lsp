package lsp

import (
	"sync"
	"strings"

	"analyzer-lsp/protocol"
)

// DocumentStore keeps track of open documents.
type DocumentStore struct {
	docs map[protocol.DocumentURI]*protocol.Document
	mu   sync.RWMutex
}

// NewDocumentStore creates a new DocumentStore.
func NewDocumentStore() *DocumentStore {
	return &DocumentStore{
		docs: make(map[protocol.DocumentURI]*protocol.Document),
	}
}

// Open stores a document that was opened by the client.
func (s *DocumentStore) Open(uri protocol.DocumentURI, languageID string, version int32, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.docs[uri] = &protocol.Document{
		URI:        uri,
		LanguageID: languageID,
		Version:    version,
		Content:    text,
	}
}

// Close removes a document from the store.
func (s *DocumentStore) Close(uri protocol.DocumentURI) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.docs, uri)
}

// Get retrieves a document from the store. Implements protocol.DocumentStore.
func (s *DocumentStore) Get(uri protocol.DocumentURI) (*protocol.Document, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	d, ok := s.docs[uri]
	return d, ok
}

// ApplyChanges applies incremental or full content changes to a document.
func (s *DocumentStore) ApplyChanges(uri protocol.DocumentURI, version int32, changes []protocol.TextDocumentContentChangeEvent) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	doc, ok := s.docs[uri]
	if !ok {
		return false
	}

	doc.Version = version
	for _, change := range changes {
		if change.Range == nil {
			doc.Content = change.Text
		} else {
			doc.Content = applyEdit(doc.Content, *change.Range, change.Text)
		}
	}
	return true
}

// applyEdit applies a single text edit to the document content.
func applyEdit(content string, r protocol.Range, newText string) string {
	lines := strings.Split(content, "\n")

	startLine := int(r.Start.Line)
	startChar := int(r.Start.Character)
	endLine := int(r.End.Line)
	endChar := int(r.End.Character)

	if startLine < 0 {
		startLine = 0
	}
	if endLine < 0 {
		endLine = 0
	}
	if startLine >= len(lines) {
		startLine = len(lines) - 1
	}
	if endLine >= len(lines) {
		endLine = len(lines) - 1
	}
	if startLine < 0 {
		startLine = 0
	}
	if endLine < 0 {
		endLine = 0
	}

	prefix := ""
	if startLine >= 0 && startLine < len(lines) {
		line := lines[startLine]
		if startChar > len(line) {
			startChar = len(line)
		}
		if startChar < 0 {
			startChar = 0
		}
		prefix = line[:startChar]
	}

	suffix := ""
	if endLine >= 0 && endLine < len(lines) {
		line := lines[endLine]
		if endChar > len(line) {
			endChar = len(line)
		}
		if endChar < 0 {
			endChar = 0
		}
		suffix = line[endChar:]
	}

	var middleParts []string
	if startLine >= 0 && startLine < len(lines) {
		line := lines[startLine]
		if startChar > len(line) {
			startChar = len(line)
		}
		if startChar < 0 {
			startChar = 0
		}
		middleParts = append(middleParts, line[startChar:])
	}
	for i := startLine + 1; i < endLine; i++ {
		if i >= 0 && i < len(lines) {
			middleParts = append(middleParts, lines[i])
		}
	}
	if endLine > startLine {
		if endLine >= 0 && endLine < len(lines) {
			line := lines[endLine]
			if endChar > len(line) {
				endChar = len(line)
			}
			if endChar < 0 {
				endChar = 0
			}
			middleParts = append(middleParts, line[:endChar])
		}
	}

	newLines := strings.Split(newText, "\n")
	if len(newLines) == 0 {
		newLines = []string{""}
	}
	newLines[0] = prefix + newLines[0]
	lastIdx := len(newLines) - 1
	newLines[lastIdx] = newLines[lastIdx] + suffix

	var result []string
	for i := 0; i < startLine; i++ {
		if i >= 0 && i < len(lines) {
			result = append(result, lines[i])
		}
	}
	result = append(result, newLines...)
	for i := endLine + 1; i < len(lines); i++ {
		if i >= 0 && i < len(lines) {
			result = append(result, lines[i])
		}
	}

	return strings.Join(result, "\n")
}
