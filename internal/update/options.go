package update

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// Option 定义 Checker 的可选配置项。
type Option func(*Checker)

// WithHTTPClient 自定义更新检查所使用的 HTTP 客户端。
func WithHTTPClient(client *http.Client) Option {
	return func(c *Checker) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// WithReleaseURLs 自定义更新检查的候选接口列表（按优先级顺序尝试）。
func WithReleaseURLs(urls ...string) Option {
	return func(c *Checker) {
		if len(urls) > 0 {
			c.releaseURLs = slices.Clone(urls)
			c.customReleaseURLs = true
		}
	}
}

// WithReleaseLatestURL 自定义 302 重定向降级所用的 releases/latest 地址与资产下载基地址（主要用于测试）。
func WithReleaseLatestURL(latestURL, downloadBaseURL string) Option {
	return func(c *Checker) {
		c.releaseLatestURL = strings.TrimSpace(latestURL)
		if strings.TrimSpace(downloadBaseURL) != "" {
			c.downloadBaseURL = strings.TrimSpace(downloadBaseURL)
		}
	}
}

// WithReleaseURLValidator 自定义发布页跳转 URL 校验器（仅用于本地 httptest 测试覆盖）。
func WithReleaseURLValidator(validator func(rawURL, tag string) bool) Option {
	return func(c *Checker) {
		if validator != nil {
			c.releaseURLValidator = validator
		}
	}
}

// WithPlatform 自定义更新检查与资产匹配所使用的目标操作系统和架构（主要用于测试）。
func WithPlatform(goos, goarch string) Option {
	return func(c *Checker) {
		if goos != "" {
			c.goos = goos
		}
		if goarch != "" {
			c.goarch = goarch
		}
	}
}

// WithProxyPrefix 自定义下载加速源前缀（传空字符串可禁用加速前缀）。
func WithProxyPrefix(prefix string) Option {
	return func(c *Checker) {
		c.proxyPrefix = prefix
	}
}

// WithApplier 自定义安装包落盘后的平台安装器（主要用于测试）。
func WithApplier(applier ApplierFunc) Option {
	return func(c *Checker) {
		if applier != nil {
			c.applier = applier
		}
	}
}

// WithAssetURLValidator 自定义资产下载 URL 校验器（仅用于本地 httptest 测试覆盖）。
func WithAssetURLValidator(validator func(rawURL, tag, assetName string) bool) Option {
	return func(c *Checker) {
		if validator != nil {
			c.assetURLValidator = validator
		}
	}
}

// WithPreUpdateHook 注册执行应用内更新前的准备钩子（如暂停后台任务队列）。
func WithPreUpdateHook(fn func(context.Context) error) Option {
	return func(c *Checker) {
		if fn != nil {
			c.preUpdateHook = fn
		}
	}
}

// WithProgressListener 注册自更新进度广播监听器（如向前端发送事件）。
func WithProgressListener(fn ProgressFunc) Option {
	return func(c *Checker) {
		if fn != nil {
			c.progressListener = fn
		}
	}
}

// WithStateListener 注册更新状态快照监听器（每次状态变更在释放内部锁后回调）。
func WithStateListener(fn StateFunc) Option {
	return func(c *Checker) {
		if fn != nil {
			c.stateListener = fn
		}
	}
}

// WithRestartHandler 自定义自更新完成后的进程重启处理器。
func WithRestartHandler(fn func(restartFn func() error) error) Option {
	return func(c *Checker) {
		if fn != nil {
			c.restartHandler = fn
		}
	}
}

// WithUpdateFinishedHook 在安装事务结束时释放维护状态；restarting 表示已触发重启。
func WithUpdateFinishedHook(fn func(restarting bool)) Option {
	return func(c *Checker) {
		if fn != nil {
			c.updateFinished = fn
		}
	}
}

// WithInstallMode 显式指定当前运行环境的安装形态与自更新策略。
func WithInstallMode(mode InstallMode) Option {
	return func(c *Checker) {
		switch mode {
		case InstallModeInPlace, InstallModeWindowsInstaller, InstallModeUnsupported:
			c.installMode = mode
		}
	}
}
