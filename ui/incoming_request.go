package ui

import (
	"errors"
	"fmt"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"retrosend/localsend"
)

type IncomingRequestInput struct {
	Request     *localsend.PrepareUploadRequest
	DownloadDir string
}

type IncomingRequestResult struct {
	Accepted   bool
	CustomPath string
}

func IncomingRequestScreen(input any) (any, error) {
	irInput, ok := input.(IncomingRequestInput)
	if !ok || irInput.Request == nil {
		return IncomingRequestResult{Accepted: false}, nil
	}

	req := irInput.Request

	var totalSize int64
	var fileList []gaba.MetadataItem
	for _, f := range req.Files {
		totalSize += f.Size
		fileList = append(fileList, gaba.MetadataItem{
			Label: f.FileName,
			Value: formatSize(f.Size),
		})
	}

	fromText := req.Info.Alias
	if req.Info.DeviceModel != "" {
		fromText += " (" + req.Info.DeviceModel + ")"
	}

	sections := []gaba.Section{
		{
			Type:  gaba.SectionTypeInfo,
			Title: "From",
			Metadata: []gaba.MetadataItem{
				{Label: "Device", Value: fromText},
				{Label: "Files", Value: fmt.Sprintf("%d", len(req.Files))},
				{Label: "Total Size", Value: formatSize(totalSize)},
			},
		},
		{
			Type:     gaba.SectionTypeInfo,
			Title:    "Files",
			Metadata: fileList,
		},
	}

	options := gaba.DefaultInfoScreenOptions()
	options.Sections = sections
	options.ConfirmButton = constants.VirtualButtonA

	footer := []gaba.FooterHelpItem{
		{ButtonName: "B", HelpText: "Decline"},
		{ButtonName: "A", HelpText: "Accept"},
	}

	_, err := gaba.DetailScreen("Incoming Transfer", options, footer)
	if errors.Is(err, gaba.ErrCancelled) {
		return IncomingRequestResult{Accepted: false}, nil
	}
	if err != nil {
		return IncomingRequestResult{Accepted: false}, nil
	}

	folderResult := FolderPickerScreen(FolderPickerInput{
		StartPath: irInput.DownloadDir,
	})
	if folderResult.Cancelled {
		return IncomingRequestScreen(input)
	}

	return IncomingRequestResult{
		Accepted:   true,
		CustomPath: folderResult.SelectedPath,
	}, nil
}
