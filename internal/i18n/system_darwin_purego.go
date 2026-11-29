//go:build darwin && (!cgo || purego)

package i18n

func detectPlatformLocaleTags() []string {
	return detectEnvLocaleTags()
}
