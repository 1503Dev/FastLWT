package console

import (
	"FastLWT/cmd/logger"
	"FastLWT/cmd/server"
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
)

type ClientInfo struct {
	Name     string
	Protocol string
	Source   string
	Remote   int
}

type ServerInfo struct {
	Name string
	Addr string
}

var (
	clientsMu sync.RWMutex
	clients   []ClientInfo

	serversMu sync.RWMutex
	servers   []ServerInfo
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	getStdHandle               = kernel32.NewProc("GetStdHandle")
	getConsoleMode             = kernel32.NewProc("GetConsoleMode")
	setConsoleMode             = kernel32.NewProc("SetConsoleMode")
	getConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")

	stdinHandle    syscall.Handle
	stdoutHandle   syscall.Handle
	screenHeight   int
	currentInput   []rune
	mu             sync.Mutex
	started        bool
	originalInMode uint32
	history        []string
	historyPos     int    = -1
	savedInput     string
	escSeq         []byte
)

type _COORD struct {
	X, Y int16
}

type _SMALL_RECT struct {
	Left, Top, Right, Bottom int16
}

type _CONSOLE_SCREEN_BUFFER_INFO struct {
	Size              _COORD
	CursorPosition    _COORD
	Attributes        uint16
	Window            _SMALL_RECT
	MaximumWindowSize _COORD
}

const (
	STD_INPUT_HANDLE                   = uintptr(0xFFFFFFF6)
	STD_OUTPUT_HANDLE                  = uintptr(0xFFFFFFF5)
	ENABLE_VIRTUAL_TERMINAL_PROCESSING = 0x0004
	ENABLE_VIRTUAL_TERMINAL_INPUT      = 0x0200
	ENABLE_PROCESSED_OUTPUT            = 0x0001
	ENABLE_LINE_INPUT                  = 0x0002
	ENABLE_ECHO_INPUT                  = 0x0004
	ENABLE_PROCESSED_INPUT             = 0x0001
)

type logWriter struct{}

func (w *logWriter) Write(p []byte) (n int, err error) {
	s := strings.TrimRight(string(p), "\n\r")
	if s != "" {
		logger.LogFormatCmd("V", s)
	}
	return len(p), nil
}

var rootCmd = &cobra.Command{
	Use:           "FastLWT",
	SilenceErrors: true,
	SilenceUsage:  true,
}

func init() {
	rootCmd.SetOut(&logWriter{})
	rootCmd.SetErr(&logWriter{})

	rootCmd.AddCommand(&cobra.Command{
		Use:     "exit",
		Aliases: []string{"quit", "stop"},
		Run: func(cmd *cobra.Command, args []string) {
			os.Exit(0)
		},
	})

	clientCmd := &cobra.Command{
		Use: "client",
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) > 0 {
				logger.E("console.unknown.command", fmt.Sprintf("client %s", args[0]))
				return
			}
			logger.LogFormatCmd("E", "Usage: client list")
		},
	}
	clientCmd.AddCommand(&cobra.Command{
		Use: "list",
		Run: func(cmd *cobra.Command, args []string) {
			handleClientList()
		},
	})
	rootCmd.AddCommand(clientCmd)

	serverCmd := &cobra.Command{
		Use: "server",
		Run: func(cmd *cobra.Command, args []string) {
			if len(args) > 0 {
				logger.E("console.unknown.command", fmt.Sprintf("server %s", args[0]))
				return
			}
			logger.LogFormatCmd("E", "Usage: server list")
		},
	}
	serverCmd.AddCommand(&cobra.Command{
		Use: "list",
		Run: func(cmd *cobra.Command, args []string) {
			handleServerList()
		},
	})
	rootCmd.AddCommand(serverCmd)

	connCmd := &cobra.Command{
		Use:     "connection",
		Aliases: []string{"conn"},
		Run: func(cmd *cobra.Command, args []string) {
			logger.LogFormatCmd("E", "Usage: connection list [tcp|udp]")
		},
	}
	connCmd.AddCommand(&cobra.Command{
		Use:  "list",
		Args: cobra.MaximumNArgs(1),
		Run: func(cmd *cobra.Command, args []string) {
			protocol := ""
			if len(args) > 0 {
				protocol = strings.ToLower(args[0])
			}
			handleConnectionList(protocol)
		},
	})
	rootCmd.AddCommand(connCmd)
}

