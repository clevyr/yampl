package visitor

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/clevyr/yampl/internal/config"
	"github.com/clevyr/yampl/internal/util"
	"github.com/spf13/cobra"
	"go.yaml.in/yaml/v4"
)

func RegisterCompletion(cmd *cobra.Command) {
	if err := cmd.RegisterFlagCompletionFunc(config.VarFlag, valueCompletion); err != nil {
		panic(err)
	}
}

func valueCompletion(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	conf, err := config.Load(cmd)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}

	v := NewFindArgs(conf)
	for _, path := range args {
		if err := valueCompletionPath(path, v); err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
	}

	return v.Values(), cobra.ShellCompDirectiveNoSpace | cobra.ShellCompDirectiveNoFileComp
}

func valueCompletionPath(path string, v *FindArgs) error {
	stat, err := os.Lstat(path)
	if err != nil {
		return err
	}

	if !stat.IsDir() {
		if !util.IsYaml(path) {
			return nil
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		return valueCompletionFile(f, v)
	}

	// Prevents symlinks from escaping the requested directory
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer func() {
		_ = root.Close()
	}()

	return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !util.IsYaml(name) {
			return err
		}

		f, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		return valueCompletionFile(f, v)
	})
}

// valueCompletionFile finds args in f, then closes it.
func valueCompletionFile(f *os.File, v *FindArgs) error {
	defer func() {
		_ = f.Close()
	}()

	decoder := yaml.NewDecoder(f)
	for {
		var n yaml.Node
		if err := decoder.Decode(&n); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		v.Run(&n)
	}
}
