package server

import (
	"FastLWT/cmd/config"
	"FastLWT/cmd/logger"
	"FastLWT/cmd/protocol"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TunnelSession struct {
	Encoder *json.Encoder
	Mu      *sync.Mutex
}

type ActiveConn struct {
	Type     string // "client" or "server"
	Protocol string
	Src      string // source address
	Dst      string // destination address
	Name     string // server or tunnel name
}

var (
	activeTunnels = make(map[int]TunnelSession)
	tunnelsMu     sync.Mutex
	tcpListeners  = make(map[int]net.Listener)
	udpListeners  = make(map[int]*net.UDPConn)

	activeConns sync.Map // key: string, value: ActiveConn
)

func StoreActiveConn(key string, c ActiveConn) {
	activeConns.Store(key, c)
}

func DeleteActiveConn(key string) {
	activeConns.Delete(key)
}

func GetActiveConns(protocol string) []ActiveConn {
	var r []ActiveConn
	activeConns.Range(func(_, v interface{}) bool {
		c := v.(ActiveConn)
		if protocol == "" || strings.EqualFold(c.Protocol, protocol) {
			r = append(r, c)
		}
		return true
	})
	return r
}



func RunServer(cfg config.ConfigItem, ready chan struct{}) {
	addr := cfg.Address
	if addr == "" {
		addr = "0.0.0.0"
	}
	port := cfg.Port
	if port == 0 {
		port = cfg.PortLocal
	}

	listenAddr := net.JoinHostPort(addr, strconv.Itoa(port))
	listener, err := net.Listen("tcp", listenAddr)
	if err != nil {
		close(ready)
		logger.LogFormatWithTune("server", cfg.Name, "E", "server.listen.failed", listenAddr, err)
		return
	}
	defer listener.Close()

	logger.LogFormatWithTune("server", cfg.Name, "I", "server.listen.success", listenAddr)
	close(ready)

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return
		}
		logger.LogFormatWithTune("server", cfg.Name, "D", "server.client.connected", conn.RemoteAddr().String())
		go handleServerTunnel(conn, cfg.Name)
	}
}

func handleServerTunnel(tunnel net.Conn, tuneName string) {
	var assignedPorts []int
	var writeMu sync.Mutex
	encoder := json.NewEncoder(tunnel)
	decoder := json.NewDecoder(tunnel)
	var connections sync.Map

	done := make(chan struct{})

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
	}()

	go func() {
		defer close(done)
		for {
			var msg protocol.Message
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

				switch msg.Protocol {
				case "tcp":
					go startRemoteTCPListener(remotePort, tuneName, &connections)
				case "udp":
					go startRemoteUDPListener(remotePort, tuneName, &connections)
				default:
					logger.LogFormatWithTune("server", tuneName, "W", "unknown.protocol", msg.Protocol)
					delete(activeTunnels, remotePort)
					tunnelsMu.Unlock()
					continue
				}

				ackMsg := protocol.Message{
					Protocol:   "ack",
					PortRemote: remotePort,
				}
				writeMu.Lock()
				encoder.Encode(ackMsg)
				writeMu.Unlock()
			}
			tunnelsMu.Unlock()

			key := fmt.Sprintf("%s-%d", msg.ClientID, remotePort)

			if msg.Protocol == "tcp" {
				if val, ok := connections.Load(key); ok {
					if conn, ok := val.(net.Conn); ok {
						if _, err := conn.Write(msg.Data); err != nil {
							conn.Close()
							connections.Delete(key)
						}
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

	<-done
}

func startRemoteTCPListener(port int, tuneName string, connections *sync.Map) {
	addr := net.JoinHostPort("0.0.0.0", strconv.Itoa(port))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		logger.LogFormatWithTune("server", tuneName, "E", "tcp.listen.failed", addr, err)
		return
	}

	tunnelsMu.Lock()
	tcpListeners[port] = listener
	tunnelsMu.Unlock()

	defer func() {
		listener.Close()
		tunnelsMu.Lock()
		delete(tcpListeners, port)
		tunnelsMu.Unlock()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		cid := conn.RemoteAddr().String()
		key := fmt.Sprintf("%s-%d", cid, port)
		connections.Store(key, conn)
		StoreActiveConn(fmt.Sprintf("s:tcp:%s:%s:%d", tuneName, cid, port), ActiveConn{
			Type: "server", Protocol: "tcp", Src: cid, Dst: strconv.Itoa(port), Name: tuneName,
		})

		go func(c net.Conn, k string, p int, id string) {
			defer func() {
				c.Close()
				connections.Delete(k)
				DeleteActiveConn(fmt.Sprintf("s:tcp:%s:%s:%d", tuneName, id, p))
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

					msg := protocol.Message{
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
	addr, err := net.ResolveUDPAddr("udp", net.JoinHostPort("0.0.0.0", strconv.Itoa(port)))
	if err != nil {
		logger.LogFormatWithTune("server", tuneName, "E", "udp.listen.failed", strconv.Itoa(port), err)
		return
	}

	listener, err := net.ListenUDP("udp", addr)
	if err != nil {
		logger.LogFormatWithTune("server", tuneName, "E", "udp.listen.failed", strconv.Itoa(port), err)
		return
	}

	tunnelsMu.Lock()
	udpListeners[port] = listener
	tunnelsMu.Unlock()
	StoreActiveConn(fmt.Sprintf("s:udp:%s:0.0.0.0:%d", tuneName, port), ActiveConn{
		Type: "server", Protocol: "udp", Src: "0.0.0.0", Dst: strconv.Itoa(port), Name: tuneName,
	})

	defer func() {
		listener.Close()
		tunnelsMu.Lock()
		delete(udpListeners, port)
		tunnelsMu.Unlock()
		DeleteActiveConn(fmt.Sprintf("s:udp:%s:0.0.0.0:%d", tuneName, port))
	}()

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
			msg := protocol.Message{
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
