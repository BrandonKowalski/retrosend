package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

type FolderPickerInput struct {
	StartPath string
}

type FolderPickerResult struct {
	SelectedPath string
	Cancelled    bool
}

func FolderPickerScreen(input FolderPickerInput) FolderPickerResult {
	currentPath := input.StartPath
	if currentPath == "" {
		currentPath, _ = os.UserHomeDir()
	}

	for {
		items, paths := buildFolderList(currentPath)

		options := gaba.DefaultListOptions(currentPath, items)
		options.UseSmallTitle = true
		options.FooterHelpItems = []gaba.FooterHelpItem{
			{ButtonName: "Menu", HelpText: "Cancel"},
			{ButtonName: "B", HelpText: "Back"},
			{ButtonName: "A", HelpText: "Open"},
			{ButtonName: "Start", HelpText: "Save"},
		}
		options.ActionButton = constants.VirtualButtonStart
		options.SecondaryActionButton = constants.VirtualButtonMenu
		options.MultiSelectConfirmButton = constants.VirtualButtonUnassigned

		result, err := gaba.List(options)
		if err == gaba.ErrCancelled {
			parent := filepath.Dir(currentPath)
			if parent == currentPath || currentPath == "/" {
				return FolderPickerResult{Cancelled: true}
			}
			currentPath = parent
			continue
		}
		if err != nil {
			return FolderPickerResult{Cancelled: true}
		}

		if result.Action == gaba.ListActionTriggered {
			return FolderPickerResult{SelectedPath: currentPath}
		}

		if result.Action == gaba.ListActionSecondaryTriggered {
			return FolderPickerResult{Cancelled: true}
		}

		if len(result.Selected) == 0 {
			continue
		}

		selectedPath := paths[result.Selected[0]]

		info, err := os.Stat(selectedPath)
		if err != nil {
			continue
		}

		if info.IsDir() {
			currentPath = selectedPath
		}
	}
}

func buildFolderList(dir string) ([]gaba.MenuItem, []string) {
	var items []gaba.MenuItem
	var paths []string

	if dir != "/" {
		items = append(items, gaba.MenuItem{Text: "󰁍 .."})
		paths = append(paths, filepath.Dir(dir))
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return items, paths
	}

	var dirs []os.DirEntry
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if entry.IsDir() {
			dirs = append(dirs, entry)
		}
	}

	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name()) < strings.ToLower(dirs[j].Name())
	})

	for _, entry := range dirs {
		items = append(items, gaba.MenuItem{Text: "󰉋 " + entry.Name()})
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}

	return items, paths
}
