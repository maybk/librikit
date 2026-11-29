package app

import "net/http"

const (
	// ProductionContentSecurityPolicy 定义生产构建下桌面 WebView 的严格安全策略：
	// 禁止内联脚本、远程脚本及任意本地端口/WebSocket 外连。
	ProductionContentSecurityPolicy = "default-src 'self' wails:; " +
		"script-src 'self' wails:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: wails:; " +
		"font-src 'self' data:; " +
		"connect-src 'self' wails:; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"frame-ancestors 'none'"

	// DevContentSecurityPolicy 在严格策略基础上为本地开发模式放行 Vite HMR 连接。
	DevContentSecurityPolicy = "default-src 'self' wails:; " +
		"script-src 'self' wails:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob: wails:; " +
		"font-src 'self' data:; " +
		"connect-src 'self' wails: ws: http://localhost:* http://127.0.0.1:*; " +
		"object-src 'none'; " +
		"base-uri 'self'; " +
		"frame-ancestors 'none'"
)

// ContentSecurityPolicyFor 返回指定构建模式对应的内容安全策略。
func ContentSecurityPolicyFor(production bool) string {
	if production {
		return ProductionContentSecurityPolicy
	}
	return DevContentSecurityPolicy
}

// ContentSecurityPolicy 返回当前构建模式生效的内容安全策略。
func ContentSecurityPolicy() string {
	return ContentSecurityPolicyFor(isProductionBuild)
}

// WithSecurityHeaders 为静态资源与图标请求注入当前构建模式的 CSP 与防嗅探响应头。
func WithSecurityHeaders(inner func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return WithSecurityHeadersFor(isProductionBuild, inner)
}

// WithSecurityHeadersFor 为静态资源请求注入指定模式的 CSP 与防嗅探响应头。
func WithSecurityHeadersFor(production bool, inner func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	policy := ContentSecurityPolicyFor(production)
	return func(next http.Handler) http.Handler {
		wrapped := next
		if inner != nil {
			wrapped = inner(next)
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", policy)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			wrapped.ServeHTTP(w, r)
		})
	}
}
