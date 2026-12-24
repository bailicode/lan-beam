package i18n

import (
	"fmt"
	"sort"
	"strings"
	"sync"
)

type domainCatalog struct {
	zh map[string]string
	ja map[string]string
	en map[string]string
}

var (
	catalogMu sync.RWMutex
	domains   = map[string]domainCatalog{}
	merged    = map[string]map[string]string{
		LangZH: {},
		LangJA: {},
		LangEN: {},
	}
)

func cloneStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func rebuildMergedLocked() {
	nextZH := make(map[string]string)
	nextJA := make(map[string]string)
	nextEN := make(map[string]string)

	names := make([]string, 0, len(domains))
	for name := range domains {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		d := domains[name]
		for k, v := range d.zh {
			nextZH[k] = v
		}
		for k, v := range d.ja {
			nextJA[k] = v
		}
		for k, v := range d.en {
			nextEN[k] = v
		}
	}

	merged[LangZH] = nextZH
	merged[LangJA] = nextJA
	merged[LangEN] = nextEN
}

// RegisterDomain registers (or replaces) a named translation domain with zh-CN, ja, and en catalogs.
// Safe for concurrent calls and init() registration across separate catalog_*.go files.
func RegisterDomain(name string, zh, ja, en map[string]string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	catalogMu.Lock()
	domains[name] = domainCatalog{
		zh: cloneStringMap(zh),
		ja: cloneStringMap(ja),
		en: cloneStringMap(en),
	}
	rebuildMergedLocked()
	catalogMu.Unlock()
}

func unregisterDomain(name string) {
	catalogMu.Lock()
	delete(domains, name)
	rebuildMergedLocked()
	catalogMu.Unlock()
}

// T resolves lang, looks up key in the registered catalogs (falling back to LangEN, then key),
// and formats with fmt.Sprintf when args are provided.
func T(lang, key string, args ...any) string {
	resolved := Resolve(lang)

	catalogMu.RLock()
	val := merged[resolved][key]
	if val == "" && resolved != LangEN {
		val = merged[LangEN][key]
	}
	catalogMu.RUnlock()

	if val == "" {
		val = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(val, args...)
	}
	return val
}

// Catalog returns a flat snapshot of all registered translations for the resolved lang,
// using LangEN as a fallback for any missing entries.
func Catalog(lang string) map[string]string {
	resolved := Resolve(lang)

	catalogMu.RLock()
	defer catalogMu.RUnlock()

	enMap := merged[LangEN]
	langMap := merged[resolved]
	out := make(map[string]string, len(enMap)+len(langMap))
	for k, v := range enMap {
		out[k] = v
	}
	for k, v := range langMap {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

// RegisteredDomains returns all registered domain names in sorted order.
func RegisteredDomains() []string {
	catalogMu.RLock()
	defer catalogMu.RUnlock()

	names := make([]string, 0, len(domains))
	for name := range domains {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// DomainCatalogs returns cloned zh-CN, ja, and en maps for the named domain.
func DomainCatalogs(domain string) (zh, ja, en map[string]string, ok bool) {
	catalogMu.RLock()
	defer catalogMu.RUnlock()

	d, exists := domains[domain]
	if !exists {
		return nil, nil, nil, false
	}
	return cloneStringMap(d.zh), cloneStringMap(d.ja), cloneStringMap(d.en), true
}
