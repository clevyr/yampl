package template

import (
	"bytes"

	"go.yaml.in/yaml/v4"
)

func toYaml(v any) (string, error) {
	data, err := yaml.Dump(v,
		yaml.WithV3Defaults(),
		yaml.WithIndent(2), //nolint:mnd
		yaml.WithLineWidth(-1),
	)
	if err != nil {
		return "", err
	}
	return string(bytes.TrimSuffix(data, []byte("\n"))), nil
}
