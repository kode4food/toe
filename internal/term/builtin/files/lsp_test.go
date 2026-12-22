package files_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/term/builtin/test"
	"github.com/kode4food/toe/internal/view"
)

type fakeLanguageServerController struct {
	view.LanguageServerController
	restarted []string
	stopped   []string
	executed  string
	args      []string
	location  string
	applied   string
	renamed   string
	symbols   []view.Symbol
	err       error
}

// RestartLanguageServers records the servers to restart
func (c *fakeLanguageServerController) RestartLanguageServers(
	_ *view.Document, names []string,
) ([]string, error) {
	c.restarted = slices.Clone(names)
	return names, c.err
}

// StopLanguageServers records the servers to stop
func (c *fakeLanguageServerController) StopLanguageServers(
	_ *view.Document, names []string,
) ([]string, error) {
	c.stopped = slices.Clone(names)
	return names, c.err
}

// ExecuteWorkspaceCommand records the command and its arguments
func (c *fakeLanguageServerController) ExecuteWorkspaceCommand(
	_ *view.Document, name string, args []string,
) error {
	c.executed = name
	c.args = slices.Clone(args)
	return c.err
}

// WorkspaceCommands offers the test command
func (*fakeLanguageServerController) WorkspaceCommands(*view.Document) ([]string, error) {
	return []string{"test"}, nil
}

// GotoDeclaration records the request and returns no locations
func (c *fakeLanguageServerController) GotoDeclaration(
	*view.Document, view.Id,
) ([]view.Location, error) {
	c.location = "declaration"
	return nil, c.err
}

// GotoDefinition records the request and returns no locations
func (c *fakeLanguageServerController) GotoDefinition(
	*view.Document, view.Id,
) ([]view.Location, error) {
	c.location = "definition"
	return nil, c.err
}

// GotoTypeDefinition records the request and returns no locations
func (c *fakeLanguageServerController) GotoTypeDefinition(
	*view.Document, view.Id,
) ([]view.Location, error) {
	c.location = "type-definition"
	return nil, c.err
}

// GotoImplementation records the request and returns no locations
func (c *fakeLanguageServerController) GotoImplementation(
	*view.Document, view.Id,
) ([]view.Location, error) {
	c.location = "implementation"
	return nil, c.err
}

// GotoReference records the request and returns no locations
func (c *fakeLanguageServerController) GotoReference(
	*view.Document, view.Id,
) ([]view.Location, error) {
	c.location = "reference"
	return nil, c.err
}

// RenameSymbolPrefill leaves the rename prompt empty
func (c *fakeLanguageServerController) RenameSymbolPrefill(
	*view.Document, view.Id,
) (string, error) {
	return "", c.err
}

// RenameSymbol records the new name
func (c *fakeLanguageServerController) RenameSymbol(
	_ *view.Document, _ view.Id, name string,
) error {
	c.renamed = name
	return c.err
}

// CodeActions offers a single fix
func (c *fakeLanguageServerController) CodeActions(
	*view.Document, view.Id,
) ([]view.CodeAction, error) {
	return []view.CodeAction{{ID: "test:0", Title: "fix"}}, c.err
}

// ApplyCodeAction records the applied action
func (c *fakeLanguageServerController) ApplyCodeAction(
	_ *view.Document, _ view.Id, action view.CodeAction,
) error {
	c.applied = action.ID
	return c.err
}

// DocumentSymbols returns the configured symbols
func (c *fakeLanguageServerController) DocumentSymbols(*view.Document) ([]view.Symbol, error) {
	return c.symbols, c.err
}

// WorkspaceSymbols returns the configured symbols
func (c *fakeLanguageServerController) WorkspaceSymbols(
	*view.Document, string,
) ([]view.Symbol, error) {
	return c.symbols, c.err
}

