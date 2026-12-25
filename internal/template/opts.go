package template

import (
	"os"
	"text/template"

	"github.com/Masterminds/sprig/v3"
)

type Option func(funcMap template.FuncMap)

func WithCurrent(v string) Option {
	return func(funcMap template.FuncMap) {
		funcMap["current"] = func() string { return v }
	}
}

// WithEnv enables the functions that read environment variables.
func WithEnv(allow bool) Option {
	return func(funcMap template.FuncMap) {
		if allow {
			funcMap["env"] = os.Getenv
			funcMap["expandenv"] = os.ExpandEnv
		}
	}
}

// WithDNS enables the function that performs DNS lookups.
func WithDNS(allow bool) Option {
	return func(funcMap template.FuncMap) {
		if allow {
			funcMap["getHostByName"] = sprig.TxtFuncMap()["getHostByName"]
		}
	}
}
