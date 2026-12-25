package template

import (
	"strings"
	"testing"
	"text/template"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFuncMap(t *testing.T) {
	type args struct {
		opts []Option
	}
	tests := []struct {
		name     string
		args     args
		wantFunc string
	}{
		{"repo", args{}, "repo"},
		{"tag", args{}, "tag"},
		{"current", args{[]Option{WithCurrent("test")}}, "current"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FuncMap(tt.args.opts...)
			_, ok := got[tt.wantFunc]
			assert.True(t, ok)
		})
	}
}

func TestFuncMap_env(t *testing.T) {
	t.Setenv("YAMPL_TEST_SECRET", "secret")

	for _, src := range []string{`{{ env "YAMPL_TEST_SECRET" }}`, `{{ expandenv "$YAMPL_TEST_SECRET" }}`} {
		t.Run(src, func(t *testing.T) {
			render := func(opts ...Option) (string, error) {
				tmpl, err := template.New("").Funcs(FuncMap(opts...)).Parse(src)
				require.NoError(t, err)
				var buf strings.Builder
				err = tmpl.Execute(&buf, nil)
				return buf.String(), err
			}

			for _, opts := range [][]Option{nil, {WithEnv(false)}} {
				got, err := render(opts...)
				require.ErrorIs(t, err, ErrEnvDisabled)
				assert.Empty(t, got)
			}

			got, err := render(WithEnv(true))
			require.NoError(t, err)
			assert.Equal(t, "secret", got)
		})
	}
}

func TestFuncMap_dns(t *testing.T) {
	render := func(opts ...Option) (string, error) {
		tmpl, err := template.New("").Funcs(FuncMap(opts...)).Parse(`{{ getHostByName "127.0.0.1" }}`)
		require.NoError(t, err)
		var buf strings.Builder
		err = tmpl.Execute(&buf, nil)
		return buf.String(), err
	}

	for _, opts := range [][]Option{nil, {WithDNS(false)}, {WithEnv(true)}} {
		got, err := render(opts...)
		require.ErrorIs(t, err, ErrDNSDisabled)
		assert.Empty(t, got)
	}

	got, err := render(WithDNS(true))
	require.NoError(t, err)
	assert.Equal(t, "127.0.0.1", got)
}