func AddClient(info ClientInfo) {
	clientsMu.Lock()
	clients = append(clients, info)
	clientsMu.Unlock()
}

func AddServer(info ServerInfo) {
	serversMu.Lock()
	servers = append(servers, info)
	serversMu.Unlock()
}

func Start() {
	mu.Lock()
	defer mu.Unlock()

	if started {
		return
	}

	hStdin, _, _ := getStdHandle.Call(STD_INPUT_HANDLE)
	hStdout, _, _ := getStdHandle.Call(STD_OUTPUT_HANDLE)
	stdinHandle = syscall.Handle(hStdin)
	stdoutHandle = syscall.Handle(hStdout)

	var mode uint32
	ret, _, _ := getConsoleMode.Call(uintptr(stdinHandle), uintptr(unsafe.Pointer(&mode)))
	if ret == 0 {
		return
	}

	var outMode uint32
	getConsoleMode.Call(uintptr(stdoutHandle), uintptr(unsafe.Pointer(&outMode)))
	outMode |= ENABLE_VIRTUAL_TERMINAL_PROCESSING | ENABLE_PROCESSED_OUTPUT
	vtRet, _, _ := setConsoleMode.Call(uintptr(stdoutHandle), uintptr(outMode))
	if vtRet == 0 {
		logger.SetNoColor(true)
	}

	getConsoleMode.Call(uintptr(stdinHandle), uintptr(unsafe.Pointer(&originalInMode)))
	inMode := originalInMode
	inMode &^= uint32(ENABLE_LINE_INPUT | ENABLE_ECHO_INPUT | ENABLE_PROCESSED_INPUT)
	inMode |= ENABLE_VIRTUAL_TERMINAL_INPUT
	setConsoleMode.Call(uintptr(stdinHandle), uintptr(inMode))

	updateScreenSize()

	started = true

	logger.SetWriteFunc(writeOutputLine)

	fmt.Printf("\033[%d;1H\033[K", screenHeight)
	fmt.Printf("\033[%d;%dH", screenHeight, 1)

	go inputLoop()
}

func Stop() {
	mu.Lock()
	defer mu.Unlock()

	if started {
		setConsoleMode.Call(uintptr(stdinHandle), uintptr(originalInMode))
		started = false
	}
}

func updateScreenSize() {
	var csbi _CONSOLE_SCREEN_BUFFER_INFO
	ret, _, _ := getConsoleScreenBufferInfo.Call(uintptr(stdoutHandle), uintptr(unsafe.Pointer(&csbi)))
	if ret != 0 {
		h := int(csbi.Window.Bottom - csbi.Window.Top + 1)
		if h > 0 {
			screenHeight = h
			return
		}
	}
	screenHeight = 25
}

func inputLoop() {
	buf := make([]byte, 16)
	for {
		var read uint32
		err := syscall.ReadFile(stdinHandle, buf, &read, nil)
		if err != nil {
			if err == syscall.ERROR_BROKEN_PIPE {
				break
			}
			continue
		}
		if read > 0 {
			processInput(buf[:read])
		}
	}
}

