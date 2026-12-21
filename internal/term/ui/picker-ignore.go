package ui

import (
	_ "embed"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/kode4food/toe/internal/ignore"
	"github.com/kode4food/toe/internal/set"
)

// PickerIgnoreOptions is which classes of path a picker walk includes
type PickerIgnoreOptions struct {
	Hidden      bool
	Parents     bool
	IgnoreFiles bool
}

var (
	//go:embed picker-excluded-types.json
	excludedPickerTypeData []byte

	// Shared read-only by all pickers
	excludedPickerTypes = loadExcludedPickerTypes()
)

// SkipPickerPathArgs holds the entry a picker file-walk is considering and the ignore state to test
// it against
type SkipPickerPathArgs struct {
	Rel     string
	Path    string
	Entry   os.DirEntry
	Ignores []ignore.Rules
	Opts    PickerIgnoreOptions
}

// SkipPickerPath reports whether a walked entry should be excluded from a picker's file listing
// under the given ignore rules
func SkipPickerPath(args SkipPickerPathArgs) bool {
	name := args.Entry.Name()
	if args.Opts.Hidden && strings.HasPrefix(name, ".") {
		return true
	}
	if isExcludedPickerType(name) {
		return true
	}
	return ignore.Matches(args.Ignores, ignore.Candidate{
		Rel:   args.Rel,
		Path:  args.Path,
		IsDir: args.Entry.IsDir(),
	})
}

// LoadIgnoreFiles collects the ignore rules that apply to path, nearest directory last, when the
// options read ignore files at all
func LoadIgnoreFiles(target ignore.Target, opts PickerIgnoreOptions) []ignore.Rules {
	if !opts.IgnoreFiles {
		return nil
	}
	return ignore.Load(target, opts.Parents)
}

// DefaultPickerIgnoreOptions is the ignore behavior file-walking pickers use when a caller does not
// need to customize it
func DefaultPickerIgnoreOptions() PickerIgnoreOptions {
	return PickerIgnoreOptions{
		Hidden:      true,
		Parents:     true,
		IgnoreFiles: true,
	}
}

func isExcludedPickerType(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return excludedPickerTypes.Contains(ext)
}

func loadExcludedPickerTypes() set.Set[string] {
	var types set.Set[string]
	if err := json.Unmarshal(excludedPickerTypeData, &types); err != nil {
		panic(err)
	}
	return types
}
