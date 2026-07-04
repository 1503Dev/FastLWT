package i18n

import (
	"os"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	currentLang = "en"
	locales     = make(map[string]map[string]string)
	once        sync.Once
)

func Init(settingsLang string) {
	once.Do(func() {
		loadLangFile()
	})

	if settingsLang != "" {
		currentLang = strings.ToLower(settingsLang)
		return
	}

	if detected := detectSystemLang(); detected != "" {
		currentLang = detected
	} else {
		currentLang = "en"
	}
}

func T(key string) string {
	for _, lang := range resolveFallbackChain(currentLang) {
		if langMap, ok := locales[lang]; ok {
			if val, ok := langMap[key]; ok {
				return val
			}
		}
	}
	return key
}

func resolveFallbackChain(lang string) []string {
	lang = strings.ToLower(lang)
	parts := strings.Split(lang, "-")
	baseLang := parts[0]

	chain := []string{lang}
	hasRegion := len(parts) > 1

	if hasRegion {
		known := knownVariantsOf(baseLang)
		if len(known) > 0 && known[0] != lang {
			chain = append(chain, known[0])
		}
	} else {
		known := knownVariantsOf(baseLang)
		if len(known) > 0 {
			chain = append(chain, known[0])
		}
	}

	if baseLang != lang {
		chain = append(chain, baseLang)
	}

	if baseLang != "en" {
		chain = append(chain, "en")
	}

	return chain
}

func knownVariantsOf(baseLang string) []string {
	var variants []string
	for key := range locales {
		if strings.HasPrefix(key, baseLang+"-") {
			variants = append(variants, key)
		}
	}
	sort.Strings(variants)
	return variants
}

func detectSystemLang() string {
	for _, env := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if lang := os.Getenv(env); lang != "" {
			if normalized := normalizeLang(lang); normalized != "" {
				return normalized
			}
		}
	}
	return windowsLang()
}

func normalizeLang(lang string) string {
	lang = strings.SplitN(lang, ".", 2)[0]
	lang = strings.SplitN(lang, "@", 2)[0]
	lang = strings.Replace(lang, "_", "-", 1)
	return strings.ToLower(strings.TrimSpace(lang))
}

func windowsLang() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	get := kernel32.NewProc("GetUserDefaultLocaleName")
	buf := make([]uint16, 85)
	r, _, _ := get.Call(uintptr(unsafe.Pointer(&buf[0])), 85)
	if r > 0 {
		return strings.ToLower(strings.Replace(syscall.UTF16ToString(buf), "_", "-", 1))
	}
	return ""
}

func loadLangFile() {
	locales = languages
}
