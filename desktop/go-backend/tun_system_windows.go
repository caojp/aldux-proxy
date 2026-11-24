//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"strconv"
	"strings"
)

const tunSupported = true

func defaultTunInterfaceName() string { return "AlduxTun" }

func newElevatedTunHelperCommand(executable string, args []string) (*exec.Cmd, error) {
	if executable == "" {
		return nil, errors.New("empty TUN helper executable")
	}
	// 参数先编码，PowerShell 只解码固定格式参数，避免路径或参数形成脚本注入。
	encodedArgs := base64.StdEncoding.EncodeToString([]byte(strings.Join(args, " ")))
	script := `$argumentLine=[Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($env:ALDUX_TUN_HELPER_ARGS)); ` +
		`$p=Start-Process -FilePath $env:ALDUX_TUN_HELPER_EXE -ArgumentList $argumentLine -Verb RunAs -WindowStyle Hidden -Wait -PassThru; ` +
		`if ($p -eq $null) { exit 1 } else { exit $p.ExitCode }`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(tunHelperEnvironment(),
		"ALDUX_TUN_HELPER_EXE="+executable,
		"ALDUX_TUN_HELPER_ARGS="+encodedArgs,
	)
	return cmd, nil
}

type windowsDefaultRoute struct {
	NextHop        string `json:"NextHop"`
	InterfaceIndex uint32 `json:"InterfaceIndex"`
}

func physicalDefaultRouteWindows() (gateway string, interfaceIndex uint32, err error) {
	const script = `Get-NetRoute -AddressFamily IPv4 -DestinationPrefix '0.0.0.0/0' | ` +
		`Sort-Object RouteMetric,InterfaceMetric | Select-Object -First 1 -Property NextHop,InterfaceIndex | ConvertTo-Json -Compress`
	output, err := systemCommandOutput("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	if err != nil {
		return "", 0, err
	}
	var route windowsDefaultRoute
	if err := json.Unmarshal([]byte(strings.TrimSpace(output)), &route); err != nil {
		return "", 0, fmt.Errorf("parse Windows default route: %w", err)
	}
	gatewayIP, parseErr := netip.ParseAddr(route.NextHop)
	if parseErr != nil || !gatewayIP.Is4() || route.InterfaceIndex == 0 {
		return "", 0, errors.New("Windows physical IPv4 default route was not found")
	}
	return gatewayIP.String(), route.InterfaceIndex, nil
}

// ensureSystemRoute 保证目标路由存在并指向本次期望的接口与网关。
//
// 上次 TUN 会话异常退出可能留下同名 /32 或 /1 路由，此时 add 会报“对象已存在”；
// 直接改成 set 覆盖，既避免依赖本地化错误文案，也能把残留路由纠正到本次网关。
func ensureSystemRoute(prefix, interfaceName, nextHop string) error {
	addArgs := []string{"interface", "ipv4", "add", "route",
		prefix, "interface=" + interfaceName, "nexthop=" + nextHop, "metric=1", "store=active"}
	addErr := runSystemCommand("netsh", addArgs...)
	if addErr == nil {
		return nil
	}
	setArgs := []string{"interface", "ipv4", "set", "route",
		prefix, "interface=" + interfaceName, "nexthop=" + nextHop, "metric=1", "store=active"}
	if setErr := runSystemCommand("netsh", setArgs...); setErr == nil {
		return nil
	}
	return addErr
}

func configureTunSystem(interfaceName string, cfg tunConfig) (*tunCleanup, error) {
	cleanup := &tunCleanup{}
	gateway, physicalIndex, err := physicalDefaultRouteWindows()
	if err != nil {
		return nil, err
	}
	physicalInterface := strconv.FormatUint(uint64(physicalIndex), 10)

	if err := runSystemCommand("netsh", "interface", "ipv4", "set", "address",
		"name="+interfaceName, "source=static", "address=198.18.0.1", "mask=255.254.0.0",
		"gateway=none", "store=active"); err != nil {
		return nil, fmt.Errorf("configure TUN IPv4 address: %w", err)
	}

	for _, nodeIP := range cfg.ServerIPs {
		if err := ensureSystemRoute(nodeIP+"/32", physicalInterface, gateway); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add proxy server bypass route %s: %w", nodeIP, err))
		}
		ip := nodeIP
		cleanup.add(func() error {
			return runSystemCommand("netsh", "interface", "ipv4", "delete", "route",
				ip+"/32", "interface="+physicalInterface, "nexthop="+gateway, "store=active")
		})
	}

	for _, prefix := range []string{"0.0.0.0/1", "128.0.0.0/1"} {
		if err := ensureSystemRoute(prefix, interfaceName, "198.18.0.1"); err != nil {
			return nil, cleanup.rollback(fmt.Errorf("add TUN route %s: %w", prefix, err))
		}
		routePrefix := prefix
		cleanup.add(func() error {
			return runSystemCommand("netsh", "interface", "ipv4", "delete", "route",
				routePrefix, "interface="+interfaceName, "nexthop=198.18.0.1", "store=active")
		})
	}

	// DNS 不能使用 store=active：netsh 会返回成功但不写入活动适配器，
	// 系统随后继续使用物理网卡 DNS，可能解析到污染地址。
	if err := runSystemCommand("netsh", "interface", "ipv4", "set", "dnsservers",
		"name="+interfaceName, "source=static", "address=1.1.1.1", "register=none", "validate=no"); err != nil {
		return nil, cleanup.rollback(fmt.Errorf("set TUN primary DNS: %w", err))
	}
	cleanup.add(func() error {
		// 只清理本次创建、随 TUN 一起删除的接口，不触碰物理接口 DNS。
		return runSystemCommand("netsh", "interface", "ipv4", "delete", "dnsservers",
			"name="+interfaceName, "address=all", "validate=no")
	})
	if err := runSystemCommand("netsh", "interface", "ipv4", "add", "dnsservers",
		"name="+interfaceName, "address=1.0.0.1", "index=2", "validate=no"); err != nil {
		// 次要 DNS 只是兜底：适配器残留同名条目时 add 会报“对象已存在”，不应阻断 TUN 建立。
		writeTunHelperLog("skip TUN secondary DNS: %v", err)
	}
	return cleanup, nil
}
