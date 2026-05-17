package server

import (
	"FastLWT/cmd/config"
	"FastLWT/cmd/logger"
	"encoding/json"
	"fmt"
	"net"
	"sync"
)

type TunnelMessage struct {
	Protocol   string `json:"p"`
	PortRemote int    `json:"pr"`
	ClientID   string `json:"cid,omitempty"`
	Data       []byte `json:"d"`
}

type TunnelSession struct {
	Encoder *json.Encoder
	Mu      *sync.Mutex
}

var (
	activeTunnels = make(map[int]TunnelSession)
	tunnelsMu     sync.Mutex
	tcpListeners  = make(map[int]net.Listener)
	udpListeners  = make(map[int]*net.UDPConn)
)

func RunServer(cfg config.ConfigItem, ready chan struct{}) {
	addr := cfg.Address
	if addr == "" {
		addr = "0.0.0.0"
	}

	listenAddr := fmt.Sprintf("%s:%d", addr, cfg.Port)
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		close(ready)
		logger.LogFormatWithTune(cfg.Name, "E", "server.listen.failed", fmt.Sprintf("%d", cfg.Port), err)
		return
	}
	defer listener.Close()
	logger.LogFormatWithTune(cfg.Name, "I", "server.listen.success", fmt.Sprintf("%d", cfg.Port))

	close(ready)

	for {
		conn, err := listener.Accept()
		if err != nil {
			continue
		}
		logger.LogFormatWithTune(cfg.Name, "V", "server.client.connected")
		go handleServerTunnel(conn, cfg.LocalIP, cfg.Name)
	}
}

func handleServerTunnel(tunnel net.Conn, localIP string, tuneName string) {
	var assignedPorts []int
	var writeMu sync.Mutex
	encoder := json.NewEncoder(tunnel)
	decoder := json.NewDecoder(tunnel)

	var connections sync.Map

	defer func() {
		tunnel.Close()
		tunnelsMu.Lock()
		for _, p := range assignedPorts {
			if session, ok := activeTunnels[p]; ok && session.Encoder == encoder {
				delete(activeTunnels, p)
			}
			if l, ok := tcpListeners[p]; ok {
				l.Close()
				delete(tcpListeners, p)
			}
			if l, ok := udpListeners[p]; ok {
				l.Close()
				delete(udpListeners, p)
			}
		}
		tunnelsMu.Unlock()
		logger.LogFormatWithTune(tuneName, "V", "server.client.disconnected")
	}()

	go func() {
		for {
			var msg TunnelMessage
			if err := decoder.Decode(&msg); err != nil {
				return
			}

			remotePort := msg.PortRemote
			if remotePort == 0 {
				continue
			}

			tunnelsMu.Lock()
			if _, ok := activeTunnels[remotePort]; !ok {
				activeTunnels[remotePort] = TunnelSession{Encoder: encoder, Mu: &writeMu}
				assignedPorts = append(assignedPorts, remotePort)

				if msg.Protocol == "tcp" {
					go startRemoteTCPListener(remotePort, tuneName, &connections)
				} else if msg.Protocol == "udp" {
					go startRemoteUDPListener(remotePort, tuneName, &connections)
				}
			}
			tunnelsMu.Unlock()

			key := fmt.Sprintf("%s-%d", msg.ClientID, remotePort)
			if msg.Protocol == "tcp" {
				if val, ok := connections.Load(key); ok {
					if conn, ok := val.(net.Conn); ok {
						conn.Write(msg.Data)
					}
				}
			} else if msg.Protocol == "udp" {
				if val, ok := connections.Load(key); ok {
					if uconn, ok := val.(*net.UDPConn); ok {
						addr, err := net.ResolveUDPAddr("udp", msg.ClientID)
						if err == nil {
							uconn.WriteToUDP(msg.Data, addr)
						}
					}
				}
			}
		}
	}()

	buf := make([]byte, 32*1024)
	for {
		_, err := tunnel.Read(buf)
		if err != nil {
			break
		}
	}
}

func startRemoteTCPListener(port int, tuneName string, connections *sync.Map) {
	addr := fmt.Sprintf("0.0.0.0:%d", port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return
	}

	tunnelsMu.Lock()
	tcpListeners[port] = listener
	tunnelsMu.Unlock()

	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		cid := conn.RemoteAddr().String()
		key := fmt.Sprintf("%s-%d", cid, port)
		connections.Store(key, conn)

		go func(c net.Conn, k string, p int, id string) {
			defer func() {
				c.Close()
				connections.Delete(k)
			}()

			buf := make([]byte, 32*1024)
			for {
				n, err := c.Read(buf)
				if n > 0 {
					tunnelsMu.Lock()
					session, ok := activeTunnels[p]
					tunnelsMu.Unlock()
					if !ok {
						return
					}

					msg := TunnelMessage{
						Protocol:   "tcp",
						PortRemote: p,
						ClientID:   id,
						Data:       buf[:n],
					}
					session.Mu.Lock()
					errEnc := session.Encoder.Encode(msg)
					session.Mu.Unlock()
					if errEnc != nil {
						return
					}
				}
				if err != nil {
					return
				}
			}
		}(conn, key, port, cid)
	}
}

func startRemoteUDPListener(port int, tuneName string, connections *sync.Map) {
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("0.0.0.0:%d", port))
	if err != nil {
		return
	}

	listener, err := net.ListenUDP("udp", addr)
	if err != nil {
		return
	}

	tunnelsMu.Lock()
	udpListeners[port] = listener
	tunnelsMu.Unlock()

	buf := make([]byte, 65535)
	for {
		n, remoteAddr, err := listener.ReadFromUDP(buf)
		if err != nil {
			return
		}

		cid := remoteAddr.String()
		key := fmt.Sprintf("%s-%d", cid, port)
		connections.Store(key, listener)

		tunnelsMu.Lock()
		session, ok := activeTunnels[port]
		tunnelsMu.Unlock()

		if ok {
			msg := TunnelMessage{
				Protocol:   "udp",
				PortRemote: port,
				ClientID:   cid,
				Data:       buf[:n],
			}
			session.Mu.Lock()
			session.Encoder.Encode(msg)
			session.Mu.Unlock()
		}
	}
}
