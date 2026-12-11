// Package agent connects an MCP stdio client to the one running Fistbump core.
package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const endpointName = ".agent-endpoint.json"

type Endpoint struct {
	Port     int    `json:"port"`
	Instance string `json:"instance"`
}

// Publish atomically replaces the private descriptor after the desktop backend listens.
func Publish(dir string, endpoint Endpoint) error {
	file, err := os.CreateTemp(dir, ".agent-endpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(endpoint)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), filepath.Join(dir, endpointName))
}

func ReadEndpoint(dir string) (Endpoint, error) {
	var endpoint Endpoint
	file, err := os.Open(filepath.Join(dir, endpointName))
	if err != nil {
		return endpoint, err
	}
	defer file.Close()
	err = json.NewDecoder(file).Decode(&endpoint)
	return endpoint, err
}

func RemoveEndpoint(dir string, endpoint Endpoint) {
	if current, err := ReadEndpoint(dir); err == nil && current == endpoint {
		_ = os.Remove(filepath.Join(dir, endpointName))
	}
}
