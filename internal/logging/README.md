# 统一结构化日志基础设施 (`internal/logging`)

提供桌面进程使用的结构化脱敏 `slog.Handler`、动态日志级别控制与跨平台防符号链接轮转写入器。

## 目录结构

- `handler.go`：统一脱敏 `slog.Handler`、动态级别控制、子组件最低级别钳制与行级脱敏封装。
- `rotator.go`：跨平台安全轮转文件写入器 `RotatingFile`（`0700`/`0600` 权限、防符号链接/重解析点、大小轮转与 Windows 锁冲突退避自愈）。
- `rotator_unix.go`：macOS / Linux 基于 `O_NOFOLLOW` 与属主权限收敛的日志文件安全打开实现。
- `rotator_windows.go`：Windows 拒绝重解析点的日志文件安全打开实现。
- `rotator_other.go`：其他平台日志文件安全打开回退实现。

## 开发规范

- **低耦合边界**：仅允许依赖 Go 标准库与 `internal/redact`，严禁导入 `libricore`、`i18n`、上层业务包或 Wails。

## 验证

```bash
go test -race ./internal/logging/...
```
