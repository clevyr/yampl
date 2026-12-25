package flag

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllow_Set(t *testing.T) {
	tests := []struct {
		name       string
		vals       []string
		want       Allow
		wantString string
		wantErr    require.ErrorAssertionFunc
	}{
		{"empty", []string{""}, Allow{}, "", require.NoError},
		{"env", []string{"env"}, Allow{Env: true}, "env", require.NoError},
		{"dns", []string{"dns"}, Allow{DNS: true}, "dns", require.NoError},
		{"list", []string{"dns, env"}, Allow{Env: true, DNS: true}, "env,dns", require.NoError},
		{"repeated", []string{"env", "dns"}, Allow{Env: true, DNS: true}, "env,dns", require.NoError},
		{"unknown enables nothing", []string{"env,nope"}, Allow{}, "", require.Error},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var a Allow
			var err error
			for _, val := range tt.vals {
				if err = a.Set(val); err != nil {
					break
				}
			}
			tt.wantErr(t, err)
			assert.Equal(t, tt.want, a)
			assert.Equal(t, tt.wantString, a.String())
		})
	}
}
