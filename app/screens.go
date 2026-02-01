package main

import "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"

// Screen identifiers for the FSM router
const (
	ScreenHome router.Screen = iota
	ScreenFileBrowser
	ScreenDeviceList
	ScreenSendWaiting
	ScreenIncomingRequest
	ScreenTransfer
)
