package processor

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"gabe565.com/utils/coloryaml"
	"gabe565.com/utils/termx"
	"github.com/clevyr/yampl/internal/config"
	"github.com/clevyr/yampl/internal/node"
	"github.com/clevyr/yampl/internal/parser"
	"github.com/clevyr/yampl/internal/util"
	"github.com/clevyr/yampl/internal/visitor"
	"github.com/goccy/go-yaml/ast"
)

type FileTask struct {
	Path    string
	Mode    os.FileMode
	Content string

	// root and name locate files that were found by walking a directory. All access
	// goes through root, so that symlinks can't escape the requested directory.
	// They are unset for files that were given explicitly.
	root *os.Root
	name string
}

var ErrStdinInplace = errors.New("-i or --inplace may not be used with stdin")

func Process(conf *config.Config, args []string, stdin io.Reader, stdout io.Writer) error {
	if len(args) == 0 {
		return processStdin(conf, stdin, stdout)
	}
	return walkPaths(conf, args, stdout)
}

func processStdin(conf *config.Config, stdin io.Reader, stdout io.Writer) error {
	if conf.Inplace {
		return ErrStdinInplace
	}

	s, err := templateReader(conf, "stdin", stdin)
	if err != nil {
		return err
	}

	_, err = coloryaml.WriteString(stdout, s)
	return err
}

func walkPaths(conf *config.Config, args []string, stdout io.Writer) error {
	roots := make(map[string]*os.Root)
	defer func() {
		for _, root := range roots {
			_ = root.Close()
		}
	}()

	for _, arg := range args {
		if _, ok := roots[arg]; ok {
			continue
		}
		if stat, err := os.Lstat(arg); err == nil && stat.IsDir() {
			root, err := os.OpenRoot(arg)
			if err != nil {
				return err
			}
			roots[arg] = root
		}
	}

	multiFile := len(args) > 1 || len(roots) != 0
	if !conf.NoSourceComment {
		conf.NoSourceComment = !multiFile
	}

	tasks, err := collectTasks(conf, args, roots, multiFile)
	if err != nil {
		return err
	}

	for i, task := range tasks {
		if i != 0 && !conf.Inplace {
			if _, err := io.WriteString(stdout, "---\n"); err != nil {
				return err
			}
		}

		if err := FlushFile(conf, stdout, task); err != nil {
			return err
		}
	}

	return nil
}

func collectTasks(
	conf *config.Config,
	args []string,
	roots map[string]*os.Root,
	logErrors bool,
) ([]FileTask, error) {
	var errs []error
	var tasks []FileTask

	collect := func(path string, task *FileTask, err error) {
		if err != nil {
			if logErrors {
				slog.Error("Failed to template file", "path", path, "error", err)
			}
			errs = append(errs, err)
			return
		}
		tasks = append(tasks, *task)
	}

	for _, arg := range args {
		root, ok := roots[arg]
		if !ok {
			task, err := TemplateFile(conf, arg)
			collect(arg, task, err)
			continue
		}

		if err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
			name = filepath.FromSlash(name)
			path := filepath.Join(arg, name)
			if err != nil {
				collect(path, nil, err)
				return nil
			}

			if d.IsDir() || !util.IsYaml(name) {
				return nil
			}

			task, err := templateRootFile(conf, root, name, path)
			collect(path, task, err)
			return nil
		}); err != nil {
			return nil, err
		}
	}

	if len(errs) != 0 {
		return nil, errors.Join(errs...)
	}
	return tasks, nil
}

// TemplateFile templates a file that was given explicitly. Symlinks are followed.
func TemplateFile(conf *config.Config, path string) (*FileTask, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return templateOpenFile(conf, path, f)
}

// templateRootFile templates a file that was found by walking root.
func templateRootFile(conf *config.Config, root *os.Root, name, path string) (*FileTask, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}

	task, err := templateOpenFile(conf, path, f)
	if err != nil {
		return nil, err
	}
	task.root, task.name = root, name
	return task, nil
}

// templateOpenFile templates and closes f.
func templateOpenFile(conf *config.Config, path string, f *os.File) (*FileTask, error) {
	defer func() {
		_ = f.Close()
	}()

	stat, err := f.Stat()
	if err != nil {
		return nil, err
	}

	s, err := templateReader(conf, path, f)
	if err != nil {
		return nil, err
	}

	return &FileTask{
		Path:    path,
		Mode:    stat.Mode(),
		Content: s,
	}, nil
}

func FlushFile(conf *config.Config, w io.Writer, task FileTask) error {
	s := task.Content
	if !conf.Inplace {
		if !conf.NoSourceComment {
			source := "# Source: " + task.Path + "\n"
			if !strings.HasPrefix(s, "---") {
				s = source + s
			}
			if strings.Contains(s, "---") {
				s = strings.ReplaceAll(s, "---\n", "---\n"+source)
			}
		}

		_, err := coloryaml.WriteString(w, s)
		return err
	}

	if task.root != nil {
		return writeInplace(task.root, task.name, task.Mode, s)
	}

	root, err := os.OpenRoot(filepath.Dir(task.Path))
	if err != nil {
		return err
	}
	defer func() {
		_ = root.Close()
	}()
	return writeInplace(root, filepath.Base(task.Path), task.Mode, s)
}

// writeInplace replaces name with a temp file from the same directory. If that isn't
// possible, for example in a read-only directory or when name is a bind mount, the
// existing file is overwritten instead.
func writeInplace(root *os.Root, name string, mode os.FileMode, s string) error {
	tempName := filepath.Join(filepath.Dir(name), "."+filepath.Base(name)+"."+rand.Text()+".tmp")

	temp, err := root.OpenFile(tempName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err == nil {
		defer func() {
			_ = temp.Close()
			_ = root.Remove(tempName)
		}()

		if _, err := temp.WriteString(s); err != nil {
			return err
		}

		if err := temp.Chmod(mode); err != nil {
			return err
		}

		if err := temp.Close(); err != nil {
			return err
		}

		err = root.Rename(tempName, name)
		if err == nil {
			return nil
		}
	}

	slog.Debug("Failed to replace file. Attempting to overwrite contents.", "name", name, "error", err)

	out, err := root.OpenFile(name, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}

	if _, err := out.WriteString(s); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func templateReader(conf *config.Config, path string, r io.Reader) (string, error) {
	file, err := parser.ParseReader(r)
	if err != nil {
		return "", err
	}

	v := visitor.NewTemplateComments(conf, path)
	for _, doc := range file.Docs {
		if doc.Body == nil {
			continue
		}

		ast.Walk(&v, doc.Body)

		if err := v.Error(); err != nil {
			var printable node.PrintableError
			if errors.As(err, &printable) {
				colored := termx.IsColor(os.Stderr)
				return "", fmt.Errorf("%w\n%v", err, printable.AnnotateSource(file.String(), colored))
			}
			return "", err
		}
	}

	s := strings.TrimSuffix(file.String(), "\n")
	if s == "" {
		return s, nil
	}
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s, nil
}
