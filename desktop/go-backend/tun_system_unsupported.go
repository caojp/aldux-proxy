//go:build !windows && !darwin && !linux

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
)

const tunSupported = false

func defaultTunInterfaceName() string { return "" }

func newElevatedTunHelperCommand(string, []string) (*exec.Cmd, error) {
	return nil, fmt.Errorf("TUN elevation is not supported on %s", runtime.GOOS)
}

func configureTunSystem(string, tunConfig) (*tunCleanup, error) {
	return nil, errors.New("TUN system configuration is not supported on this platform")
}
