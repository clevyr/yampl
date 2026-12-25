package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVars_Fill(t *testing.T) {
	type args struct {
		rawValues map[string]string
	}
	tests := []struct {
		name string
		vars Vars
		args args
		want Vars
	}{
		{"simple", make(Vars), args{map[string]string{"a": "a"}}, Vars{"a": "a"}},
		{"nested", make(Vars), args{map[string]string{"a.b": "a"}}, Vars{"a": Vars{"b": "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.vars.Fill(tt.args.rawValues)
			assert.Equal(t, tt.want, tt.vars)
		})
	}
}

func TestVars_SetNested(t *testing.T) {
	type args struct {
		v any
		k []string
	}
	tests := []struct {
		name string
		vars Vars
		args args
		want Vars
	}{
		{"simple", make(Vars), args{"a", []string{"a"}}, Vars{"a": "a"}},
		{"nested", make(Vars), args{"a", []string{"a", "b"}}, Vars{"a": Vars{"b": "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.vars.SetNested(tt.args.v, tt.args.k...)
			assert.Equal(t, tt.want, tt.vars)
		})
	}
}

func Test_setNested(t *testing.T) {
	type args struct {
		input Vars
		value any
		keys  []string
	}
	tests := []struct {
		name string
		args args
		want Vars
	}{
		{"simple", args{make(Vars), "a", []string{"a"}}, Vars{"a": "a"}},
		{"nested", args{make(Vars), "a", []string{"a", "b"}}, Vars{"a": Vars{"b": "a"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setNested(tt.args.input, tt.args.value, tt.args.keys...)
			assert.Equal(t, tt.want, tt.args.input)
		})
	}
}

func TestVars_InjectCurrent(t *testing.T) {
	t.Run("injects when unset", func(t *testing.T) {
		vars := make(Vars)
		vars.InjectCurrent("a")
		assert.Equal(t, "a", vars.Value())
		assert.Equal(t, "a", vars.Val())
		assert.Equal(t, "a", vars.V())
	})

	t.Run("keeps user-defined Value", func(t *testing.T) {
		vars := Vars{"Value": "user"}
		vars.InjectCurrent("a")
		assert.Equal(t, "user", vars.Value())
	})
}

func TestVars_Value(t *testing.T) {
	tests := []struct {
		name string
		vars Vars
		want any
	}{
		{"user-defined", Vars{"Value": "a"}, "a"},
		{"injected", Vars{"Value": injectedValue("a")}, "a"},
		{"unset", Vars{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.vars.Value()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestVars_V(t *testing.T) {
	tests := []struct {
		name string
		vars Vars
		want any
	}{
		{"simple", Vars{"Value": "a"}, "a"},
		{"existing", Vars{"Value": "a", "V": "b"}, "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.vars.V()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestVars_Val(t *testing.T) {
	tests := []struct {
		name string
		vars Vars
		want any
	}{
		{"simple", Vars{"Value": "a"}, "a"},
		{"existing", Vars{"Value": "a", "Val": "b"}, "b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.vars.Val()
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestVars_Clone(t *testing.T) {
	assert.Nil(t, Vars(nil).Clone())

	vars := Vars{"a": "a", "b": Vars{"c": Vars{"d": "d"}}}
	clone := vars.Clone()
	assert.Equal(t, vars, clone)

	clone.SetNested("changed", "a")
	clone.SetNested("changed", "b", "c", "d")
	assert.Equal(t, Vars{"a": "a", "b": Vars{"c": Vars{"d": "d"}}}, vars)
}
