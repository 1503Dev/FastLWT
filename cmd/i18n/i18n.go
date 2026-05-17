package i18n

import (
	"strings"
)

var currentLang = "en"
var locales = make(map[string]map[string]string)

func Init(settingsLang string) {
	currentLang = "en"
	if settingsLang != "" {
		currentLang = strings.ToLower(settingsLang)
	}
	loadLangFile()
}

func T(key string, args ...interface{}) string {
	langMap, exists := locales[currentLang]
	if !exists {
		langMap = locales["en"]
	}
	if langMap == nil {
		return key
	}
	val, exists := langMap[key]
	if !exists {
		langMap = locales["en"]
		if langMap != nil {
			val, exists = langMap[key]
		}
		if !exists {
			return key
		}
	}
	return val
}

func loadLangFile() {
	locales = languages
}
