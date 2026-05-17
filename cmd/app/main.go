package main

import (
	"FastLWT/cmd/client"
	"FastLWT/cmd/config"
	"FastLWT/cmd/i18n"
	"FastLWT/cmd/logger"
	"FastLWT/cmd/server"
	"os"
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
		if arg == "--hide" || arg == "-h" {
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

	wg.Wait()
}
