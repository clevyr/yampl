package visitor

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"go.yaml.in/yaml/v4"
)

func TestNodeError_AnnotateSource(t *testing.T) {
	const src = "a:\n\tb: c #yampl {{ .d }}"

	tests := []struct {
		name string
		node *yaml.Node
		tmpl string
		want string
	}{
		{"template", &yaml.Node{Line: 2, Column: 5}, "{{ .d }}", "> 2 | \tb: c #yampl {{ .d }}\n      \t            ^"},
		{"value", &yaml.Node{Line: 2, Column: 5}, "", "> 2 | \tb: c #yampl {{ .d }}\n      \t   ^"},
		{"out of range", &yaml.Node{Line: 3, Column: 1}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := NewNodeError(errors.New("test"), "a.yaml", tt.node, tt.tmpl)
			assert.Equal(t, tt.want, err.AnnotateSource(src))
		})
	}
}
