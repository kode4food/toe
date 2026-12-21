package view

type (
	// Indenter computes indentation for a new line inserted at a point in a document
	Indenter func(at NewlinePoint) (string, bool)

	// NewlinePoint is the document and the point a newline is inserted at
	NewlinePoint struct {
		Doc  *Document
		Line int
		Pos  int
	}
)

// SetIndenter installs syntax-aware indentation support
func (e *Editor) SetIndenter(p Indenter) {
	e.indenter = p
}

// IndentForNewline returns syntax-aware indentation when a provider exists
func (e *Editor) IndentForNewline(at NewlinePoint) (string, bool) {
	if e.indenter == nil {
		return "", false
	}
	return e.indenter(at)
}
