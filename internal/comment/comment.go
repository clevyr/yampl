package comment

import (
	"strings"

	"go.yaml.in/yaml/v4"
)

// Parse returns the template and tag from a yaml.Node LineComment.
func Parse(prefix string, n *yaml.Node) (string, Tag) {
	comment := n.LineComment
	if after, ok := strings.CutPrefix(comment, prefix); ok {
		// Comment has #yampl prefix
		comment = after

		if strings.HasPrefix(comment, " ") {
			// Tag not provided
			return comment[1:], NoTag
		}

		if after, ok := strings.CutPrefix(comment, tagSep); ok {
			// Match comment tag
			comment = after

			for _, tag := range Tags() {
				prefix := string(tag) + " "
				if strings.HasPrefix(comment, prefix) {
					return comment[len(prefix):], tag
				}
			}
		}
	}
	return "", NoTag
}

// Move moves a comment between a key and its value after a style change.
//
// When a value starts on the same line as its key, the comment is set on the value.
// This includes collections in flow style, like "[]". When a collection starts on the
// line after its key (block style), the comment is set on the key.
//
// If templating changes the node's style, the comment needs to move or else
// it will be encoded on the wrong line.
func Move(key, val *yaml.Node) {
	isBlock := (val.Kind == yaml.SequenceNode || val.Kind == yaml.MappingNode) &&
		val.Style&yaml.FlowStyle == 0 && len(val.Content) != 0

	from, to := key, val
	if isBlock {
		from, to = val, key
	}
	if from.LineComment != "" && to.LineComment == "" {
		to.LineComment, from.LineComment = from.LineComment, ""
	}
}
