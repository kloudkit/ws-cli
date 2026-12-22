package net

import (
	"errors"
	"net"

	"github.com/kloudkit/ws-cli/internals/procfs"
)

func GetNodeIP() (string, error) {
	gateway := ""
	err := procfs.Scan(procfs.Path("net", "route"), 1, func(fields []string) {
		if gateway == "" && len(fields) >= 3 && fields[1] == "00000000" {
			gateway, _ = procfs.Host(fields[2])
		}
	})
	if err == nil && gateway == "" {
		err = errors.New("default gateway not found")
	}

	return gateway, err
}

func GetInternalIP() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}

	for _, addr := range addrs {
		if ipnet, ok := addr.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			return ipnet.IP.To4().String(), nil
		}
	}

	return "", errors.New("internal IP not found")
}
