package processor

import (
	"crypto/rand"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// newBlankLineMarker returns a comment that stands in for a blank line. It is random
// so that it can't match text in the file or in a templated value.
func newBlankLineMarker() string {
	return "#_yampl_newline_" + rand.Text()
}

// markBlankLines replaces blank lines in src with marker. Blank lines inside
// of multi-line strings are part of the value, and flow collections are
// reformatted, so blank lines in both are left alone. Leading and trailing blank
// lines are not kept.
func markBlankLines(src, marker string, docs []*yaml.Node) string {
	s := newBlankLineScanner(src)
	for _, doc := range docs {
		s.scan(doc)
	}

	lines := strings.Split(src, "\n")
	first := slices.IndexFunc(lines, func(line string) bool {
		return strings.TrimLeft(line, " \t") != ""
	})
	var indent string
	var found bool
	for i, line := range slices.Backward(lines) {
		if trimmed := strings.TrimLeft(line, " \t"); trimmed != "" {
			indent = line[:len(line)-len(trimmed)]
			found = true
		} else if found && !s.skip[i] && i >= first {
			// Match the next line's indent so that the comment is attached to it
			lines[i] = indent + marker
		}
	}
	return strings.Join(lines, "\n")
}

// unmarkBlankLines turns the comments added by markBlankLines into blank lines.
func unmarkBlankLines(s, marker string) string {
	var buf strings.Builder
	buf.Grow(len(s))
	for line := range strings.Lines(s) {
		if before, ok := strings.CutSuffix(line, marker+"\n"); ok {
			if before = strings.TrimRight(before, " "); before != "" {
				buf.WriteString(before + "\n")
			}
			line = "\n"
		}
		buf.WriteString(line)
	}
	return buf.String()
}

// blankLineScanner finds lines that must not be marked. Nodes only provide their
// start position, so the source is used to find where they end.
type blankLineScanner struct {
	src        []rune
	lineStarts []int
	skip       map[int]bool
}

func newBlankLineScanner(src string) *blankLineScanner {
	s := &blankLineScanner{
		src:        []rune(src),
		lineStarts: []int{0},
		skip:       make(map[int]bool),
	}
	for i, r := range s.src {
		if r == '\n' {
			s.lineStarts = append(s.lineStarts, i+1)
		}
	}
	return s
}

// scan marks the lines within n that must be skipped and returns the position
// after its last character.
func (s *blankLineScanner) scan(n *yaml.Node) int {
	start := s.start(n)
	end := start

	switch n.Kind {
	case yaml.ScalarNode:
		end = s.scalarEnd(n, start)
	case yaml.AliasNode:
		end = s.wordEnd(start)
	default:
		isFlow := n.Style&yaml.FlowStyle != 0
		if isFlow {
			end++
		}
		for _, child := range n.Content {
			end = max(end, s.scan(child))
		}
		if !isFlow {
			return end
		}
		for end < len(s.src) && s.src[end] != ']' && s.src[end] != '}' {
			if s.src[end] == '#' {
				end = s.lineEnd(end)
			} else {
				end++
			}
		}
	}

	for line := s.line(start); line <= s.line(end); line++ {
		s.skip[line] = true
	}
	return end
}

// start returns the position of n's value, after any anchor or tag.
func (s *blankLineScanner) start(n *yaml.Node) int {
	if n.Line < 1 || n.Line > len(s.lineStarts) {
		return len(s.src)
	}
	pos := min(s.lineStarts[n.Line-1]+max(n.Column-1, 0), len(s.src))
	if n.Kind == yaml.ScalarNode && n.Value == "" && n.Style&^yaml.TaggedStyle == 0 {
		// Implied null
		return pos
	}
	for pos < len(s.src) {
		switch s.src[pos] {
		case '&', '!':
			pos = s.wordEnd(pos)
		case '#':
			pos = s.lineEnd(pos)
		case ' ', '\t', '\n':
			pos++
		default:
			return pos
		}
	}
	return pos
}

func (s *blankLineScanner) scalarEnd(n *yaml.Node, pos int) int {
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0:
		for pos++; pos < len(s.src) && s.src[pos] != '"'; pos++ {
			if s.src[pos] == '\\' {
				pos++
			}
		}
		return pos + 1
	case n.Style&yaml.SingleQuotedStyle != 0:
		for pos++; pos < len(s.src); pos++ {
			if s.src[pos] == '\'' {
				if pos+1 == len(s.src) || s.src[pos+1] != '\'' {
					break
				}
				pos++
			}
		}
		return pos + 1
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		pos = s.textEnd(n.Value, s.lineEnd(pos))
		// Trailing blank lines are only in the value if they are significant
		text := strings.TrimRight(n.Value, " \t\n")
		extra := strings.Count(n.Value[len(text):], "\n")
		if strings.HasSuffix(n.Value, "\n") {
			extra--
		}
		if text == "" && n.Value != "" {
			extra++
		}
		for ; extra > 0; extra-- {
			pos = s.lineEnd(min(s.lineEnd(pos)+1, len(s.src)))
		}
		return pos
	default:
		return s.textEnd(n.Value, pos)
	}
}

// textEnd returns the position after value, ignoring differences in whitespace.
func (s *blankLineScanner) textEnd(value string, pos int) int {
	for _, r := range value {
		if isSpace(r) {
			continue
		}
		for pos < len(s.src) && isSpace(s.src[pos]) {
			pos++
		}
		pos++
	}
	return min(pos, len(s.src))
}

func (s *blankLineScanner) wordEnd(pos int) int {
	for pos < len(s.src) && !isSpace(s.src[pos]) {
		pos++
	}
	return pos
}

func (s *blankLineScanner) lineEnd(pos int) int {
	for pos < len(s.src) && s.src[pos] != '\n' {
		pos++
	}
	return pos
}

func (s *blankLineScanner) line(pos int) int {
	i, found := slices.BinarySearch(s.lineStarts, pos)
	if !found {
		i--
	}
	return i
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n'
}

// equalDocs reports whether both lists of documents contain the same data.
func equalDocs(a, b []*yaml.Node) bool {
	return slices.EqualFunc(a, b, func(a, b *yaml.Node) bool {
		return a.Kind == b.Kind &&
			a.Tag == b.Tag &&
			a.Value == b.Value &&
			a.Anchor == b.Anchor &&
			a.LineComment == b.LineComment &&
			equalDocs(a.Content, b.Content)
	})
}
