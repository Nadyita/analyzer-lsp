package protocol

// Document holds the in-memory state of an open text document.
type Document struct {
	URI        DocumentURI
	LanguageID string
	Version    int32
	Content    string
}

// DocumentStore provides read access to documents managed by the LSP server.
type DocumentStore interface {
	Get(uri DocumentURI) (*Document, bool)
}
