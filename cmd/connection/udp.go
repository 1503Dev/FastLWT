package connection

import (
	"FastLWT/cmd/logger"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"
)

func HandleUDPForward(serverAddr string, portRemote, portLocal int, localIP, tuneName string) {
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
			Protocol:   "udp",
			PortRemote: portRemote,
		}
		writeMu.Lock()
		err = encoder.Encode(msg)
		if err != nil {
			logger.E("udp.encode.failed", err)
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
						logger.E("udp.close.failed", err)
						return false
					}
					return true
				})
				for !connectTunnel() {
				}
				continue
			}

			key := msg.ClientID
			val, exists := localConns.Load(key)
			var localConn net.Conn
			var err error

			if !exists {
				targetAddr := fmt.Sprintf("%s:%d", localIP, portLocal)
				localConn, err = net.Dial("udp", targetAddr)
				if err != nil {
					logger.LogFormatWithTune(tuneName, "E", "target.connect.failed", targetAddr, err)
					continue
				}
				localConns.Store(key, localConn)

				go func(lc net.Conn, cid string) {
					defer func() {
						err := lc.Close()
						if err != nil {
							logger.E("udp.close.failed", err)
							return
						}
						localConns.Delete(cid)
					}()
					buf := make([]byte, 65535)
					for {
						n, err := lc.Read(buf)
						if err != nil {
							return
						}
						resp := TunnelMessage{
							Protocol:   "udp",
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
				}(localConn, key)
			} else {
				localConn = val.(net.Conn)
			}

			if localConn != nil && len(msg.Data) > 0 {
				_, err := localConn.Write(msg.Data)
				if err != nil {
					logger.E("udp.write.failed", err)
					return
				}
			}
		}
	}()

	logger.LogFormatWithTune(tuneName, "I", "udp.forward.start", fmt.Sprintf("%d", portLocal))
	select {}
}
