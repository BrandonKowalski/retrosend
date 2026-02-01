package ui

import (
	"errors"
	"fmt"
	"retrosend/localsend"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

type HomeInput struct {
	DeviceName          string
	IncomingRequestChan <-chan *localsend.PrepareUploadRequest
}

type HomeResult struct {
	Action          string
	IncomingRequest *localsend.PrepareUploadRequest
}

func HomeScreen(input any) (any, error) {
	homeInput, _ := input.(HomeInput)

	for {
		action := showHomeMenu(homeInput.DeviceName)
		switch action {
		case "send":
			return HomeResult{Action: "send"}, nil
		case "receive":
			req := listenForTransfers(homeInput.IncomingRequestChan)
			if req != nil {
				return HomeResult{Action: "incoming", IncomingRequest: req}, nil
			}
			continue
		case "quit":
			return HomeResult{Action: "quit"}, nil
		}
	}
}

func showHomeMenu(deviceName string) string {
	items := []gaba.MenuItem{
		{Text: "Receive"},
		{Text: "Send"},
	}

	title := fmt.Sprintf("%s (%s)", "RetroSend", deviceName)

	options := gaba.DefaultListOptions(title, items)
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{
		{ButtonName: "B", HelpText: "Quit"},
		{ButtonName: "A", HelpText: "Select"},
	}

	result, err := gaba.List(options)
	if errors.Is(err, gaba.ErrCancelled) {
		return "quit"
	}
	if err != nil || len(result.Selected) == 0 {
		return ""
	}

	switch result.Selected[0] {
	case 0:
		return "receive"
	case 1:
		return "send"
	}
	return ""
}

func listenForTransfers(incomingChan <-chan *localsend.PrepareUploadRequest) *localsend.PrepareUploadRequest {
	req, err := gaba.ProcessMessage(
		"Listening for transfers...",
		gaba.ProcessMessageOptions{
			ProcessInput: true,
			CancelButton: constants.VirtualButtonB,
			FooterHelpItems: []gaba.FooterHelpItem{
				{ButtonName: "B", HelpText: "Cancel"},
			},
		},
		func() (*localsend.PrepareUploadRequest, error) {
			if incomingChan == nil {
				select {}
			}
			req := <-incomingChan
			return req, nil
		},
	)

	if errors.Is(err, gaba.ErrCancelled) {
		return nil
	}
	return req
}
