package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

type FileBrowserInput struct {
	StartPath   string
	DownloadDir string
}

type FileBrowserResult struct {
	SelectedFiles []string
	Cancelled     bool
}

func FileBrowserScreen(input any) (any, error) {
	fbInput, ok := input.(FileBrowserInput)
	if !ok {
		fbInput = FileBrowserInput{StartPath: "/"}
	}

	currentPath := fbInput.StartPath
	if currentPath == "" {
		currentPath, _ = os.UserHomeDir()
	}

	var selectedFiles []string
	var lastSelectedIndex int
	var lastVisibleStart int

	for {
		items, paths := buildFileList(currentPath, selectedFiles)

		title := currentPath
		if len(selectedFiles) > 0 {
			title = fmt.Sprintf("%s (%d selected)", currentPath, len(selectedFiles))
		}

		options := gaba.DefaultListOptions(title, items)
		options.UseSmallTitle = true
		options.SelectedIndex = lastSelectedIndex
		options.VisibleStartIndex = lastVisibleStart
		options.FooterHelpItems = []gaba.FooterHelpItem{
			{ButtonName: "B", HelpText: "Back"},
			{ButtonName: "A", HelpText: "Select"},
		}
		if len(selectedFiles) > 0 {
			options.FooterHelpItems = append(options.FooterHelpItems,
				gaba.FooterHelpItem{ButtonName: "Y", HelpText: "Send", IsConfirmButton: true})
		}
		options.ActionButton = constants.VirtualButtonY

		result, err := gaba.List(options)

		if len(result.Selected) > 0 {
			lastSelectedIndex = result.Selected[0]
			lastVisibleStart = result.Selected[0] - result.VisiblePosition
		}

		if err == gaba.ErrCancelled {
			parent := filepath.Dir(currentPath)
			if parent == currentPath || currentPath == "/" {
				return FileBrowserResult{Cancelled: true}, nil
			}
			currentPath = parent
			lastSelectedIndex = 0
			lastVisibleStart = 0
			continue
		}
		if err != nil {
			return nil, err
		}

		if result.Action == gaba.ListActionTriggered && len(selectedFiles) > 0 {
			return FileBrowserResult{SelectedFiles: selectedFiles}, nil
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
			lastSelectedIndex = 0
			lastVisibleStart = 0
		} else {
			found := -1
			for i, f := range selectedFiles {
				if f == selectedPath {
					found = i
					break
				}
			}
			if found >= 0 {
				selectedFiles = append(selectedFiles[:found], selectedFiles[found+1:]...)
			} else {
				selectedFiles = append(selectedFiles, selectedPath)
			}
		}
	}
}

func buildFileList(dir string, selectedFiles []string) ([]gaba.MenuItem, []string) {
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

	var dirs, files []os.DirEntry
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if entry.IsDir() {
			dirs = append(dirs, entry)
		} else {
			files = append(files, entry)
		}
	}

	sort.Slice(dirs, func(i, j int) bool {
		return strings.ToLower(dirs[i].Name()) < strings.ToLower(dirs[j].Name())
	})
	sort.Slice(files, func(i, j int) bool {
		return strings.ToLower(files[i].Name()) < strings.ToLower(files[j].Name())
	})

	selectedMap := make(map[string]bool)
	for _, f := range selectedFiles {
		selectedMap[f] = true
	}

	for _, entry := range dirs {
		items = append(items, gaba.MenuItem{Text: "󰉋 " + entry.Name()})
		paths = append(paths, filepath.Join(dir, entry.Name()))
	}

	for _, entry := range files {
		path := filepath.Join(dir, entry.Name())
		icon := "󰄱 "
		if selectedMap[path] {
			icon = "󰄵 "
		}

		info, _ := entry.Info()
		size := ""
		if info != nil {
			size = formatSize(info.Size())
		}

		text := icon + entry.Name()
		if size != "" {
			padding := max(30-len(entry.Name()), 2)
			text = icon + entry.Name() + strings.Repeat(" ", padding) + size
		}

		items = append(items, gaba.MenuItem{Text: text})
		paths = append(paths, path)
	}

	return items, paths
}
