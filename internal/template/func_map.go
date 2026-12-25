package template

import (
	"errors"
	"strings"
	"text/template"

	"github.com/Masterminds/sprig/v3"
	"github.com/clevyr/yampl/internal/util"
)

var (
	ErrEnvDisabled = errors.New("environment access is disabled (enable it with --allow=env)")
	ErrDNSDisabled = errors.New("DNS lookups are disabled (enable them with --allow=dns)")
)

func FuncMap(opts ...Option) template.FuncMap {
	funcMap := sprig.TxtFuncMap()

	// Prefix functions with "may" that have a "must" counterpart
	for key, fn := range funcMap {
		if !strings.HasPrefix(key, "must") {
			mustKey := "must" + util.UpperFirst(key)
			if _, ok := funcMap[mustKey]; ok {
				key = "may" + util.UpperFirst(key)
				funcMap[key] = fn
			}
		}
	}

	// Remove prefix from "must" functions
	for key, fn := range funcMap {
		if after, ok := strings.CutPrefix(key, "must"); ok {
			k := after
			k = util.LowerFirst(k)
			funcMap[k] = fn
		}
	}

	funcMap["repo"] = DockerRepo
	funcMap["tag"] = DockerTag
	funcMap["toYaml"] = toYaml

	// Templates may come from untrusted files, so env access and DNS lookups are opt-in.
	// See WithEnv and WithDNS.
	envDisabled := func(string) (string, error) { return "", ErrEnvDisabled }
	funcMap["env"] = envDisabled
	funcMap["expandenv"] = envDisabled
	funcMap["getHostByName"] = func(string) (string, error) { return "", ErrDNSDisabled }

	for _, opt := range opts {
		opt(funcMap)
	}

	return funcMap
}
