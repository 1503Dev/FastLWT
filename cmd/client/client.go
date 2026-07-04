package client

import (
	"FastLWT/cmd/config"
	connection2 "FastLWT/cmd/connection"
	"net"
	"strconv"
	"strings"
	"sync"
)

func RunClient(cfg config.ConfigItem) {
	proto := strings.ToLower(cfg.Protocol)
	if proto == "" {
		proto = "tcp"
	}

	remotePort := cfg.Remote
	if remotePort == 0 {
		remotePort = cfg.PortRemote
	}
	if remotePort == 0 {
		remotePort = 3005
	}

	localIP := cfg.LocalIP
	localPort := cfg.PortLocal

	if cfg.Source != "" {
		host, portStr, err := net.SplitHostPort(cfg.Source)
		if err == nil {
			localIP = host
			localPort, _ = strconv.Atoi(portStr)
		}
	}

	if localIP == "" {
		localIP = "127.0.0.1"
	}
	if localPort == 0 {
		localPort = 80
	}

	protocols := strings.Split(proto, "/")
	var wg sync.WaitGroup

	for _, p := range protocols {
		p = strings.TrimSpace(p)
		if p == "tcp" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				connection2.HandleTCPForward(cfg.ServerAddress, remotePort, localPort, localIP, cfg.Name, cfg.HTTPHeaders)
			}()
		} else if p == "udp" {
			wg.Add(1)
			go func() {
				defer wg.Done()
				connection2.HandleUDPForward(cfg.ServerAddress, remotePort, localPort, localIP, cfg.Name, cfg.HTTPHeaders)
			}()
		}
	}
	wg.Wait()
}
