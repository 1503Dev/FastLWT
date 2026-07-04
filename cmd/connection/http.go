package connection

import (
	"bytes"
	"net"
	"strings"
)

func injectHTTPHeaders(data []byte, headers map[string]string, clientID string) []byte {
	idx := bytes.Index(data, []byte("\r\n\r\n"))
	if idx == -1 {
		return data
	}

	clientIP, clientPort := parseClientID(clientID)

	var sb strings.Builder
	for k, v := range headers {
		v = strings.ReplaceAll(v, "_CLIENT.IP", clientIP)
		v = strings.ReplaceAll(v, "_CLIENT.PORT", clientPort)
		sb.WriteString("\r\n")
		sb.WriteString(k)
		sb.WriteString(": ")
		sb.WriteString(v)
	}

	headerBytes := sb.String()
	result := make([]byte, len(data)+len(headerBytes))
	copy(result, data[:idx])
	copy(result[idx:], headerBytes)
	copy(result[idx+len(headerBytes):], data[idx:])
	return result
}

func parseClientID(clientID string) (string, string) {
	host, port, err := net.SplitHostPort(clientID)
	if err != nil {
		return clientID, ""
	}
	return host, port
}
