package files_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/term/builtin/files"
	"github.com/kode4food/toe/internal/term/builtin/test"
)

func TestHostModule(t *testing.T) {
	e, km, reg := test.EnvWithRegistry(t, "")
	assert.Nil(t, km.ResolveCommand("open-folder-in-new-tab"))
	var opened []string
	assert.NoError(t, reg.RegisterModule(files.HostModule(func(path string) error {
		opened = append(opened, path)
		return nil
	})))

	t.Run("needs a folder", func(t *testing.T) {
		res := test.RunCmd(t, km, e, "open-folder-in-new-tab")
		assert.Error(t, res.Error)
		assert.Empty(t, opened)
	})

	t.Run("passes the folder on", func(t *testing.T) {
		res := test.RunCmdArgs(t, km, e, "open-folder-in-new-tab", "sub")
		assert.NoError(t, res.Error)
		assert.Equal(t, []string{"sub"}, opened)
	})
}