func TestLSPCommands(t *testing.T) {
	t.Run("restart reports server names", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "lsp-restart", "gopls")

		assert.Equal(t, []string{"gopls"}, ctl.restarted)
		assert.Equal(t, "language servers restarted: gopls", res.Message)
	})

	t.Run("stop reports server names", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "lsp-stop", "gopls")

		assert.Equal(t, []string{"gopls"}, ctl.stopped)
		assert.Equal(t, "language servers stopped: gopls", res.Message)
	})

	t.Run("missing controller reports no lsp", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")

		res := test.RunCmdArgs(t, km, e, "lsp-restart", "")

		assert.Equal(t, "error: LSP not defined for document", res.Message)
	})

	t.Run("workspace command reports error", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{
			err: errors.New("workspace command unavailable: test"),
		}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "lsp-workspace-command", "test {}")

		assert.Equal(t, "error: workspace command unavailable: test", res.Message)
	})

	t.Run("workspace command executes", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "lsp-workspace-command", "test {}")

		assert.Equal(t, "test", ctl.executed)
		assert.Equal(t, []string{"{}"}, ctl.args)
		assert.Equal(t, "executed workspace command: test", res.Message)
	})

	t.Run("workspace command opens picker", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "lsp-workspace-command", "")

		assert.Empty(t, res.Message)
	})

	t.Run("goto definition is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "goto_definition", "")

		assert.Empty(t, res.Message)
		assert.Equal(t, "definition", ctl.location)
	})

	t.Run("goto reference is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "goto_reference", "")

		// the request runs behind the picker, so the controller has not necessarily been called by
		// the time the command returns
		assert.Empty(t, res.Message)
	})

	t.Run("rename symbol is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "rename_symbol", "")

		assert.Empty(t, res.Message)
	})

	t.Run("code action is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "code_action", "")

		assert.Empty(t, res.Message)
	})

	t.Run("symbol picker is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{
			symbols: []view.Symbol{
				{Name: "main", Kind: "function"},
			},
		}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "symbol_picker", "")

		assert.Empty(t, res.Message)
	})

	t.Run("workspace symbol picker is registered", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)

		res := test.RunCmdArgs(t, km, e, "workspace_symbol_picker", "")

		assert.Empty(t, res.Message)
	})
}

func TestLSPCommandErrors(t *testing.T) {
	t.Run("generic error", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{
			err: errors.New("restart failed"),
		}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-restart", "gopls")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("ErrNoLanguageServer", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{err: view.ErrNoLanguageServer}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-restart", "gopls")
		assert.Contains(t, res.Message, "LSP not defined")
	})

	t.Run("ErrUnknownLanguageServer", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{err: view.ErrUnknownLanguageServer}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-restart", "gopls")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("ErrWorkspaceCommand", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{err: view.ErrWorkspaceCommand}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-restart", "gopls")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("stop error", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{
			err: errors.New("stop failed"),
		}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-stop", "gopls")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("stop no document", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		v := e.FocusedView()
		assert.NotNil(t, v)
		e.Tree().Remove(v.ID())
		res := test.RunCmdArgs(t, km, e, "lsp-stop", "gopls")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("workspace command no document", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		v := e.FocusedView()
		assert.NotNil(t, v)
		e.Tree().Remove(v.ID())
		res := test.RunCmdArgs(t, km, e, "lsp-workspace-command", "test {}")
		assert.Contains(t, res.Message, "error")
	})

	t.Run("restart empty names", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)
		res := test.RunCmd(t, km, e, "lsp-restart")
		assert.Contains(t, res.Message, "no language servers")
	})

	t.Run("stop empty names", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)
		res := test.RunCmd(t, km, e, "lsp-stop")
		assert.Contains(t, res.Message, "no language servers")
	})

	t.Run("one arg passes nil args", func(t *testing.T) {
		e, km, _ := test.EnvWithRegistry(t, "")
		ctl := &fakeLanguageServerController{}
		e.SetLanguageServerController(ctl)
		res := test.RunCmdArgs(t, km, e, "lsp-workspace-command", "test")
		assert.Contains(t, res.Message, "executed workspace command: test")
		assert.Nil(t, ctl.args)
	})
}
