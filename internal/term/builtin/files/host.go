package files

import (
	"embed"

	"github.com/kode4food/toe/internal/i18n"
	"github.com/kode4food/toe/internal/term/builtin/kit"
	"github.com/kode4food/toe/internal/term/command"
	"github.com/kode4food/toe/internal/view"
)

const actOpenFolderInNewTab = "open_folder_in_new_tab"

//go:embed i18n/host.*.json
var hostFS embed.FS

// HostModule returns the commands that need an app hosting toe, which openFolder reaches
func HostModule(openFolder func(string) error) command.Module {
	return command.Module{
		Translations: i18n.LoadTranslations(hostFS),
		Commands: []command.Command{
			{
				Name:      actOpenFolderInNewTab,
				DocString: "Open a folder in a new tab of the app",
				Run: func(_ *view.Editor, args *command.Args) command.Result {
					if args == nil || args.IsEmpty() {
						return command.Result{Error: errNoDirectory}
					}
					path, _ := args.First()
					return command.Result{Error: openFolder(path)}
				},
				Modes:     command.PaneModes,
				Signature: kit.FileSig(kit.RequiredArg()),
			},
		},
	}
}
