package logger

import (
	"FastLWT/cmd/i18n"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	reset   = "\033[0m"
	tsColor = "\033[38;5;117m"
	red     = "\033[31m"
	yellow  = "\033[33m"
	cyan    = "\033[36m"
	gray    = "\033[90m"
	white   = "\033[37m"
	bold    = "\033[1m"
)

var (
	msgPrefixLen = 22
	writeFunc    func(string)
	noColor      bool
	sgrRe        = regexp.MustCompile(`\033\[[0-9;]*m`)
)

func init() {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		noColor = true
	}
}

func SetNoColor(v bool) {
	noColor = v
}

func SetWriteFunc(f func(string)) {
	writeFunc = f
}

func write(line string) {
	if noColor {
		line = sgrRe.ReplaceAllString(line, "")
	}
	if writeFunc != nil {
		writeFunc(line)
	} else {
		fmt.Print(line)
	}
}

func levelColor(level string) string {
	switch level {
	case "E":
		return bold + red
	case "W":
		return bold + yellow
	case "I":
		return bold + cyan
	case "D":
		return bold + gray
	case "V":
		return bold + white
	}
	return ""
}

func alignMultiline(msg string, prefixLen int) string {
	if !strings.Contains(msg, "\n") {
		return msg
	}
	padding := strings.Repeat(" ", prefixLen)
	lines := strings.Split(msg, "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = padding + lines[i]
	}
	return strings.Join(lines, "\n")
}

func LogFormatWithTune(typeLabel, tuneName, level, text string, args ...interface{}) {
	translated := i18n.T(text)
	msg := fmt.Sprintf(translated, args...)
	timeStr := time.Now().Format("2006-01-02 15:04:05")
	lc := levelColor(level)
	if tuneName != "" {
		tag := tuneName
		if typeLabel != "" {
			tag = typeLabel + ":" + tuneName
		}
		prefix := 25 + len(tag)
		msg = alignMultiline(msg, prefix)
		line := fmt.Sprintf("%s%s%s %s%s [%s] %s%s\n", tsColor, timeStr, reset, lc, level, tag, msg, reset)
		write(line)
	} else {
		msg = alignMultiline(msg, msgPrefixLen)
		line := fmt.Sprintf("%s%s%s %s%s %s%s\n", tsColor, timeStr, reset, lc, level, msg, reset)
		write(line)
	}
}

func logFormat(level, text string, args ...interface{}) {
	translated := i18n.T(text)
	msg := fmt.Sprintf(translated, args...)
	timeStr := time.Now().Format("2006-01-02 15:04:05")
	lc := levelColor(level)
	msg = alignMultiline(msg, msgPrefixLen)
	line := fmt.Sprintf("%s%s%s %s%s %s%s\n", tsColor, timeStr, reset, lc, level, msg, reset)
	write(line)
}

func I(text string, args ...interface{}) {
	logFormat("I", text, args...)
}

func D(text string, args ...interface{}) {
	logFormat("D", text, args...)
}

func V(text string, args ...interface{}) {
	logFormat("V", text, args...)
}

func E(text string, args ...interface{}) {
	logFormat("E", text, args...)
}

func W(text string, args ...interface{}) {
	logFormat("W", text, args...)
}

func LogFormatCmd(level, msg string) {
	msg = i18n.T(msg)
	timeStr := time.Now().Format("2006-01-02 15:04:05")
	lc := levelColor(level)
	msg = alignMultiline(msg, msgPrefixLen)
	line := fmt.Sprintf("%s%s%s %s%s %s%s\n", tsColor, timeStr, reset, lc, level, msg, reset)
	write(line)
}
