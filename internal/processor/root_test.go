package processor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/clevyr/yampl/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func symlink(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.Symlink(oldname, newname); err != nil {
		t.Skip("symlinks are not available:", err)
	}
}

func TestProcess_symlinks(t *testing.T) {
	const src, want = "a: a #yampl b\n", "a: b #yampl b\n"

	setup := func(t *testing.T) (string, string) {
		t.Helper()
		temp := t.TempDir()
		dir := filepath.Join(temp, "dir")
		require.NoError(t, os.Mkdir(dir, 0o755))
		outside := filepath.Join(temp, "outside.yaml")
		require.NoError(t, os.WriteFile(outside, []byte(src), 0o600))
		return dir, outside
	}

	for _, inplace := range []bool{false, true} {
		name := "stdout"
		if inplace {
			name = "inplace"
		}

		t.Run("rejects escape from directory "+name, func(t *testing.T) {
			dir, outside := setup(t)
			link := filepath.Join(dir, "link.yaml")
			symlink(t, filepath.Join("..", "outside.yaml"), link)

			conf := config.New()
			conf.Inplace = inplace
			var stdout strings.Builder
			require.Error(t, Process(conf, []string{dir}, nil, &stdout))
			assert.Empty(t, stdout.String())

			got, err := os.ReadFile(outside)
			require.NoError(t, err)
			assert.Equal(t, src, string(got))

			stat, err := os.Lstat(link)
			require.NoError(t, err)
			assert.NotZero(t, stat.Mode()&os.ModeSymlink)
		})
	}

	t.Run("allows link within directory", func(t *testing.T) {
		dir, _ := setup(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, "real.txt"), []byte(src), 0o600))
		symlink(t, "real.txt", filepath.Join(dir, "link.yaml"))

		conf := config.New()
		conf.NoSourceComment = true
		var stdout strings.Builder
		require.NoError(t, Process(conf, []string{dir}, nil, &stdout))
		assert.Equal(t, want, stdout.String())
	})

	t.Run("follows explicit link", func(t *testing.T) {
		dir, outside := setup(t)
		link := filepath.Join(dir, "link.yaml")
		symlink(t, outside, link)

		var stdout strings.Builder
		require.NoError(t, Process(config.New(), []string{link}, nil, &stdout))
		assert.Equal(t, want, stdout.String())
	})
}

func TestProcess_inplaceDir(t *testing.T) {
	const src, want = "a: a #yampl b\n", "a: b #yampl b\n"

	dir := t.TempDir()
	nested := filepath.Join(dir, "nested")
	require.NoError(t, os.Mkdir(nested, 0o755))
	path := filepath.Join(nested, "a.yaml")
	require.NoError(t, os.WriteFile(path, []byte(src), 0o600))

	conf := config.New()
	conf.Inplace = true
	require.NoError(t, Process(conf, []string{dir}, nil, nil))

	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, want, string(got))

	entries, err := os.ReadDir(nested)
	require.NoError(t, err)
	assert.Len(t, entries, 1, "temp file should be removed")
}
