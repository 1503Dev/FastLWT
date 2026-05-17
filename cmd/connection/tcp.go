package connection

import (
	"FastLWT/cmd/logger"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"
)

type TunnelMessage struct {
	Protocol   string `json:"p"`
	PortRemote int    `json:"pr"`
	ClientID   string `json:"cid,omitempty"`
	Data       []byte `json:"d"`
}

func HandleTCPForward(serverAddr string, portRemote, portLocal int, localIP, tuneName string) {
	var tunnel net.Conn
	var encoder *json.Encoder
	var decoder *json.Decoder
	var writeMu sync.Mutex
	var localConns sync.Map

	connectTunnel := func() bool {
		var err error
		tunnel, err = net.Dial("tcp", serverAddr)
		if err != nil {
			time.Sleep(3 * time.Second)
			return false
		}
		encoder = json.NewEncoder(tunnel)
		decoder = json.NewDecoder(tunnel)
		logger.LogFormatWithTune(tuneName, "V", "client.connected")

		msg := TunnelMessage{
			Protocol:   "tcp",
			PortRemote: portRemote,
		}
		writeMu.Lock()
		err = encoder.Encode(msg)
		if err != nil {
			logger.E("tcp.encode.failed", err)
			return false
		}
		writeMu.Unlock()
		return true
	}

	for !connectTunnel() {
	}

	go func() {
		for {
			var msg TunnelMessage
			if err := decoder.Decode(&msg); err != nil {
				localConns.Range(func(key, value interface{}) bool {
					err := value.(net.Conn).Close()
					if err != nil {
						logger.E("tcp.close.failed", err)
						return false
					}
					return true
				})
				for !connectTunnel() {
				}
				continue
			}

			key := msg.ClientID
			if key == "" {
				continue
			}

			val, exists := localConns.Load(key)
			var localConn net.Conn
			var err error

			if !exists {
				targetAddr := fmt.Sprintf("%s:%d", localIP, portLocal)
				localConn, err = net.Dial("tcp", targetAddr)
				if err != nil {
					logger.LogFormatWithTune(tuneName, "E", "target.connect.failed", targetAddr, err)
					continue
				}
				localConns.Store(key, localConn)

				go func(lc net.Conn, cid string) {
					defer func() {
						err := lc.Close()
						if err != nil {
							logger.E("tcp.close.failed", err)
							return
						}
						localConns.Delete(cid)
					}()
					buf := make([]byte, 32*1024)
					for {
						n, err := lc.Read(buf)
						if n > 0 {
							resp := TunnelMessage{
								Protocol:   "tcp",
								PortRemote: portRemote,
								ClientID:   cid,
								Data:       buf[:n],
							}
							writeMu.Lock()
							errEnc := encoder.Encode(resp)
							writeMu.Unlock()
							if errEnc != nil {
								return
							}
						}
						if err != nil {
							return
						}
					}
				}(localConn, key)
			} else {
				localConn = val.(net.Conn)
			}

			if localConn != nil && len(msg.Data) > 0 {
				_, err := localConn.Write(msg.Data)
				if err != nil {
					logger.E("tcp.write.failed", err)
					return
				}
			}
		}
	}()

	localFullAddr := fmt.Sprintf("%s:%d", localIP, portLocal)
	logger.LogFormatWithTune(tuneName, "I", "tcp.forward.start", localFullAddr, portRemote)
	select {}
}
