package i18n

import (
	"os"
	"runtime"
	"strings"
	"sync"
)

var (
	platformTagsOnce   sync.Once
	cachedPlatformTags []string
)

// SystemLocale returns the host operating system's UI locale normalized to a supported Locale.
func SystemLocale() Locale {
	return DetectOSLocale()
}

// DetectOSLocale detects the host UI locale from environment overrides or platform APIs.
// Linux also honors the LANGUAGE message preference list before locale category overrides.
func DetectOSLocale() Locale {
	if override := detectExplicitLocaleOverride(); len(override) > 0 {
		if loc, ok := resolveLocaleFromTagsOK(override); ok {
			return loc
		}
	}
	platformTagsOnce.Do(func() {
		cachedPlatformTags = detectPlatformLocaleTags()
	})
	return ResolveLocaleFromTags(cachedPlatformTags)
}

// ResolveLocaleFromTags resolves an ordered list of BCP-47 / POSIX locale tags to a supported Locale.
func ResolveLocaleFromTags(tags []string) Locale {
	if loc, ok := resolveLocaleFromTagsOK(tags); ok {
		return loc
	}
	return LocaleZhCN
}

func resolveLocaleFromTagsOK(tags []string) (Locale, bool) {
	for _, tag := range tags {
		for part := range strings.SplitSeq(tag, ":") {
			if loc, ok := matchSupportedLocale(part); ok {
				return loc, true
			}
		}
	}
	return "", false
}

// ResolveLocale resolves a user setting ("zh-CN", "en-US", or "system") to a supported Locale.
func ResolveLocale(language string) Locale {
	switch strings.TrimSpace(language) {
	case string(LocaleEnUS):
		return LocaleEnUS
	case string(LocaleZhCN):
		return LocaleZhCN
	default:
		return SystemLocale()
	}
}

func detectExplicitLocaleOverride() []string {
	if runtime.GOOS == "linux" {
		return detectEnvLocaleTags()
	}
	var out []string
	for _, key := range []string{"LC_ALL", "LC_MESSAGES"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		lower := strings.ToLower(raw)
		if lower == "c" || lower == "posix" || strings.HasPrefix(lower, "c.") {
			continue
		}
		out = append(out, raw)
	}
	return out
}

func detectEnvLocaleTags() []string {
	return localeEnvironmentTags(os.Getenv)
}

func localeEnvironmentTags(value func(string) string) []string {
	// The C/POSIX locale disables LANGUAGE preferences and uses English messages.
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		raw := strings.ToLower(strings.TrimSpace(value(key)))
		if raw == "" {
			continue
		}
		if raw == "c" || raw == "posix" || strings.HasPrefix(raw, "c.") {
			return []string{string(LocaleEnUS)}
		}
		break
	}
	var out []string
	for _, key := range []string{"LANGUAGE", "LC_ALL", "LC_MESSAGES", "LANG"} {
		raw := strings.TrimSpace(value(key))
		if raw == "" {
			continue
		}
		lower := strings.ToLower(raw)
		if lower == "c" || lower == "posix" || strings.HasPrefix(lower, "c.") {
			continue
		}
		out = append(out, raw)
	}
	return out
}

func matchSupportedLocale(raw string) (Locale, bool) {
	cleaned := strings.ToLower(strings.TrimSpace(raw))
	cleaned = strings.Trim(cleaned, `"'()[] `)
	if idx := strings.IndexAny(cleaned, ".:@;"); idx >= 0 {
		cleaned = cleaned[:idx]
	}
	cleaned = strings.ReplaceAll(cleaned, "_", "-")
	base, _, _ := strings.Cut(cleaned, "-")
	switch base {
	case "en":
		return LocaleEnUS, true
	case "zh":
		return LocaleZhCN, true
	default:
		return "", false
	}
}
