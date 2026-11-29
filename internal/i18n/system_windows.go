//go:build windows

package i18n

import "golang.org/x/sys/windows"

func detectPlatformLocaleTags() []string {
	if langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME); err == nil && len(langs) > 0 {
		return append(langs, detectEnvLocaleTags()...)
	}
	return detectEnvLocaleTags()
}
