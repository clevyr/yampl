package parser

import (
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v4"
)

// File is a parsed YAML file.
type File struct {
	Docs    []*yaml.Node
	markers *markers
}

// Parse parses src, which must use "\n" line breaks. Details that the YAML parser would
// lose are kept if possible, see HasMarkers.
func Parse(src string) (*File, error) {
	docs, err := decode(src)
	if err != nil {
		return nil, err
	}

	m := newMarkers()
	marked, err := decode(m.add(src, docs))
	m.removeEmptyValues(marked)
	if err != nil || !m.equal(docs, marked) {
		return &File{Docs: docs}, nil //nolint:nilerr // src is valid, so continue without markers
	}
	return &File{Docs: marked, markers: &m}, nil
}

// HasMarkers reports whether blank lines and comments on empty values were kept.
func (f *File) HasMarkers() bool {
	return f.markers != nil
}

// RestoreBlankLines restores the blank lines in s, which is the result of encoding f.
func (f *File) RestoreBlankLines(s string) string {
	if f.markers == nil {
		return s
	}
	return f.markers.removeBlankLines(s)
}

func decode(s string) ([]*yaml.Node, error) {
	var docs []*yaml.Node
	decoder := yaml.NewDecoder(strings.NewReader(s))
	for {
		var n yaml.Node
		if err := decoder.Decode(&n); err != nil {
			if errors.Is(err, io.EOF) {
				return docs, nil
			}
			return nil, err
		}
		docs = append(docs, &n)
	}
}
