package editor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/tester/internal/editor"
)

func TestCommand(t *testing.T) {
	for name, tc := range map[string]struct {
		template  string
		fallbacks []string
		want      []string
	}{
		"template wins":     {"zed {file}:{line}", []string{"vim"}, []string{"zed", "/a b/x_test.go:7"}},
		"first fallback":    {"", []string{"", "nvim"}, []string{"nvim", "+7", "/a b/x_test.go"}},
		"fallback has args": {"", []string{"code --wait"}, []string{"code", "--wait", "--goto", "/a b/x_test.go:7"}},
		"unknown editor":    {"", []string{"myedit"}, []string{"myedit", "/a b/x_test.go"}},
	} {
		t.Run(name, func(t *testing.T) {
			cmd, err := editor.New(tc.template, tc.fallbacks...).Command("/a b/x_test.go", 7)

			require.NoError(t, err)
			assert.Equal(t, tc.want, cmd.Args)
		})
	}
}

func TestNoEditor(t *testing.T) {
	_, err := editor.New("", "", "").Command("x", 1)

	assert.Error(t, err)
}
