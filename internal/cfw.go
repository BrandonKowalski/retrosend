package internal

import (
	"log"
	"os"
	"path/filepath"
	"strings"
)

type CFW string

const (
	NextUI  CFW = "NEXTUI"
	MuOS    CFW = "MUOS"
	Knulli  CFW = "KNULLI"
	Spruce  CFW = "SPRUCE"
	ROCKNIX CFW = "ROCKNIX"
)

func GetCFW() CFW {
	cfwEnv := strings.ToUpper(os.Getenv("CFW"))
	cfw := CFW(cfwEnv)

	switch cfw {
	case NextUI, MuOS, Knulli, Spruce, ROCKNIX:
		return cfw
	default:
		log.SetOutput(os.Stderr)
		log.Fatalf("Unsupported CFW: '%s'. Valid options: NEXTUI, MUOS, KNULLI, SPRUCE, ROCKNIX", cfwEnv)
		return ""
	}
}

// GetStartDirectory returns the directory where file browsing should start.
func GetStartDirectory() string {
	basePath := getBasePath()

	switch GetCFW() {
	case NextUI:
		return filepath.Join(basePath, "Roms")
	case MuOS:
		return "/mnt/union/ROMS"
	case Knulli, ROCKNIX:
		return filepath.Join(basePath, "roms")
	case Spruce:
		return filepath.Join(basePath, "Roms")
	default:
		home, _ := os.UserHomeDir()
		return home
	}
}

func getBasePath() string {
	if basePath := os.Getenv("BASE_PATH"); basePath != "" {
		return basePath
	}

	switch GetCFW() {
	case NextUI, Spruce:
		return "/mnt/SDCARD"
	case MuOS:
		return "/mnt/sdcard"
	case Knulli:
		return "/userdata"
	case ROCKNIX:
		return "/storage"
	default:
		home, _ := os.UserHomeDir()
		return home
	}
}

// GetDeviceModel attempts to detect the device model
func GetDeviceModel() string {
	// Check for Anbernic devices
	if data, err := os.ReadFile("/sys/firmware/devicetree/base/model"); err == nil {
		return strings.TrimSpace(string(data))
	}

	return "Handheld"
}
