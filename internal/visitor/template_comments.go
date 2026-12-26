package visitor

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"text/template"
	"unicode/utf8"

	"github.com/clevyr/yampl/internal/comment"
	"github.com/clevyr/yampl/internal/config"
	yamplTemplate "github.com/clevyr/yampl/internal/template"
	"go.yaml.in/yaml/v4"
)

func NewTemplateComments(conf *config.Config, path string) TemplateComments {
	logger := slog.Default()
	if path != "" {
		logger = logger.With("file", path)
	}

	return TemplateComments{
		conf: conf,
		log:  logger,
		path: path,
	}
}

type TemplateComments struct {
	conf *config.Config
	log  *slog.Logger
	path string
}

func (t TemplateComments) Run(n *yaml.Node) error {
	if tmplSrc, tmplTag := comment.Parse(t.conf.Prefix, n); tmplSrc != "" {
		return t.templateNode(n, n, tmplSrc, tmplTag)
	}

	if n.Kind != yaml.MappingNode {
		for _, n := range n.Content {
			if err := t.Run(n); err != nil {
				return err
			}
			if n.LineComment != "" && len(n.Content) != 0 {
				// There is no key to hold the comment, so block style would move it
				// to a different value.
				n.Style |= yaml.FlowStyle
			}
		}
		return nil
	}

	for i := 0; i < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]

		// The comment is on the key if the value is empty or starts on the next line.
		if tmplSrc, tmplTag := comment.Parse(t.conf.Prefix, key); tmplSrc != "" {
			if err := t.templateNode(key, val, tmplSrc, tmplTag); err != nil {
				return err
			}
		} else if err := t.Run(val); err != nil {
			return err
		}
		comment.Move(key, val)
	}
	return nil
}

// templateNode templates val using the comment that is attached to src.
func (t TemplateComments) templateNode(src, val *yaml.Node, tmplSrc string, tmplTag comment.Tag) error {
	if t.conf.Strip {
		src.LineComment = ""
	}

	if err := t.Template(val, tmplSrc, tmplTag); err != nil {
		return t.handleTemplateError(NewNodeError(err, t.path, src, tmplSrc))
	}
	return nil
}

func (t TemplateComments) Template(n *yaml.Node, tmplSrc string, tmplTag comment.Tag) error {
	log := t.log.With(
		"tmpl", tmplSrc,
		"file_pos", fmt.Sprintf("%d:%d", n.Line, n.Column),
		"from", n.Value,
	)

	tmpl, err := template.New("").
		Funcs(yamplTemplate.FuncMap(
			yamplTemplate.WithCurrent(n.Value),
			yamplTemplate.WithEnv(t.conf.Allow.Env),
			yamplTemplate.WithDNS(t.conf.Allow.DNS),
		)).
		Delims(t.conf.LeftDelim, t.conf.RightDelim).
		Option("missingkey=error").
		Parse(tmplSrc)
	if err != nil {
		return err
	}

	data := t.conf.Vars.Clone()
	if data != nil {
		data.InjectCurrent(n.Value) //nolint:staticcheck // Supports the deprecated .Value var
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, data); err != nil {
		return err
	}

	str := buf.String()
	if str == n.Value {
		return nil
	}
	log.Debug("Updating value", "to", str)

	if tmplTag == comment.SeqTag || tmplTag == comment.MapTag {
		return setCollection(n, str, tmplTag)
	}
	return setScalar(n, str, tmplTag)
}

func setScalar(n *yaml.Node, str string, tag comment.Tag) error {
	switch tag {
	case comment.IntTag:
		v, err := strconv.ParseInt(str, 10, 64)
		if err != nil {
			return err
		}
		str = strconv.FormatInt(v, 10)
	case comment.FloatTag:
		v, err := strconv.ParseFloat(str, 64)
		if err != nil {
			return err
		}
		str = formatFloat(v)
	case comment.BoolTag:
		v, err := strconv.ParseBool(str)
		if err != nil {
			return err
		}
		str = strconv.FormatBool(v)
	}

	n.Style = 0
	n.Alias = nil
	n.Content = nil
	n.SetString(str)
	if strings.Contains(str, "\t") {
		// Tabs are ambiguous with indentation in plain and block scalars
		n.Style = yaml.DoubleQuotedStyle
	}
	if tag != comment.NoTag || utf8.ValidString(str) {
		// Invalid UTF-8 is base64-encoded, so it needs to stay a string
		n.Tag = tag.ToYaml()
	} else {
		n.Tag = comment.StrTag.ToYaml()
	}
	return nil
}

func setCollection(n *yaml.Node, str string, tag comment.Tag) error {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(str), &doc); err != nil {
		return err
	}

	kind := yaml.SequenceNode
	if tag == comment.MapTag {
		kind = yaml.MappingNode
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != kind {
		return fmt.Errorf("%w: %s", ErrUnexpectedType, tag)
	}

	content := doc.Content[0]
	clearFlowStyle(content)
	n.Kind = content.Kind
	n.Content = content.Content
	n.Style = content.Style
	n.Tag = content.Tag
	n.Value = ""
	n.Alias = nil
	return nil
}

func clearFlowStyle(n *yaml.Node) {
	n.Style &^= yaml.FlowStyle
	for _, n := range n.Content {
		clearFlowStyle(n)
	}
}

func formatFloat(v float64) string {
	b, err := yaml.Marshal(v)
	if err != nil {
		return strconv.FormatFloat(v, 'g', -1, 64)
	}
	s := strings.TrimSpace(string(b))
	if !strings.ContainsAny(s, ".e") {
		// Otherwise, YAML would read it as an int
		s += ".0"
	}
	return s
}

func (t TemplateComments) handleTemplateError(err error) error {
	level := slog.LevelWarn
	switch {
	case strings.Contains(err.Error(), "map has no entry for key"):
		if !t.conf.IgnoreUnsetErrors {
			return err
		}
		level = slog.LevelDebug
	case !t.conf.IgnoreTemplateErrors:
		return err
	}
	t.log.Log(context.Background(), level, "Skipping value due to template error", "error", err)
	return nil
}
