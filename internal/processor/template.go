package processor

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/clevyr/yampl/internal/config"
	"github.com/clevyr/yampl/internal/parser"
	"github.com/clevyr/yampl/internal/visitor"
	"go.yaml.in/yaml/v4"
)

func templateReader(conf *config.Config, path string, r io.Reader) (string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return "", err
	}

	crlf := bytes.Contains(b, []byte("\r\n"))
	src := strings.ReplaceAll(string(b), "\r\n", "\n")

	// The header is copied as-is. Only its marker is parsed, preceded by line breaks
	// to keep line numbers.
	header, body := splitHeader(src)
	if n := strings.Count(header, "\n"); n != 0 {
		src = strings.Repeat("\n", n-1) + docSeparator + body
	}

	file, err := parser.Parse(src)
	if err != nil {
		return "", err
	}
	if len(file.Docs) == 0 {
		// Nothing to template, but the file may contain comments
		return string(b), nil
	}
	if !file.HasMarkers() {
		slog.Warn("Failed to preserve blank lines and comments on empty values", "file", path)
	}

	v := visitor.NewTemplateComments(conf, path)
	for _, doc := range file.Docs {
		if err := v.Run(doc); err != nil {
			var nodeErr visitor.NodeError
			if errors.As(err, &nodeErr) {
				return "", fmt.Errorf("%w\n%s", err, nodeErr.AnnotateSource(src))
			}
			return "", err
		}
	}

	s, err := encode(conf, file.Docs)
	if err != nil {
		return "", err
	}

	s = header + file.RestoreBlankLines(s)
	if crlf {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	return s, nil
}

func encode(conf *config.Config, docs []*yaml.Node) (string, error) {
	var buf strings.Builder
	for i, doc := range docs {
		if i != 0 {
			buf.WriteString(docSeparator)
		}

		if comments, ok := emptyDoc(doc); ok {
			buf.WriteString(comments)
			continue
		}

		// The encoder would add a blank line before the comment
		footComment := doc.FootComment
		doc.FootComment = ""

		b, err := yaml.Dump(doc,
			yaml.WithV3Defaults(),
			yaml.WithIndent(conf.Indent),
			yaml.WithLineWidth(-1),
		)
		if err != nil {
			return "", err
		}
		buf.Write(b)
		if footComment != "" {
			buf.WriteString(footComment + "\n")
		}
	}
	return buf.String(), nil
}

const docSeparator = "---\n"

// emptyDoc returns the comments of a document that has no content. Encoding it
// would add an explicit null or extra blank lines.
func emptyDoc(doc *yaml.Node) (string, bool) {
	nodes := []*yaml.Node{doc}
	if len(doc.Content) != 0 {
		n := doc.Content[0]
		if n.Kind != yaml.ScalarNode || n.Value != "" || n.Anchor != "" || n.Style != 0 {
			return "", false
		}
		nodes = []*yaml.Node{doc, n}
	}

	var buf strings.Builder
	for _, n := range nodes {
		for _, comment := range []string{n.HeadComment, n.LineComment} {
			if comment != "" {
				buf.WriteString(comment + "\n")
			}
		}
	}
	for _, n := range slices.Backward(nodes) {
		if n.FootComment != "" {
			buf.WriteString(n.FootComment + "\n")
		}
	}
	return buf.String(), true
}

// splitHeader splits src after the first "---" marker if there are only comments
// before it, since the marker is not part of the YAML node tree.
func splitHeader(src string) (string, string) {
	var pos int
	for line := range strings.Lines(src) {
		pos += len(line)
		switch line = strings.TrimSpace(line); {
		case line == "---":
			return src[:pos], src[pos:]
		case line != "" && !strings.HasPrefix(line, "#"):
			return "", src
		}
	}
	return "", src
}
