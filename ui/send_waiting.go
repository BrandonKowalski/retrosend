package ui

import (
	"context"
	"errors"
	"fmt"
	"log"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"retrosend/localsend"
)

type SendWaitingInput struct {
	Client *localsend.Client
	Device *localsend.DeviceInfo
	Files  []string
}

type SendWaitingResult struct {
	Cancelled bool
	Rejected  bool
	Session   *localsend.Session
}

func SendWaitingScreen(input any) (any, error) {
	swInput, ok := input.(SendWaitingInput)
	if !ok {
		return SendWaitingResult{Cancelled: true}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())

	type prepareResult struct {
		session *localsend.Session
		err     error
	}
	resultChan := make(chan prepareResult, 1)

	go func() {
		session, err := swInput.Client.PrepareUpload(ctx, swInput.Device, swInput.Files)
		resultChan <- prepareResult{session: session, err: err}
	}()

	message := fmt.Sprintf("Waiting for %s to accept...", swInput.Device.Alias)

	session, err := gaba.ProcessMessage(
		message,
		gaba.ProcessMessageOptions{
			ProcessInput: true,
			CancelButton: constants.VirtualButtonB,
			FooterHelpItems: []gaba.FooterHelpItem{
				{ButtonName: "B", HelpText: "Cancel"},
			},
		},
		func() (*localsend.Session, error) {
			res := <-resultChan
			return res.session, res.err
		},
	)

	if errors.Is(err, gaba.ErrCancelled) {
		log.Printf("[SendWaiting] User cancelled, aborting request")
		cancel()
		<-resultChan
		go func() {
			_ = swInput.Client.Cancel(context.Background(), swInput.Device, "")
		}()
		return SendWaitingResult{Cancelled: true}, nil
	}

	cancel()

	if err != nil {
		log.Printf("[SendWaiting] Request rejected or failed: %v", err)
		return SendWaitingResult{Rejected: true}, nil
	}

	return SendWaitingResult{Session: session}, nil
}
