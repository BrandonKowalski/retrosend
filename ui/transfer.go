package ui

import (
	"fmt"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"go.uber.org/atomic"
	"retrosend/localsend"
)

type TransferInput struct {
	Session   *localsend.Session
	IsSending bool
}

type TransferResult struct {
	Completed bool
	Cancelled bool
}

func TransferScreen(input any) (any, error) {
	tInput, ok := input.(TransferInput)
	if !ok || tInput.Session == nil {
		return TransferResult{Cancelled: true}, nil
	}

	session := tInput.Session

	direction := "Receiving"
	if tInput.IsSending {
		direction = "Sending"
	}

	deviceName := "Unknown"
	if session.DeviceInfo != nil {
		deviceName = session.DeviceInfo.Alias
	}

	fileCount := len(session.Files)
	fileText := "file"
	if fileCount != 1 {
		fileText = "files"
	}

	message := fmt.Sprintf("%s %d %s\nfrom %s", direction, fileCount, fileText, deviceName)
	progress := atomic.NewFloat64(0)

	_, _ = gaba.ProcessMessage(
		message,
		gaba.ProcessMessageOptions{
			ShowProgressBar: true,
			Progress:        progress,
		},
		func() (bool, error) {
			for !session.IsComplete() && session.Status != localsend.TransferCancelled && session.Status != localsend.TransferFailed {
				pct := session.GetProgress()
				progress.Store(pct / 100.0)
				time.Sleep(100 * time.Millisecond)
			}
			progress.Store(1.0)
			return true, nil
		},
	)

	status := "Transfer Complete!"
	switch session.Status {
	case localsend.TransferCancelled:
		status = "Transfer Cancelled"
	case localsend.TransferFailed:
		status = "Transfer Failed"
	}

	_, _ = gaba.ConfirmationMessage(status, []gaba.FooterHelpItem{
		{ButtonName: "A", HelpText: "OK"},
	}, gaba.MessageOptions{})

	return TransferResult{
		Completed: session.Status == localsend.TransferCompleted,
		Cancelled: session.Status == localsend.TransferCancelled,
	}, nil
}
