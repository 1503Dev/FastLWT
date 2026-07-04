package main

import (
	"FastLWT/cmd/client"
	"FastLWT/cmd/config"
	"FastLWT/cmd/console"
	"FastLWT/cmd/i18n"
	"FastLWT/cmd/logger"
	"FastLWT/cmd/server"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	user32           = syscall.NewLazyDLL("user32.dll")
	getConsoleWindow = kernel32.NewProc("GetConsoleWindow")
	showWindow       = user32.NewProc("ShowWindow")
)

func hideConsole() {
	hwnd, _, _ := getConsoleWindow.Call()
	if hwnd != 0 {
		showWindow.Call(hwnd, 0)
	}
}

func main() {
	for _, arg := range os.Args {
		if arg == "--hide" {
			hideConsole()
			break
		}
	}

	items, err := config.ParseConfig()
	if err != nil {
		i18n.Init("")
		logger.E("config.parse.failed", err)
		return
	}

	var wg sync.WaitGroup
	var serverReadyChans []chan struct{}

	for _, item := range items {
		t := strings.ToLower(item.Type)
		if t == "server" {
			wg.Add(1)
			ready := make(chan struct{})
			serverReadyChans = append(serverReadyChans, ready)
			go func(cfg config.ConfigItem, r chan struct{}) {
				defer wg.Done()
				server.RunServer(cfg, r)
			}(item, ready)
		}
	}

	for _, r := range serverReadyChans {
		<-r
	}

	for _, item := range items {
		t := strings.ToLower(item.Type)
		if t == "server" {
			addr := item.Address
			if addr == "" {
				addr = "0.0.0.0"
			}
			port := item.Port
			if port == 0 {
				port = item.PortLocal
			}
			console.AddServer(console.ServerInfo{
				Name: item.Name,
				Addr: net.JoinHostPort(addr, strconv.Itoa(port)),
			})
		}
	}

	for _, item := range items {
		t := strings.ToLower(item.Type)
		if t == "" {
			t = "client"
		}

		if t == "client" {
			wg.Add(1)
			go func(cfg config.ConfigItem) {
				defer wg.Done()
				client.RunClient(cfg)
			}(item)
		}
	}

	for _, item := range items {
		t := strings.ToLower(item.Type)
		if t == "" {
			t = "client"
		}
		if t == "client" {
			proto := item.Protocol
			if proto == "" {
				proto = "tcp"
			}
			remote := item.Remote
			if remote == 0 {
				remote = item.PortRemote
			}
			if remote == 0 {
				remote = 3005
			}
			source := item.Source
			if source == "" {
				source = net.JoinHostPort(item.LocalIP, strconv.Itoa(item.PortLocal))
			}
			console.AddClient(console.ClientInfo{
				Name:     item.Name,
				Protocol: proto,
				Source:   source,
				Remote:   remote,
			})
		}
	}

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)

	go func() {
		for s := range sigCh {
			if s == syscall.SIGTERM {
				console.Stop()
				os.Exit(0)
			}
			logger.LogFormatCmd("D", "console.exit.help")
		}
	}()

	console.Start()

	wg.Wait()
}
