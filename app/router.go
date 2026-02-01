package main

import (
	"context"
	"log"

	"retrosend/ui"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
)

func SetupRouter() *router.Router {
	r := router.New()

	r.Register(ScreenHome, ui.HomeScreen)
	r.Register(ScreenFileBrowser, ui.FileBrowserScreen)
	r.Register(ScreenDeviceList, ui.DeviceListScreen)
	r.Register(ScreenSendWaiting, ui.SendWaitingScreen)
	r.Register(ScreenIncomingRequest, ui.IncomingRequestScreen)
	r.Register(ScreenTransfer, ui.TransferScreen)

	r.OnTransition(handleTransition)

	return r
}

func handleTransition(from router.Screen, result any, stack *router.Stack) (router.Screen, any) {
	// Check for pending incoming request before handling normal transition
	// Don't intercept if we're already on IncomingRequest or Transfer screens
	if from != ScreenIncomingRequest && from != ScreenTransfer {
		if pending := State.GetPendingIncomingRequest(); pending != nil {
			log.Printf("[Router] Pending incoming request detected, redirecting to IncomingRequestScreen")
			State.SetIncomingRequest(pending)
			State.ClearPendingIncomingRequest()
			// Push current screen to stack so we can return after handling
			stack.Push(from, result, nil)
			return ScreenIncomingRequest, ui.IncomingRequestInput{
				Request:     pending,
				DownloadDir: State.Config.StartDirectory,
			}
		}
	}

	switch from {
	case ScreenHome:
		return handleHomeTransition(result, stack)
	case ScreenFileBrowser:
		return handleFileBrowserTransition(result, stack)
	case ScreenDeviceList:
		return handleDeviceListTransition(result, stack)
	case ScreenSendWaiting:
		return handleSendWaitingTransition(result, stack)
	case ScreenIncomingRequest:
		return handleIncomingRequestTransition(result, stack)
	case ScreenTransfer:
		return handleTransferTransition(result, stack)
	}
	return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
}

func handleHomeTransition(result any, stack *router.Stack) (router.Screen, any) {
	homeResult, ok := result.(ui.HomeResult)
	if !ok {
		return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
	}

	switch homeResult.Action {
	case "quit":
		return router.ScreenExit, nil
	case "send":
		stack.Push(ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}, nil)
		return ScreenFileBrowser, ui.FileBrowserInput{StartPath: State.Config.StartDirectory, DownloadDir: State.Config.StartDirectory}
	case "incoming":
		if homeResult.IncomingRequest != nil {
			log.Printf("[Router] Incoming request from HomeScreen: %s", homeResult.IncomingRequest.Info.Alias)
			State.SetIncomingRequest(homeResult.IncomingRequest)
			State.ClearPendingIncomingRequest() // Clear pending since we picked it up from channel
			stack.Push(ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}, nil)
			return ScreenIncomingRequest, ui.IncomingRequestInput{
				Request:     homeResult.IncomingRequest,
				DownloadDir: State.Config.StartDirectory,
			}
		}
	}
	return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
}

func handleFileBrowserTransition(result any, stack *router.Stack) (router.Screen, any) {
	fbResult, ok := result.(ui.FileBrowserResult)
	if !ok || fbResult.Cancelled {
		State.ClearTransferState()
		return popStack(stack)
	}

	State.SetSelectedFiles(fbResult.SelectedFiles)
	stack.Push(ScreenFileBrowser, ui.FileBrowserInput{StartPath: State.Config.StartDirectory, DownloadDir: State.Config.StartDirectory}, nil)

	return ScreenDeviceList, ui.DeviceListInput{Discovery: State.Discovery}
}

func handleDeviceListTransition(result any, stack *router.Stack) (router.Screen, any) {
	dlResult, ok := result.(ui.DeviceListResult)
	if !ok || dlResult.Cancelled {
		log.Printf("[Router] DeviceList cancelled or invalid result")
		State.ClearTransferState()
		return popStack(stack)
	}

	if dlResult.SelectedDevice == nil {
		log.Printf("[Router] No device selected")
		return popStack(stack)
	}

	log.Printf("[Router] Device selected: %s @ %s", dlResult.SelectedDevice.Alias, dlResult.SelectedDevice.IP)

	State.SetTargetDevice(dlResult.SelectedDevice)
	files := State.GetSelectedFiles()

	log.Printf("[Router] Files to send: %v", files)

	if len(files) == 0 {
		log.Printf("[Router] No files selected, going back")
		return popStack(stack)
	}

	return ScreenSendWaiting, ui.SendWaitingInput{
		Client: State.Client,
		Device: dlResult.SelectedDevice,
		Files:  files,
	}
}

func handleSendWaitingTransition(result any, stack *router.Stack) (router.Screen, any) {
	swResult, ok := result.(ui.SendWaitingResult)
	if !ok || swResult.Cancelled || swResult.Rejected {
		log.Printf("[Router] SendWaiting cancelled or rejected")
		State.ClearTransferState()
		return popStack(stack)
	}

	if swResult.Session == nil {
		log.Printf("[Router] No session returned")
		State.ClearTransferState()
		return popStack(stack)
	}

	log.Printf("[Router] Transfer accepted, starting upload")
	State.SetActiveSession(swResult.Session, true)

	device := State.GetTargetDevice()
	files := State.GetSelectedFiles()

	go func() {
		err := State.Client.UploadFiles(context.Background(), device, swResult.Session, files)
		if err != nil {
			log.Printf("[Router] UploadFiles failed: %v", err)
		}
	}()

	return ScreenTransfer, ui.TransferInput{Session: swResult.Session, IsSending: true}
}

func handleIncomingRequestTransition(result any, stack *router.Stack) (router.Screen, any) {
	irResult, ok := result.(ui.IncomingRequestResult)
	if !ok {
		State.IncomingResponseChan <- false
		State.ClearTransferState()
		return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
	}

	if !irResult.Accepted {
		State.IncomingResponseChan <- false
		State.ClearTransferState()
		return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
	}

	// Set custom download path if provided
	if irResult.CustomPath != "" {
		State.SetCustomDownloadPath(irResult.CustomPath)
		log.Printf("[Router] Using custom download path: %s", irResult.CustomPath)
	}

	// Send acceptance to handler
	State.IncomingResponseChan <- true

	// Wait for session to be created by the handler
	log.Printf("[Router] Waiting for session to be created...")
	session := <-State.IncomingSessionChan
	log.Printf("[Router] Session received: %s", session.ID)

	return ScreenTransfer, ui.TransferInput{Session: session, IsSending: false}
}

func handleTransferTransition(_ any, _ *router.Stack) (router.Screen, any) {
	State.ClearTransferState()
	return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
}

func popStack(stack *router.Stack) (router.Screen, any) {
	entry := stack.Pop()
	if entry == nil {
		return ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan}
	}
	return entry.Screen, entry.Input
}
