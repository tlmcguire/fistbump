//go:build !darwin && !linux

package main

import "errors"

// ttyPassword has no hidden prompt on this platform. Use --password-stdin or FISTBUMP_APP_PASSWORD.
func ttyPassword(string) (string, error) {
	return "", errors.New("no terminal prompt on this platform")
}
