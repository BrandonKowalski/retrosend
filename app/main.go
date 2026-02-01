package main

import (
	"context"
	"log"
	"net"
	"time"

	"retrosend/cfw/muos"
	"retrosend/internal"
	"retrosend/localsend"
	"retrosend/ui"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

func main() {
	log.Printf("[Main] RetroSend starting...")

	logNetworkInterfaces()

	cfg := internal.DefaultConfig()

	InitState(cfg)

	State.Server = localsend.NewServer(cfg, State.Sessions)
	if err := State.Server.Initialize(); err != nil {
		log.Printf("[Main] Failed to initialize server: %v", err)
		panic(err)
	}

	deviceInfo := State.Server.GetDeviceInfo()
	log.Printf("[Main] Device info: alias=%s, fingerprint=%s", deviceInfo.Alias, deviceInfo.Fingerprint)

	State.Discovery = localsend.NewDiscovery(deviceInfo)
	State.Client = localsend.NewClient(deviceInfo, State.Sessions)
	State.Server.SetDiscovery(State.Discovery)

	State.Server.OnIncomingRequest = func(ctx context.Context, req *localsend.PrepareUploadRequest) bool {
		log.Printf("[Main] Incoming request received, sending to UI")

		// Send to channel - block until home screen picks it up (with timeout)
		// Also check if sender disconnected
		select {
		case State.IncomingRequestChan <- req:
			log.Printf("[Main] Request sent to UI channel")
		case <-ctx.Done():
			log.Printf("[Main] Sender disconnected before UI could respond")
			return false
		case <-time.After(5 * time.Second):
			log.Printf("[Main] UI not responding to channel, declining")
			return false
		}

		// Wait for response with timeout
		// Also check if sender disconnected
		select {
		case accepted := <-State.IncomingResponseChan:
			log.Printf("[Main] UI responded: accepted=%v", accepted)
			return accepted
		case <-ctx.Done():
			log.Printf("[Main] Sender disconnected while waiting for user response")
			// Signal UI that sender cancelled
			select {
			case State.IncomingCancelledChan <- struct{}{}:
			default:
			}
			// Drain any pending response to avoid affecting next request
			go func() {
				select {
				case <-State.IncomingResponseChan:
					log.Printf("[Main] Drained stale response from UI")
				case <-time.After(5 * time.Second):
				}
			}()
			return false
		case <-time.After(60 * time.Second):
			log.Printf("[Main] UI response timeout, declining")
			return false
		}
	}

	State.Server.OnSessionCreated = func(session *localsend.Session) {
		log.Printf("[Main] Session created: %s", session.ID)
		State.SetActiveSession(session, false)
		State.IncomingSessionChan <- session
	}

	State.Server.GetDownloadDir = func() string {
		return State.GetDownloadPath()
	}

	if err := State.Discovery.Start(); err != nil {
		log.Printf("[Main] Failed to start discovery: %v", err)
	}

	if err := State.Server.Start(); err != nil {
		log.Printf("[Main] Failed to start server: %v", err)
		panic(err)
	}

	log.Printf("[Main] Server and discovery started, launching UI")

	// Apply muOS input mapping if needed
	if internal.GetCFW() == internal.MuOS {
		if mappingBytes, err := muos.GetInputMappingBytes(); err == nil {
			gaba.SetInputMappingBytes(mappingBytes)
		} else {
			log.Printf("[Main] Failed to load muOS input mapping: %v", err)
		}
	}

	gaba.Init(gaba.Options{
		WindowTitle:    "RetroSend",
		ShowBackground: true,
	})
	defer gaba.Close()

	router := SetupRouter()
	router.Run(ScreenHome, ui.HomeInput{DeviceName: State.Config.DeviceAlias, IncomingRequestChan: State.IncomingRequestChan})

	State.Server.Stop()
	State.Discovery.Stop()
}

func logNetworkInterfaces() {
	interfaces, err := net.Interfaces()
	if err != nil {
		log.Printf("[Main] Failed to get network interfaces: %v", err)
		return
	}

	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil {
				log.Printf("[Main] Network interface: %s = %s", iface.Name, ipnet.IP.String())
			}
		}
	}
}
