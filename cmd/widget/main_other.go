//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "DualSenseBatteryWidget is a native Windows desktop widget.")
	fmt.Fprintln(os.Stderr, "Build for Windows with: GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags=\"-s -w -H=windowsgui\" -o dist/DualSenseBatteryWidget.exe ./cmd/widget")
	os.Exit(1)
}
