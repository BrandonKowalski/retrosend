package internal

import (
	"math/rand"
)

type Config struct {
	DeviceAlias    string
	StartDirectory string
}

func DefaultConfig() *Config {
	return &Config{
		DeviceAlias:    generateRandomName(),
		StartDirectory: GetStartDirectory(),
	}
}

func generateRandomName() string {
	names := []string{
		"Marcio the Plumber",
		"Sanic the Hegehog",
		"Solid Snek",
		"Mister Chef",
		"Cumulus Strafe",
		"Kurby",
		"Spiros the Dragon",
		"Brash Candicoot",
		"Gerald of Trivia",
		"Additional Pylons",
		"Dankey Kang",
		"Yoooooooshi!",
	}
	return names[rand.Intn(len(names))]
}
