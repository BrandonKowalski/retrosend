package ui

import (
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"retrosend/localsend"
)

type DeviceListInput struct {
	Discovery *localsend.Discovery
}

type DeviceListResult struct {
	SelectedDevice *localsend.DeviceInfo
	Cancelled      bool
}

func DeviceListScreen(input any) (any, error) {
	dlInput, ok := input.(DeviceListInput)
	if !ok {
		return DeviceListResult{Cancelled: true}, nil
	}

	for {
		devices := dlInput.Discovery.GetDevices()

		// If no devices, poll with ProcessMessage
		if len(devices) == 0 {
			// Poll for devices with timeout
			_, _ = gaba.ProcessMessage(
				"Searching for devices...",
				gaba.ProcessMessageOptions{},
				func() (bool, error) {
					time.Sleep(500 * time.Millisecond)
					return true, nil
				},
			)
			continue
		}

		// Devices found - show the list
		var items []gaba.MenuItem
		for _, device := range devices {
			model := device.DeviceModel
			if model == "" {
				model = string(device.DeviceType)
			}
			items = append(items, gaba.MenuItem{
				Text:     device.Alias + " (" + model + ")",
				Metadata: device,
			})
		}

		options := gaba.DefaultListOptions("Select Device", items)
		options.FooterHelpItems = []gaba.FooterHelpItem{
			{ButtonName: "A", HelpText: "Select"},
			{ButtonName: "B", HelpText: "Back"},
		}

		result, err := gaba.List(options)
		if err == gaba.ErrCancelled {
			return DeviceListResult{Cancelled: true}, nil
		}
		if err != nil {
			return nil, err
		}

		if len(result.Selected) == 0 || result.Selected[0] >= len(devices) {
			continue
		}

		return DeviceListResult{SelectedDevice: devices[result.Selected[0]]}, nil
	}
}
