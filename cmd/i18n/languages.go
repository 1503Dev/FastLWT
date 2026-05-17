package i18n

var languages = map[string]map[string]string{
	"en": {
		"program.finished":              "Program finished, press any key to exit...",
		"config.parse.failed":           "Configuration parsing failed: %v",
		"server.listen.failed":          "Server failed to start on port: %s",
		"server.listen.success":         "Server successfully started on port %s",
		"client.require.server":         "Client must specify a tunnel server (server_address)",
		"tcp.listen.failed":             "TCP failed to listen on port %s: %v",
		"tcp.forward.start":             "Started TCP tunnel %s -> %d",
		"tcp.tunnel.failed":             "Failed to connect to tunnel %s: %v",
		"udp.resolve.failed":            "Failed to resolve local UDP %s: %v",
		"udp.listen.failed":             "Failed to listen on local UDP port %s: %v",
		"udp.forward.start":             "Started UDP tunnel %s -> %d",
		"client.connected":              "Connected to tunnel server",
		"client.disconnected":           "Disconnected from tunnel server",
		"server.client.connected":       "External connection through tunnel established",
		"server.client.disconnected":    "External connection disconnected",
		"tunnel.connection.established": "Successfully established new connection via tunnel",
		"target.connect.failed":         "Unable to reach local destination address %s: %v",
	},
}
