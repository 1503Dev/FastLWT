package connection

import (
	"FastLWT/cmd/logger"
	"FastLWT/cmd/protocol"
	"FastLWT/cmd/server"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

func HandleUDPForward(serverAddr string, portRemote, portLocal int, localIP, tuneName string, httpHeaders map[string]string) {
	var tunnel net.Conn
	var encoder *json.Encoder
	var decoder *json.Decoder
	var writeMu sync.Mutex
	var localConns sync.Map
	var retries int
	var lastDisconnect time.Time

	connectTunnel := func() bool {
		var err error
		tunnel, err = net.DialTimeout("tcp", serverAddr, 15*time.Second)
		if err != nil {
			delay := 5
			switch retries {
			case 0:
				delay = 5
			case 1:
				delay = 10
			case 2:
				delay = 20
			default:
				delay = 30
			}
			retries++
			logger.LogFormatWithTune("client", tuneName, "E", "client.router.connect.failed", serverAddr, err, strconv.Itoa(delay))
			time.Sleep(time.Duration(delay) * time.Second)
			return false
		}
		if tcpConn, ok := tunnel.(*net.TCPConn); ok {
			tcpConn.SetKeepAlive(true)
			tcpConn.SetKeepAlivePeriod(10 * time.Second)
		}
		encoder = json.NewEncoder(tunnel)
		decoder = json.NewDecoder(tunnel)

		msg := protocol.Message{
			Protocol:   "udp",
			PortRemote: portRemote,
		}
		writeMu.Lock()
		err = encoder.Encode(msg)
		if err != nil {
			logger.LogFormatWithTune("client", tuneName, "E", "udp.tunnel.failed", serverAddr, err)
			writeMu.Unlock()
			return false
		}
		writeMu.Unlock()

		tunnel.SetReadDeadline(time.Now().Add(5 * time.Second))
		var ackMsg protocol.Message
		if err := decoder.Decode(&ackMsg); err != nil || ackMsg.Protocol != "ack" || ackMsg.PortRemote != portRemote {
			tunnel.Close()
			delay := 5
			switch retries {
			case 0:
				delay = 5
			case 1:
				delay = 10
			case 2:
				delay = 20
			default:
				delay = 30
			}
			retries++
			if err == nil {
				err = fmt.Errorf("invalid server response")
			}
			logger.LogFormatWithTune("client", tuneName, "E", "client.router.connect.failed", serverAddr, err, strconv.Itoa(delay))
			time.Sleep(time.Duration(delay) * time.Second)
			return false
		}
		tunnel.SetReadDeadline(time.Time{})
		retries = 0
		return true
	}

	for !connectTunnel() {
	}
	logger.LogFormatWithTune("client", tuneName, "V", "client.connected")

	go func() {
		for {
			var msg protocol.Message
			if err := decoder.Decode(&msg); err != nil {
				localConns.Range(func(key, value interface{}) bool {
					if err := value.(net.Conn).Close(); err != nil {
						if !strings.Contains(err.Error(), "use of closed network connection") {
							logger.E("udp.close.failed", err)
						}
					}
					return true
				})
				if time.Since(lastDisconnect) > 5*time.Second {
					logger.LogFormatWithTune("client", tuneName, "E", "client.disconnected")
				}
				reconnectStart := time.Now()
				for !connectTunnel() {
				}
				lastDisconnect = time.Now()
				logger.LogFormatWithTune("client", tuneName, "V", "client.reconnected", int(time.Since(reconnectStart).Seconds()))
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
				targetAddr := net.JoinHostPort(localIP, strconv.Itoa(portLocal))
				localConn, err = net.Dial("udp", targetAddr)
				if err != nil {
					logger.LogFormatWithTune("client", tuneName, "W", "client.target.connect.failed", msg.ClientID, targetAddr, err)
					continue
				}
				localConns.Store(key, localConn)
				server.StoreActiveConn(fmt.Sprintf("c:udp:%s:%s", tuneName, msg.ClientID), server.ActiveConn{
					Type: "client", Protocol: "udp", Src: msg.ClientID, Dst: targetAddr, Name: tuneName,
				})

				go func(lc net.Conn, cid string, addr string) {
					var logged bool
					defer func() {
						lc.Close()
						localConns.Delete(cid)
						server.DeleteActiveConn(fmt.Sprintf("c:udp:%s:%s", tuneName, cid))
					}()
					buf := make([]byte, 65535)
					for {
						n, err := lc.Read(buf)
						if n > 0 {
							if !logged {
								logged = true
								logger.LogFormatWithTune("client", tuneName, "D", "client.target.connect.success", cid, addr)
							}
							resp := protocol.Message{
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
						if err != nil {
							return
						}
					}
				}(localConn, key, targetAddr)
			} else {
				localConn = val.(net.Conn)
			}

			if localConn != nil && len(msg.Data) > 0 {
				if _, err := localConn.Write(msg.Data); err != nil {
					logger.E("udp.write.failed", err)
					return
				}
			}
		}
	}()

	logger.LogFormatWithTune("client", tuneName, "I", "udp.forward.start", net.JoinHostPort(localIP, strconv.Itoa(portLocal)), strconv.Itoa(portRemote))
	select {}
}
