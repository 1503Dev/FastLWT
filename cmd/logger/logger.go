package logger

import (
	"FastLWT/cmd/i18n"
	"fmt"
	"time"
)

func LogFormatWithTune(tuneName, level, text string, args ...interface{}) {
	translated := i18n.T(text)
	msg := fmt.Sprintf(translated, args...)
	timeStr := time.Now().Format("2006-01-02 15:04:05")
	if tuneName != "" {
		fmt.Printf("%s %s [%s] %s\n", timeStr, level, tuneName, msg)
	} else {
		fmt.Printf("%s %s %s\n", timeStr, level, msg)
	}
}

func logFormat(level, text string, args ...interface{}) {
	translated := i18n.T(text)
	msg := fmt.Sprintf(translated, args...)
	timeStr := time.Now().Format("2006-01-02 15:04:05")
	fmt.Printf("%s %s %s\n", timeStr, level, msg)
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
