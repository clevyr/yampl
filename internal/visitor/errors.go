package visitor

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// ErrUnexpectedType is returned when a template does not produce the type of its tag.
var ErrUnexpectedType = errors.New("template result does not match tag")

func NewNodeError(err error, name string, node *yaml.Node, tmpl string) NodeError {
	return NodeError{
		err:  err,
		name: name,
		node: node,
		tmpl: tmpl,
	}
}

type NodeError struct {
	err  error
	name string
	node *yaml.Node
	tmpl string
}

func (e NodeError) Error() string {
	return fmt.Sprintf("%s:%d:%d: %s", e.name, e.node.Line, e.node.Column, e.err)
}

func (e NodeError) Unwrap() error {
	return e.err
}

// AnnotateSource returns the line of src that caused the error, with a caret
// pointing to the template.
func (e NodeError) AnnotateSource(src string) string {
	lines := strings.Split(src, "\n")
	if e.node.Line < 1 || e.node.Line > len(lines) {
		return ""
	}
	line := strings.TrimSuffix(lines[e.node.Line-1], "\r")

	before := string([]rune(line)[:min(max(e.node.Column-1, 0), len([]rune(line)))])
	if i := strings.LastIndex(line, e.tmpl); e.tmpl != "" && i != -1 {
		before = line[:i]
	}

	// Keep tabs so that the caret lines up
	pad := strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		return ' '
	}, before)

	gutter := fmt.Sprintf("> %d | ", e.node.Line)
	return gutter + line + "\n" + strings.Repeat(" ", len(gutter)) + pad + "^"
}
