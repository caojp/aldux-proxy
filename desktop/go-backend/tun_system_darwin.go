//go:build darwin

package main

import (
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strings"
)

const tunSupported = true

func defaultTunInterfaceName() string { return "utun" }

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

func appleScriptQuote(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
}

func newElevatedTunHelperCommand(executable string, args []string) (*exec.Cmd, error) {
	if executable == "" {
		return nil, errors.New("empty TUN helper executable")
	}
	words := make([]string, 0, len(args)+1)
	words = append(words, shellQuote(executable))
	for _, arg := range args {
		words = append(words, shellQuote(arg))
	}
	script := "do shell script " + appleScriptQuote(strings.Join(words, " ")) + " with administrator privileges"
	cmd := exec.Command("osascript", "-e", script)
	cmd.Env = tunHelperEnvironment()
	return cmd, nil
}

type darwinDefaultRoute struct {
	gateway       string
	interfaceName string
}

func physicalDefaultRouteDarwin() (darwinDefaultRoute, error) {
	output, err := systemCommandOutput("route", "-n", "get", "default")
	if err != nil {
		return darwinDefaultRoute{}, err
	}
	var route darwinDefaultRoute
	for _, line := range strings.Split(output, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "gateway":
			route.gateway = strings.TrimSpace(value)
		case "interface":
			route.interfaceName = strings.TrimSpace(value)
		}
	}
	gateway, parseErr := netip.ParseAddr(route.gateway)
	if parseErr != nil || !gateway.Is4() || route.interfaceName == "" {
		return darwinDefaultRoute{}, errors.New("macOS physical IPv4 default route was not found")
	}
	route.gateway = gateway.String()
	return route, nil
}

// defaultNetworkServiceDarwin 将物理默认路由接口映射到对应网络服务。
func defaultNetworkServiceDarwin(deviceName string) (string, error) {
	output, err := systemCommandOutput("networksetup", "-listnetworkserviceorder")
	if err != nil {
		return "", err
	}
	service := ""
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "(") && !strings.HasPrefix(trimmed, "(Hardware Port:") {
			if end := strings.Index(trimmed, ") "); end >= 0 {
				service = strings.TrimSpace(trimmed[end+2:])
			}
			continue
		}
		if !strings.HasPrefix(trimmed, "(Hardware Port:") || !strings.Contains(trimmed, "Device: ") {
			continue
		}
		_, after, _ := strings.Cut(trimmed, "Device: ")
		device := strings.TrimSuffix(strings.TrimSpace(after), ")")
		if device == deviceName && service != "" {
			return service, nil
		}
	}
	return "", fmt.Errorf("macOS default network service for %s was not found", deviceName)
}

func currentNetworkServiceDNS(service string) ([]string, error) {
	output, err := systemCommandOutput("networksetup", "-getdnsservers", service)
	if err != nil {
		return nil, err
	}
	var servers []string
	for _, line := range strings.Split(output, "\n") {
		value := strings.TrimSpace(line)
		ip, err := netip.ParseAddr(value)
		if err == nil {
			servers = append(servers, ip.String())
		}
	}
	// “There aren't any DNS Servers set ...” 表示 DHCP/自动 DNS，恢复时用 Empty。
	return servers, nil
}

func restoreNetworkServiceDNS(service string, servers []string) error {
	args := []string{"-setdnsservers", service}
	if len(servers) == 0 {
		args = append(args, "Empty")
	} else {
		args = append(args, servers...)
	}
	return runSystemCommand("networksetup", args...)
}

func configureTunSystem(interfaceName string, cfg tunConfig) (*tunCleanup, error) {
	cleanup := &tunCleanup{}
	physical, err := physicalDefaultRouteDarwin()
	if err != nil {
		return nil, err
	}
	service, err := defaultNetworkServiceDarwin(physical.interfaceName)
	if err != nil {
		return nil, err
	}
	originalDNS, err := currentNetworkServiceDNS(service)
	if err != nil {
		return nil, err
	}

	if err := runSystemCommand("ifconfig", interfaceName, "inet", "198.18.0.1", "198.18.0.1",
		"netmask", "255.254.0.0", "up"); err != nil {
		return nil, fmt.Errorf("configure TUN point-to-point IPv4 address: %w", err)
	}

	for _, nodeIP := range cfg.ServerIPs {
		if err := runSystemCommand("route", "-n", "add", "-host", nodeIP, physical.gateway,
			"-ifscope", physical.interfaceName); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add proxy server bypass route %s: %w", nodeIP, err))
		}
		ip := nodeIP
		cleanup.add(func() error {
			return runSystemCommand("route", "-n", "delete", "-host", ip, physical.gateway,
				"-ifscope", physical.interfaceName)
		})
	}
	for _, prefix := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		if err := runSystemCommand("route", "-n", "add", "-net", prefix, "-interface", interfaceName); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add TUN route %s: %w", prefix, err))
		}
		routePrefix := prefix
		cleanup.add(func() error {
			return runSystemCommand("route", "-n", "delete", "-net", routePrefix, "-interface", interfaceName)
		})
	}

	if err := runSystemCommand("networksetup", "-setdnsservers", service, "1.1.1.1", "1.0.0.1"); err != nil {
		restoreErr := restoreNetworkServiceDNS(service, originalDNS)
		return nil, cleanup.rollback(errors.Join(fmt.Errorf("set default network service DNS: %w", err), restoreErr))
	}
	cleanup.add(func() error {
		if err := restoreNetworkServiceDNS(service, originalDNS); err != nil {
			return fmt.Errorf("restore default network service DNS: %w", err)
		}
		return nil
	})
	return cleanup, nil
}
