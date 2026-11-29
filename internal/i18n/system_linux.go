//go:build linux

package i18n

import (
	"io"
	"os"
	"strings"
)

const maxLocaleConfBytes = 16 * 1024

func detectPlatformLocaleTags() []string {
	tags := detectEnvLocaleTags()
	if len(tags) > 0 {
		return tags
	}
	data, err := readBoundedLocaleConf("/etc/locale.conf", maxLocaleConfBytes)
	if err != nil {
		return nil
	}
	values := make(map[string]string)
	for line := range strings.SplitSeq(string(data), "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok {
			values[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return localeEnvironmentTags(func(key string) string { return values[key] })
}

func readBoundedLocaleConf(path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	return io.ReadAll(io.LimitReader(f, maxBytes))
}
