# 桌面后端多语言与系统语言探测 (`internal/i18n`)

维护桌面后端独立双语词典、三端系统语言探测及出站错误、系统托盘与原生对话框标题本地化能力。

## 目录结构

- `catalog.go`：定义支持语言（`zh-CN`、`en-US`），内嵌 `locales/*.json` 词典并提供错误、细分原因、系统托盘与原生对话框标题的本地化函数。
- `locale.go`：BCP-47 标签匹配、语言标识归一化与环境变量语言解析。
- `system_darwin.go`：macOS 原生 `CFLocaleCopyPreferredLanguages` 系统语言探测。
- `system_darwin_purego.go`：macOS 纯 Go 构建（`!cgo` 或 `purego`）时的环境变量回退探测。
- `system_windows.go`：Windows `GetUserPreferredUILanguages` 原生系统语言探测。
- `system_linux.go`：Linux 环境变量及 `/etc/locale.conf` 语言探测；`LANGUAGE` 消息语言列表优先于 `LC_ALL` / `LC_MESSAGES` / `LANG`，C/POSIX 环境使用英文并忽略该列表。
- `locales/`：后端内嵌的简体中文与英文完整词典目录。

## 开发规范

- **前后端物理隔离**：本包词典由 Go 后端通过 `//go:embed` 独立内嵌，在后端出站边界一次性填充 DTO 展示字段，不与前端 `frontend/src/locales/` 跨目录共享文件。
- **无副作用与单趟插值**：模板插值按单趟字面量替换，不二次解析参数值中的花括号。
- **枚举全覆盖守卫**：新增 `apperr` 或 `libricore` 错误码、细分原因或托盘/对话框文案时，必须同步补齐 `zh-CN.json` 与 `en-US.json`，并通过 `catalog_test.go` 完整性与占位符守卫测试。

## 验证

```bash
go test -race ./internal/i18n/...
```
