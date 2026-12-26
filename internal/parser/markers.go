package parser

import (
	"crypto/rand"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

// markers stand in for details that would be lost by parsing. They are random so that
// they can't match text in the file or in a templated value.
type markers struct {
	blankLine  string
	emptyValue string
}

func newMarkers() markers {
	id := rand.Text()
	return markers{
		blankLine:  "#_yampl_newline_" + id,
		emptyValue: "_yampl_empty_" + id,
	}
}

// add adds markers to src.
//
// Blank lines are replaced with a comment. Blank lines inside of multi-line strings
// are part of the value, and flow collections are reformatted, so blank lines in both
// are left alone. Leading and trailing blank lines are not kept.
//
// Empty values that are followed by a comment are given a placeholder. Otherwise, the
// comment would be attached to a different node.
func (m markers) add(src string, docs []*yaml.Node) string {
	s := newSourceScanner(src)
	for _, doc := range docs {
		s.scan(doc)
	}

	lines := strings.Split(src, "\n")
	for i, col := range s.emptyValues {
		line := []rune(lines[i])
		lines[i] = string(line[:col]) + m.emptyValue + " " + string(line[col:])
	}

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
			lines[i] = indent + m.blankLine
		}
	}
	return strings.Join(lines, "\n")
}

// removeEmptyValues turns placeholders back into empty values.
func (m markers) removeEmptyValues(docs []*yaml.Node) {
	for _, n := range docs {
		if n.Kind == yaml.ScalarNode && n.Value == m.emptyValue {
			n.Value = ""
			n.Tag = "!!null"
		}
		m.removeEmptyValues(n.Content)
	}
}

// removeBlankLines turns comments back into blank lines.
func (m markers) removeBlankLines(s string) string {
	var buf strings.Builder
	buf.Grow(len(s))
	for line := range strings.Lines(s) {
		if before, ok := strings.CutSuffix(line, m.blankLine+"\n"); ok {
			if before = strings.TrimRight(before, " "); before != "" {
				buf.WriteString(before + "\n")
			}
			line = "\n"
		}
		buf.WriteString(line)
	}
	return buf.String()
}

// sourceScanner finds the positions that need markers. Nodes only provide their
// start position, so the source is used to find where they end.
type sourceScanner struct {
	src        []rune
	lineStarts []int
	skip       map[int]bool

	// emptyValues maps line indexes to the column of a comment that follows an empty value.
	emptyValues map[int]int
}

func newSourceScanner(src string) *sourceScanner {
	s := &sourceScanner{
		src:         []rune(src),
		lineStarts:  []int{0},
		skip:        make(map[int]bool),
		emptyValues: make(map[int]int),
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
func (s *sourceScanner) scan(n *yaml.Node) int {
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
			// Comments after other empty values are attached to the key
			if n.Kind == yaml.SequenceNode || child.Anchor != "" {
				s.scanEmptyValue(child)
			}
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

// scanEmptyValue records the position of the comment after n if n is empty.
func (s *sourceScanner) scanEmptyValue(n *yaml.Node) {
	if !isEmptyValue(n) {
		return
	}
	pos := s.start(n)
	line := s.line(pos)
	for pos < len(s.src) {
		switch s.src[pos] {
		case '&':
			pos = s.wordEnd(pos)
		case ' ', '\t':
			pos++
		case '#':
			s.emptyValues[line] = pos - s.lineStarts[line]
			return
		default:
			return
		}
	}
}

func isEmptyValue(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.Value == "" && n.Style == 0
}

// start returns the position of n's value, after any anchor or tag.
func (s *sourceScanner) start(n *yaml.Node) int {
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

func (s *sourceScanner) scalarEnd(n *yaml.Node, pos int) int {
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
func (s *sourceScanner) textEnd(value string, pos int) int {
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

func (s *sourceScanner) wordEnd(pos int) int {
	for pos < len(s.src) && !isSpace(s.src[pos]) {
		pos++
	}
	return pos
}

func (s *sourceScanner) lineEnd(pos int) int {
	for pos < len(s.src) && s.src[pos] != '\n' {
		pos++
	}
	return pos
}

func (s *sourceScanner) line(pos int) int {
	i, found := slices.BinarySearch(s.lineStarts, pos)
	if !found {
		i--
	}
	return i
}

func isSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\n'
}

// equal reports whether docs contains the same data as marked, and that blank lines did
// not become part of a line comment, since those can contain templates.
func (m markers) equal(docs, marked []*yaml.Node) bool {
	return slices.EqualFunc(docs, marked, func(a, b *yaml.Node) bool {
		return a.Kind == b.Kind &&
			a.Tag == b.Tag &&
			a.Value == b.Value &&
			a.Anchor == b.Anchor &&
			!strings.Contains(b.LineComment, m.blankLine) &&
			m.equal(a.Content, b.Content)
	})
}