func processInput(data []byte) {
	mu.Lock()
	defer mu.Unlock()

	i := 0
	for i < len(data) {
		b := data[i]
		i++

		if len(escSeq) > 0 || b == 0x1B {
			if b == 0x1B && len(escSeq) == 0 {
				escSeq = append(escSeq, b)
				continue
			}
			escSeq = append(escSeq, b)
			if len(escSeq) == 3 && escSeq[0] == 0x1B && escSeq[1] == '[' {
				switch escSeq[2] {
				case 'A':
					historyUp()
				case 'B':
					historyDown()
				}
				escSeq = nil
			} else if len(escSeq) > 3 {
				escSeq = nil
			}
			continue
		}

		switch {
		case b == 0x11:
			os.Exit(0)
		case b == 0x03:
			mu.Unlock()
			logger.LogFormatCmd("D", "console.exit.help")
			mu.Lock()
			updateScreenSize()
			redrawInput()
		case b == '\r' || b == '\n':
			line := string(currentInput)
			currentInput = nil
			historyPos = -1
			if line != "" {
				history = append(history, line)
			}
			mu.Unlock()
			handleCommand(line)
			mu.Lock()
			updateScreenSize()
			fmt.Printf("\033[%d;1H\033[K%s", screenHeight, string(currentInput))
			fmt.Printf("\033[%d;%dH", screenHeight, 1+len(currentInput))
		case b == '\b' || b == 0x7F:
			if len(currentInput) > 0 {
				currentInput = currentInput[:len(currentInput)-1]
				redrawInput()
			}
		default:
			if b >= 32 {
				currentInput = append(currentInput, rune(b))
				redrawInput()
			}
		}
	}
}

func redrawInput() {
	updateScreenSize()
	fmt.Printf("\033[%d;1H\033[K%s", screenHeight, string(currentInput))
	fmt.Printf("\033[%d;%dH", screenHeight, 1+len(currentInput))
}

func historyUp() {
	if len(history) == 0 {
		return
	}
	if historyPos == -1 {
		savedInput = string(currentInput)
		historyPos = len(history) - 1
	} else if historyPos > 0 {
		historyPos--
	}
	currentInput = []rune(history[historyPos])
	redrawInput()
}

func historyDown() {
	if historyPos == -1 {
		return
	}
	if historyPos < len(history)-1 {
		historyPos++
		currentInput = []rune(history[historyPos])
	} else {
		historyPos = -1
		currentInput = []rune(savedInput)
	}
	redrawInput()
}

func writeOutputLine(line string) {
	mu.Lock()
	defer mu.Unlock()

	if !started {
		fmt.Print(line)
		return
	}

	input := string(currentInput)

	fmt.Printf("\033[%d;1H\033[K", screenHeight)
	fmt.Print(line)
	fmt.Printf("%s", input)

	updateScreenSize()

	fmt.Printf("\033[%d;%dH", screenHeight, 1+len(input))
}

func handleCommand(cmd string) {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return
	}

	c, args, err := rootCmd.Find(parts)
	if err != nil || c == nil {
		logger.E("console.unknown.command", parts[0])
		return
	}
	if c.Run != nil {
		c.Run(c, args)
	}
}

func handleClientList() {
	clientsMu.RLock()
	defer clientsMu.RUnlock()

	if len(clients) == 0 {
		logger.LogFormatCmd("V", "No clients")
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Clients (%d):\n", len(clients)))
	for i, c := range clients {
		sb.WriteString(fmt.Sprintf("- %s (%s: %s -> :%d)", c.Name, c.Protocol, c.Source, c.Remote))
		if i < len(clients)-1 {
			sb.WriteByte('\n')
		}
	}
	logger.LogFormatCmd("V", sb.String())
}

func handleServerList() {
	serversMu.RLock()
	defer serversMu.RUnlock()

	if len(servers) == 0 {
		logger.LogFormatCmd("V", "No servers")
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Servers (%d):\n", len(servers)))
	for i, s := range servers {
		sb.WriteString(fmt.Sprintf("- %s (%s)", s.Name, s.Addr))
		if i < len(servers)-1 {
			sb.WriteByte('\n')
		}
	}
	logger.LogFormatCmd("V", sb.String())
}

func handleConnectionList(protocol string) {
	conns := server.GetActiveConns(protocol)
	if len(conns) == 0 {
		msg := "No active connections"
		if protocol != "" {
			msg = fmt.Sprintf("No active %s connections", protocol)
		}
		logger.LogFormatCmd("V", msg)
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Active connections (%d):\n", len(conns)))
	for i, c := range conns {
		prot := strings.ToUpper(c.Protocol)
		sb.WriteString(fmt.Sprintf("- %s:%s [%s] %s -> %s", c.Type, c.Name, prot, c.Src, c.Dst))
		if i < len(conns)-1 {
			sb.WriteByte('\n')
		}
	}
	logger.LogFormatCmd("V", sb.String())
}
