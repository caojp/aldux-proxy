//go:build linux

package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
)

const tunSupported = true

func defaultTunInterfaceName() string { return "aldux0" }

func newElevatedTunHelperCommand(executable string, args []string) (*exec.Cmd, error) {
	if executable == "" {
		return nil, errors.New("empty TUN helper executable")
	}
	if _, err := exec.LookPath("pkexec"); err != nil {
		return nil, errors.New("pkexec is required to enable TUN on Linux")
	}
	cmd := exec.Command("pkexec", append([]string{executable}, args...)...)
	cmd.Env = tunHelperEnvironment()
	return cmd, nil
}

type linuxDefaultRoute struct {
	gateway       string
	interfaceName string
}

func physicalDefaultRouteLinux() (linuxDefaultRoute, error) {
	output, err := systemCommandOutput("ip", "-4", "route", "show", "default")
	if err != nil {
		return linuxDefaultRoute{}, err
	}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "default" {
			continue
		}
		var route linuxDefaultRoute
		for i := 1; i < len(fields)-1; i++ {
			switch fields[i] {
			case "via":
				route.gateway = fields[i+1]
			case "dev":
				route.interfaceName = fields[i+1]
			}
		}
		if route.interfaceName == "" {
			continue
		}
		if route.gateway != "" {
			gateway, err := netip.ParseAddr(route.gateway)
			if err != nil || !gateway.Is4() {
				continue
			}
			route.gateway = gateway.String()
		}
		return route, nil
	}
	return linuxDefaultRoute{}, errors.New("Linux physical IPv4 default route was not found")
}

func linuxHostRouteArgs(action, nodeIP string, physical linuxDefaultRoute) []string {
	args := []string{"-4", "route", action, nodeIP + "/32"}
	if physical.gateway != "" {
		args = append(args, "via", physical.gateway)
	}
	return append(args, "dev", physical.interfaceName)
}

func configureResolvectlDNS(interfaceName string, cleanup *tunCleanup) error {
	if err := runSystemCommand("resolvectl", "dns", interfaceName, "1.1.1.1", "1.0.0.1"); err != nil {
		revertErr := runSystemCommand("resolvectl", "revert", interfaceName)
		return errors.Join(err, revertErr)
	}
	cleanup.add(func() error {
		return runSystemCommand("resolvectl", "revert", interfaceName)
	})
	if err := runSystemCommand("resolvectl", "domain", interfaceName, "~."); err != nil {
		revertErr := runSystemCommand("resolvectl", "revert", interfaceName)
		return errors.Join(err, revertErr)
	}
	return nil
}

func replaceResolvConf(data []byte, mode os.FileMode) error {
	info, err := os.Stat("/etc/resolv.conf")
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("/etc/resolv.conf is not a regular file")
	}
	file, err := os.OpenFile("/etc/resolv.conf", os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	writeErr := writeAll(file, data)
	closeErr := file.Close()
	return errors.Join(writeErr, closeErr)
}

func configureResolvConfDNS(cleanup *tunCleanup) error {
	original, err := os.ReadFile("/etc/resolv.conf")
	if err != nil {
		return fmt.Errorf("back up /etc/resolv.conf: %w", err)
	}
	info, err := os.Stat("/etc/resolv.conf")
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("/etc/resolv.conf is not a regular file")
	}
	if err := replaceResolvConf([]byte("nameserver 1.1.1.1\nnameserver 1.0.0.1\n"), info.Mode()); err != nil {
		restoreErr := replaceResolvConf(original, info.Mode())
		return errors.Join(fmt.Errorf("configure /etc/resolv.conf: %w", err), restoreErr)
	}
	cleanup.add(func() error {
		if err := replaceResolvConf(original, info.Mode()); err != nil {
			return fmt.Errorf("restore /etc/resolv.conf: %w", err)
		}
		return nil
	})
	return nil
}

func configureTunSystem(interfaceName string, cfg tunConfig) (*tunCleanup, error) {
	cleanup := &tunCleanup{}
	physical, err := physicalDefaultRouteLinux()
	if err != nil {
		return nil, err
	}
	if err := runSystemCommand("ip", "-4", "addr", "add", "198.18.0.1/15", "dev", interfaceName); err != nil {
		return nil, fmt.Errorf("configure TUN IPv4 address: %w", err)
	}
	if err := runSystemCommand("ip", "link", "set", "dev", interfaceName, "mtu", "1500", "up"); err != nil {
		return nil, fmt.Errorf("bring TUN interface up: %w", err)
	}

	for _, nodeIP := range cfg.ServerIPs {
		if err := runSystemCommand("ip", linuxHostRouteArgs("add", nodeIP, physical)...); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add proxy server bypass route %s: %w", nodeIP, err))
		}
		ip := nodeIP
		cleanup.add(func() error {
			return runSystemCommand("ip", linuxHostRouteArgs("del", ip, physical)...)
		})
	}
	for _, prefix := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		if err := runSystemCommand("ip", "-4", "route", "add", prefix, "dev", interfaceName); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add TUN route %s: %w", prefix, err))
		}
		routePrefix := prefix
		cleanup.add(func() error {
			return runSystemCommand("ip", "-4", "route", "del", routePrefix, "dev", interfaceName)
		})
	}

	if _, err := exec.LookPath("resolvectl"); err == nil {
		if err := configureResolvectlDNS(interfaceName, cleanup); err == nil {
			return cleanup, nil
		}
	}
	// resolvectl 不可用或配置失败时回退；原始字节和权限会准确恢复。
	if err := configureResolvConfDNS(cleanup); err != nil {
		return nil, cleanup.rollback(err)
	}
	return cleanup, nil
}
