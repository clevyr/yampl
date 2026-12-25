package flag

import (
	"errors"
	"fmt"
	"strings"
)

var ErrUnknownAllow = errors.New("must be one of " + strings.Join(AllowStrings(), ", "))

const (
	AllowEnv = "env"
	AllowDNS = "dns"
)

// AllowStrings returns the valid values of Allow.
func AllowStrings() []string {
	return []string{AllowEnv, AllowDNS}
}

// Allow enables template functions that are disabled by default.
type Allow struct {
	Env bool
	DNS bool
}

// Set enables each function group in a comma-separated list.
func (a *Allow) Set(val string) error {
	next := *a
	for v := range strings.SplitSeq(val, ",") {
		switch v = strings.TrimSpace(v); v {
		case AllowEnv:
			next.Env = true
		case AllowDNS:
			next.DNS = true
		case "":
		default:
			return fmt.Errorf("%q %w", v, ErrUnknownAllow)
		}
	}
	*a = next
	return nil
}

func (a *Allow) Type() string {
	return "strings"
}

func (a *Allow) String() string {
	var s []string
	if a.Env {
		s = append(s, AllowEnv)
	}
	if a.DNS {
		s = append(s, AllowDNS)
	}
	return strings.Join(s, ",")
}
