# `internal/platform`

跨平台桌面系统交互封装，提供安全校验后的目录打开、文件管理器定位与默认程序打开能力。

## 目录结构

- `open.go`：统一入口与前置安全校验（绝对路径、防符号链接、文本文档与常规目录白名单）。
- `fileuri.go`：标准 `file://` URI 安全百分号编码辅助。
- `open_darwin.go`：macOS 原生目录打开、Finder 文件定位与默认程序打开实现。
- `open_linux.go`：Linux 原生打开实现，文件定位优先走 Freedesktop `FileManager1` D-Bus 协议高亮目标，不可用时回退 `xdg-open`。
- `open_windows.go`：Windows 原生目录打开、资源管理器选中定位与默认程序打开实现。
- `open_other.go`：非桌面平台的默认降级桩实现。
