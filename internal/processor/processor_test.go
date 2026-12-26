package processor

import (
	"cmp"
	"encoding/base64"
	"io"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/clevyr/yampl/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func Test_templateReader(t *testing.T) {
	ignoreTemplateConf := config.New()
	ignoreTemplateConf.IgnoreTemplateErrors = true

	failUnsetConf := config.New()
	failUnsetConf.IgnoreUnsetErrors = false

	stripConf := config.New()
	stripConf.Strip = true

	indent4Conf := config.New()
	indent4Conf.Indent = 4

	type args struct {
		conf *config.Config
		r    io.Reader
	}
	tests := []struct {
		name    string
		args    args
		want    string
		wantErr require.ErrorAssertionFunc
	}{
		{"empty", args{config.New(), strings.NewReader("")}, "", require.NoError},
		{"static", args{config.New(), strings.NewReader("a: a")}, "a: a\n", require.NoError},
		{"simple", args{config.New(), strings.NewReader("a: a #yampl b")}, "a: b #yampl b\n", require.NoError},
		{
			"dynamic (deprecated)",
			args{config.New(), strings.NewReader("a: a #yampl {{ upper .Value }}")},
			"a: A #yampl {{ upper .Value }}\n",
			require.NoError,
		},
		{
			"dynamic",
			args{config.New(), strings.NewReader("a: a #yampl {{ upper current }}")},
			"a: A #yampl {{ upper current }}\n",
			require.NoError,
		},
		{"multi-doc", args{config.New(), strings.NewReader("a: a\n---\nb: b")}, "a: a\n---\nb: b\n", require.NoError},
		{
			"map flow to block",
			args{config.New(), strings.NewReader("a: {} #yampl:map {a: a}")},
			"a: #yampl:map {a: a}\n  a: a\n",
			require.NoError,
		},
		{
			"map block to flow",
			args{config.New(), strings.NewReader("a: #yampl:map {}\n  a: a")},
			"a: {} #yampl:map {}\n",
			require.NoError,
		},
		{
			"seq flow to block",
			args{config.New(), strings.NewReader("a: {} #yampl:seq [a]")},
			"a: #yampl:seq [a]\n  - a\n",
			require.NoError,
		},
		{
			"seq block to flow",
			args{config.New(), strings.NewReader("a: #yampl:seq []\n  - b")},
			"a: [] #yampl:seq []\n",
			require.NoError,
		},
		{"invalid yaml", args{config.New(), strings.NewReader("a:\n- b\n  c: c")}, "", require.Error},
		{"invalid template", args{config.New(), strings.NewReader("a: a #yampl {{ current")}, "", require.Error},
		{
			"invalid template ignored",
			args{ignoreTemplateConf, strings.NewReader("a: a #yampl {{ current")},
			"a: a #yampl {{ current\n",
			require.NoError,
		},
		{
			"unset value ignored",
			args{config.New(), strings.NewReader("a: a #yampl {{ .b }}")},
			"a: a #yampl {{ .b }}\n",
			require.NoError,
		},
		{"unset value error", args{failUnsetConf, strings.NewReader("a: a #yampl {{ .z }}")}, "", require.Error},
		{"strip", args{stripConf, strings.NewReader("a: a #yampl b")}, "a: b\n", require.NoError},
		{
			"line break preserved",
			args{config.New(), strings.NewReader("a: a #yampl b\n\nb: b #yampl a")},
			"a: b #yampl b\n\nb: a #yampl a\n",
			require.NoError,
		},
		{
			"line break in multi-line string",
			args{config.New(), strings.NewReader("test: |-\n  a\n\n  b")},
			"test: |-\n  a\n\n  b\n",
			require.NoError,
		},
		{
			"anchored value",
			args{config.New(), strings.NewReader("img: &img a #yampl b\nother: *img")},
			"img: &img b #yampl b\nother: *img\n",
			require.NoError,
		},
		{
			"sequence item",
			args{config.New(), strings.NewReader("list:\n  - a #yampl b\n  - c")},
			"list:\n  - b #yampl b\n  - c\n",
			require.NoError,
		},
		{
			"anchored sequence item",
			args{config.New(), strings.NewReader("list:\n  - &x a #yampl b\nother: *x")},
			"list:\n  - &x b #yampl b\nother: *x\n",
			require.NoError,
		},
		{
			"strip sequence item",
			args{stripConf, strings.NewReader("list:\n  - a #yampl b")},
			"list:\n  - b\n",
			require.NoError,
		},
		{
			"flow map value comment",
			args{config.New(), strings.NewReader("a: {b: c} #yampl x")},
			"a: x #yampl x\n",
			require.NoError,
		},
		{
			"indentation is normalized",
			args{config.New(), strings.NewReader("a:\n    b: c #yampl d")},
			"a:\n  b: d #yampl d\n",
			require.NoError,
		},
		{
			"scalar to block seq",
			args{config.New(), strings.NewReader("a: b #yampl:seq [c]")},
			"a: #yampl:seq [c]\n  - c\n",
			require.NoError,
		},
		{
			"scalar to block map",
			args{config.New(), strings.NewReader("a: b #yampl:map {c: d}")},
			"a: #yampl:map {c: d}\n  c: d\n",
			require.NoError,
		},
		{
			"nested seq is indented",
			args{config.New(), strings.NewReader("a: b #yampl:map {c: [d]}")},
			"a: #yampl:map {c: [d]}\n  c:\n    - d\n",
			require.NoError,
		},
		{
			"block seq indent under long key",
			args{config.New(), strings.NewReader("test: b #yampl:seq [a]")},
			"test: #yampl:seq [a]\n  - a\n",
			require.NoError,
		},
		{
			"block seq indent under long key comment",
			args{config.New(), strings.NewReader("test: #yampl:seq [a]")},
			"test: #yampl:seq [a]\n  - a\n",
			require.NoError,
		},
		{
			"block map indent under nested long key",
			args{config.New(), strings.NewReader("spec:\n  containers: x #yampl:seq [a]")},
			"spec:\n  containers: #yampl:seq [a]\n    - a\n",
			require.NoError,
		},
		{
			"indent flag sets converted block indent",
			args{indent4Conf, strings.NewReader("spec:\n    containers: x #yampl:map {c: [d]}")},
			"spec:\n    containers: #yampl:map {c: [d]}\n        c:\n            - d\n",
			require.NoError,
		},
		{
			"indent flag applies to existing content",
			args{indent4Conf, strings.NewReader("a:\n  b: c #yampl d")},
			"a:\n    b: d #yampl d\n",
			require.NoError,
		},
		{
			"multiline with indicator first line uses literal",
			args{config.New(), strings.NewReader(`a: x #yampl - test{{ "\n" }}- "2"`)},
			"a: |- #yampl - test{{ \"\\n\" }}- \"2\"\n  - test\n  - \"2\"\n",
			require.NoError,
		},
		{
			"untagged number is not quoted",
			args{config.New(), strings.NewReader("a: 1 #yampl 2")},
			"a: 2 #yampl 2\n",
			require.NoError,
		},
		{
			"str tag quotes number",
			args{config.New(), strings.NewReader("a: 1 #yampl:str 2")},
			"a: \"2\" #yampl:str 2\n",
			require.NoError,
		},
		{
			"invalid int",
			args{config.New(), strings.NewReader("a: 1 #yampl:int b")},
			"",
			require.Error,
		},
		{
			"empty seq result",
			args{config.New(), strings.NewReader("a: b #yampl:seq")},
			"a: b #yampl:seq\n",
			require.NoError,
		},
		{
			"seq tag with map result",
			args{config.New(), strings.NewReader("a: b #yampl:seq {c: d}")},
			"",
			require.Error,
		},
		{
			"empty sequence item",
			args{config.New(), strings.NewReader("a:\n- #yampl b")},
			"a:\n  - b #yampl b\n",
			require.NoError,
		},
		{
			"empty sequence item at start",
			args{config.New(), strings.NewReader("a:\n  - #yampl b\n\n  - c\nd: e")},
			"a:\n  - b #yampl b\n\n  - c\nd: e\n",
			require.NoError,
		},
		{
			"empty sequence item in middle",
			args{config.New(), strings.NewReader("a:\n  - b\n  - #yampl c\n  # d\n  - e")},
			"a:\n  - b\n  - c #yampl c\n  # d\n  - e\n",
			require.NoError,
		},
		{
			"empty sequence item at end",
			args{config.New(), strings.NewReader("a:\n  - b\n  - #yampl c\n\nd: e")},
			"a:\n  - b\n  - c #yampl c\n\nd: e\n",
			require.NoError,
		},
		{
			"empty nested sequence item",
			args{config.New(), strings.NewReader("- - #yampl a\n  - b")},
			"- - a #yampl a\n  - b\n",
			require.NoError,
		},
		{
			"empty sequence item with unset value",
			args{config.New(), strings.NewReader("- #yampl {{ .a }}\n- b")},
			"- #yampl {{ .a }}\n- b\n",
			require.NoError,
		},
		{
			"empty sequence item to map",
			args{config.New(), strings.NewReader("- #yampl:map {a: b}\n- c")},
			"- {a: b} #yampl:map {a: b}\n- c\n",
			require.NoError,
		},
		{
			"strip empty sequence item",
			args{stripConf, strings.NewReader("- #yampl a\n- b")},
			"- a\n- b\n",
			require.NoError,
		},
		{
			"empty anchored value",
			args{config.New(), strings.NewReader("a: &x #yampl b\nc: *x")},
			"a: &x b #yampl b\nc: *x\n",
			require.NoError,
		},
		{
			"sequence item to map",
			args{config.New(), strings.NewReader("- a #yampl:map {b: c}\n- d")},
			"- {b: c} #yampl:map {b: c}\n- d\n",
			require.NoError,
		},
		{
			"sequence item to map with strip",
			args{stripConf, strings.NewReader("- a #yampl:map {b: c}\n- d")},
			"- b: c\n- d\n",
			require.NoError,
		},
		{
			"flow seq keeps comment",
			args{config.New(), strings.NewReader("a: [b] # c\nd: e")},
			"a: [b] # c\nd: e\n",
			require.NoError,
		},
		{
			"map order preserved",
			args{config.New(), strings.NewReader("a: b #yampl:map {z: 1, a: 2}")},
			"a: #yampl:map {z: 1, a: 2}\n  z: 1\n  a: 2\n",
			require.NoError,
		},
		{
			"current does not include line break markers",
			args{config.New(), strings.NewReader("a: | #yampl {{ upper current }}\n  b\n\n  c\n")},
			"a: | #yampl {{ upper current }}\n  B\n\n  C\n",
			require.NoError,
		},
		{
			"text like a blank line marker is kept",
			args{
				config.New(),
				strings.NewReader("a: b #_yampl_newline\n\n#_yampl_newline\nc: |\n  d\n  #_yampl_newline\n  e\n"),
			},
			"a: b #_yampl_newline\n\n#_yampl_newline\nc: |\n  d\n  #_yampl_newline\n  e\n",
			require.NoError,
		},
		{
			"comment only",
			args{config.New(), strings.NewReader("# a\n\n# b")},
			"# a\n\n# b",
			require.NoError,
		},
		{
			"comment before document marker",
			args{config.New(), strings.NewReader("# a\n\n---\nb: c")},
			"# a\n\n---\nb: c\n",
			require.NoError,
		},
		{
			"emoji",
			args{config.New(), strings.NewReader("a: 🎉 b #yampl 🎉 c")},
			"a: 🎉 c #yampl 🎉 c\n",
			require.NoError,
		},
		{
			"crlf",
			args{config.New(), strings.NewReader("a: a #yampl b\r\n\r\nc: d\r\n")},
			"a: b #yampl b\r\n\r\nc: d\r\n",
			require.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := templateReader(tt.args.conf, "", tt.args.r)
			tt.wantErr(t, err)
			if err != nil {
				return
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

// Test_templateReader_stable checks that data is kept, and that running again does
// not change the output.
func Test_templateReader_stable(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want string // Defaults to src
	}{
		{"anchored sequence item", "a:\n  - &a\n    b:\n      - c: d\n    e:\n      f: g\n", ""},
		{"nested anchors", "a:\n  - &a\n    b:\n      - &b\n        c: d\n  - *b\n", ""},
		{"tagged sequence item", "a:\n  - !!map\n    b: c\n", ""},
		{"anchored literal", "a:\n  - &a |\n    b\n\n    c\n", ""},
		{"consecutive blank lines", "a:\n\n  b: c\n\n\n  d: e\n\nf: g\n", ""},
		{"blank lines around comments", "a: b\n\n# c\n\n# d\ne: f\n", ""},
		{"blank lines in sequence", "a:\n  - b\n\n  - c: d\n\n    e: f\n", ""},
		{"blank line before document marker", "a: b\n\n---\nc: d\n", ""},
		{"comment before document marker", "a: b\n\n# c\n---\nd: e\n", ""},
		{"blank line after document marker", "a: b\n---\n\nc: d\n", ""},
		{"comments on empty values", "- # a\n- b\n-\n- - # c\n  - d\n- &e # f\n- g: &h # i\n- # é\n", ""},
		{"empty documents", "---\n# a\n---\n---\nb: c\n", ""},
		{"literal", "a: |\n  b\n\n  c\n\nd: e\n", ""},
		{"literal with trailing spaces", "a: |2-\n\n    b\n    \nc: d\n", ""},
		{"literal keep", "a: |+\n  b\n\n\nc: d\n", ""},
		{"folded", "a: >\n  b\n\n  c\n\nd: e\n", ""},
		{"double quoted", "a: \"b \\\" #\n\n  c\"\n\nd: e\n", "a: \"b \\\" #\\nc\"\n\nd: e\n"},
		{"single quoted", "a: 'b ''\n\n  c'\n\nd: e\n", ""},
		{"plain", "a: b\n\n  c\n\nd: e\n", "a: |-\n  b\n  c\n\nd: e\n"},
		{"flow", "a: [\n  b,\n\n  c, # ]\n\n]\n\nd: e\n", "a: [b, c, # ]\n]\n\nd: e\n"},
		{"trailing blank lines", "a: b\n\n\n", "a: b\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := templateReader(config.New(), "", strings.NewReader(tt.src))
			require.NoError(t, err)
			assert.Equal(t, cmp.Or(tt.want, tt.src), got)

			var want, data any
			require.NoError(t, yaml.Unmarshal([]byte(tt.src), &want))
			require.NoError(t, yaml.Unmarshal([]byte(got), &data))
			assert.Equal(t, want, data)

			again, err := templateReader(config.New(), "", strings.NewReader(got))
			require.NoError(t, err)
			assert.Equal(t, got, again)
		})
	}
}

func Test_templateAndFlushFile(t *testing.T) {
	noSourceCommentConfig := config.New()
	noSourceCommentConfig.NoSourceComment = true

	inplaceConf := config.New()
	inplaceConf.Inplace = true

	tempFile := func(t *testing.T, contents string) string {
		f, err := os.CreateTemp(t.TempDir(), "")
		require.NoError(t, err)

		_, err = f.WriteString(contents)
		require.NoError(t, err)
		require.NoError(t, f.Close())
		return f.Name()
	}

	type args struct {
		conf     *config.Config
		contents string
	}
	tests := []struct {
		name       string
		args       args
		want       string
		wantStdout bool
		wantErr    require.ErrorAssertionFunc
	}{
		{"simple", args{noSourceCommentConfig, "a: a"}, "a: a\n", true, require.NoError},
		{"template", args{noSourceCommentConfig, "a: a #yampl b"}, "a: b #yampl b\n", true, require.NoError},
		{"inplace", args{inplaceConf, "a: a #yampl b"}, "a: b #yampl b\n", false, require.NoError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := tempFile(t, tt.args.contents)

			var stdoutBuf strings.Builder

			task, err := TemplateFile(tt.args.conf, p)
			tt.wantErr(t, err)
			if err != nil {
				return
			}

			err = FlushFile(tt.args.conf, &stdoutBuf, *task)
			tt.wantErr(t, err)

			fileContents, err := os.ReadFile(p)
			require.NoError(t, err)

			if tt.wantStdout {
				assert.Equal(t, tt.want, stdoutBuf.String())
				assert.EqualValues(t, tt.args.contents, fileContents)
			} else {
				assert.Empty(t, stdoutBuf.String())
				assert.EqualValues(t, tt.want, fileContents)
			}
		})
	}
}

func Fuzz_templateReader(f *testing.F) {
	const template = `value: "" #yampl {{ .newVal }}`
	f.Add("hello world")
	f.Add("123")
	f.Add("true")

	f.Fuzz(func(t *testing.T, content string) {
		conf := config.New()
		conf.Vars = config.Vars{"newVal": content}

		got, err := templateReader(conf, "", strings.NewReader(template))
		require.NoError(t, err)

		var decoded map[string]any
		require.NoError(t, yaml.Unmarshal([]byte(got), &decoded))

		switch val := decoded["value"].(type) {
		case string:
			if utf8.ValidString(content) {
				assert.Equal(t, content, val)
			} else {
				raw, err := base64.StdEncoding.DecodeString(val)
				require.NoError(t, err)
				assert.Equal(t, content, string(raw))
			}
		default:
			var want any
			require.NoError(t, yaml.Unmarshal([]byte(content), &want))
			assert.Equal(t, want, val)
		}
	})
}

func Test_addSourceComments(t *testing.T) {
	const source = "# Source: a.yaml\n"

	tests := []struct {
		name string
		s    string
		want string
	}{
		{"single document", "a: b\n", source + "a: b\n"},
		{"leading marker", "---\na: b\n", "---\n" + source + "a: b\n"},
		{"multiple documents", "a: b\n---\nc: d\n", source + "a: b\n---\n" + source + "c: d\n"},
		{"marker with trailing space", "a: b\n--- \nc: d\n", source + "a: b\n--- \n" + source + "c: d\n"},
		{"value line ends with marker", "a: |\n  b---\n  c\n", source + "a: |\n  b---\n  c\n"},
		{"value line is marker", "a: |\n  ---\n  c\n", source + "a: |\n  ---\n  c\n"},
		{"comment ends with marker", "# b ---\na: b\n", source + "# b ---\na: b\n"},
		{"key starts with marker", "---a: b\n", source + "---a: b\n"},
		{
			"crlf",
			"a: b\r\n---\r\nc: d\r\n",
			"# Source: a.yaml\r\na: b\r\n---\r\n# Source: a.yaml\r\nc: d\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, addSourceComments(tt.s, "a.yaml"))
		})
	}
}
