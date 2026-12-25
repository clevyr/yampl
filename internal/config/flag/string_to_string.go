package flag

import (
	"bytes"
	"encoding/csv"
	"errors"
	"maps"
	"strings"
)

var ErrStringToStringFormat = errors.New("must be formatted as key=value")

type StringToString struct {
	value   map[string]string
	changed bool
}

// Set parses a key=value pair. Multiple pairs may be given on separate lines.
// Commas are always part of the value, so that a value can't define other vars.
func (s *StringToString) Set(val string) error {
	val = strings.TrimSpace(val)
	count := strings.Count(val, "=")
	records := make([]string, 0, count)
	switch count {
	case 0:
		return ErrStringToStringFormat
	case 1:
		records = append(records, val)
	default:
		for line := range strings.Lines(val) {
			line = strings.TrimLeft(strings.TrimRight(line, "\r\n"), " \t")
			switch {
			case line == "":
				continue
			case strings.Contains(line, "="):
				records = append(records, line)
			case len(records) != 0:
				records[len(records)-1] += "\n" + line
			default:
				return ErrStringToStringFormat
			}
		}
	}

	result := make(map[string]string, len(records))
	for _, pair := range records {
		kv := strings.SplitN(pair, "=", 2)
		if len(kv) != 2 {
			return ErrStringToStringFormat
		}
		result[kv[0]] = kv[1]
	}

	if s.changed {
		maps.Copy(s.value, result)
	} else {
		s.changed = true
		s.value = result
	}

	return nil
}

func (s *StringToString) Type() string {
	return "stringToString"
}

func (s *StringToString) String() string {
	records := make([]string, 0, len(s.value))
	for k, v := range s.value {
		records = append(records, k+"="+v)
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	if err := w.Write(records); err != nil {
		panic(err)
	}
	w.Flush()
	return "[" + strings.TrimSpace(buf.String()) + "]"
}

func (s *StringToString) Value() map[string]string {
	return maps.Clone(s.value)
}
