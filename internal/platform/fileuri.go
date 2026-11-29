package platform

import (
	"net/url"
	"path/filepath"
	"strings"
)

// RFC 3986 允许在 path 中保留 "'" 与 ","，显式百分号转义以确保在 GVariant 与 dbus-send 参数中无歧义。
var fileURIEscaper = strings.NewReplacer("'", "%27", ",", "%2C")

// toFileURI 将绝对路径编码为标准 file:// URI，并对 D-Bus/GVariant 语法敏感字符做安全转义。
func toFileURI(absPath string) string {
	slashed := filepath.ToSlash(filepath.Clean(absPath))
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	return fileURIEscaper.Replace(u.String())
}
