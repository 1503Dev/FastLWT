package config

import (
	"FastLWT/cmd/i18n"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yosuke-furukawa/json5/encoding/json5"
)

type HTTPOption struct {
	HeaderOverride map[string]string `json:"header_override"`
}

type Option struct {
	HTTP *HTTPOption `json:"http"`
}

type ConfigItem struct {
	Type          string  `json:"type"`
	Port          int     `json:"port"`
	Address       string  `json:"address"`
	ServerAddress string  `json:"server_address"`
	Server        string  `json:"server"`
	Protocol      string  `json:"protocol"`
	Language      string  `json:"language"`
	Source        string  `json:"source"`
	Remote        int     `json:"remote"`
	Name          string  `json:"name"`
	Option        *Option `json:"option"`

	LocalIP     string
	PortLocal   int
	PortRemote  int
	HTTPHeaders map[string]string
}

func ParseConfig() ([]ConfigItem, error) {
	var configPath string
	flag.StringVar(&configPath, "config", "", "")
	flag.StringVar(&configPath, "c", "", "")
	flag.Parse()

	if configPath == "" {
		if _, err := os.Stat("./flwt.json5"); err == nil {
			configPath = "./flwt.json5"
		} else if _, err := os.Stat("./flwt.json"); err == nil {
			configPath = "./flwt.json"
		} else {
			configPath = "./flwt.json5"
		}
	}

	ext := filepath.Ext(configPath)
	if ext != ".json" && ext != ".json5" {
		if _, err := os.Stat(configPath + ".json5"); err == nil {
			configPath += ".json5"
		} else if _, err := os.Stat(configPath + ".json"); err == nil {
			configPath += ".json"
		}
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read config failed: %v", err)
	}

	var rawItems []ConfigItem
	if err := json5.Unmarshal(data, &rawItems); err != nil {
		if errJson := json.Unmarshal(data, &rawItems); errJson != nil {
			return nil, fmt.Errorf("parse config failed: %v", errJson)
		}
	}

	var globalServerAddr string
	var settingsLang string
	var globalOption *Option
	for _, item := range rawItems {
		if strings.ToLower(item.Type) == "settings" {
			settingsLang = item.Language
			globalServerAddr = item.ServerAddress
			if globalServerAddr == "" {
				globalServerAddr = item.Server
			}
			if item.Option != nil {
				globalOption = item.Option
			}
		}
	}

	i18n.Init(settingsLang)

	var items []ConfigItem
	for i := range rawItems {
		t := strings.ToLower(rawItems[i].Type)
		if t == "settings" {
			continue
		}
		if t == "" {
			t = "client"
			rawItems[i].Type = "client"
		}

		if t == "server" {
			if host, portStr, err := net.SplitHostPort(rawItems[i].Address); err == nil {
				rawItems[i].Address = host
				if p, err := strconv.Atoi(portStr); err == nil {
					rawItems[i].Port = p
				}
			}
		}

		if t == "client" {
			srvAddr := rawItems[i].ServerAddress
			if srvAddr == "" {
				srvAddr = rawItems[i].Server
			}
			if srvAddr == "" {
				srvAddr = globalServerAddr
			}
			if srvAddr == "" {
				return nil, errors.New(i18n.T("client.server.required"))
			}
			rawItems[i].ServerAddress = srvAddr

			headers := make(map[string]string)
			if globalOption != nil && globalOption.HTTP != nil {
				for k, v := range globalOption.HTTP.HeaderOverride {
					headers[k] = v
				}
			}
			if rawItems[i].Option != nil && rawItems[i].Option.HTTP != nil {
				for k, v := range rawItems[i].Option.HTTP.HeaderOverride {
					headers[k] = v
				}
			}
			rawItems[i].HTTPHeaders = headers
		}

		if rawItems[i].Address == "" {
			rawItems[i].Address = "0.0.0.0"
		}

		if rawItems[i].Source != "" {
			host, portStr, err := net.SplitHostPort(rawItems[i].Source)
			if err == nil {
				rawItems[i].LocalIP = host
				if p, err := strconv.Atoi(portStr); err == nil {
					rawItems[i].PortLocal = p
				}
			} else {
				if p, err := strconv.Atoi(rawItems[i].Source); err == nil {
					rawItems[i].PortLocal = p
				}
			}
		}
		if rawItems[i].LocalIP == "" {
			rawItems[i].LocalIP = "127.0.0.1"
		}

		rawItems[i].PortRemote = rawItems[i].Remote
		if rawItems[i].PortRemote == 0 {
			rawItems[i].PortRemote = rawItems[i].PortLocal
		}

		items = append(items, rawItems[i])
	}

	return items, nil
}
