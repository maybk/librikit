# 窗口、顶栏与菜单栏集成 (`internal/app`)

负责 Wails v3 桌面应用装配、三端融合标题栏与系统菜单栏配置、固定系统托盘常驻、单实例与文件拖放事件桥接。

## 目录结构

- `app.go`：应用依赖装配、统一轮转脱敏日志器（`internal/logging`）初始化与注入、Wails 服务注册与单实例监听。
- `window.go`：主窗口尺寸（`1280×800`，最小 `1024×680`）、三端标题栏配置、按设置决定关闭隐藏或退出，以及文件拖放转发。
- `dock_darwin.go`：macOS CGO 构建下的 Dock 显隐同步、应用前置激活与 AppKit 窗口可见态查询。
- `dock_darwin_purego.go`：macOS 纯 Go 构建（`!cgo` 或 `purego`）下的 Dock 显隐同步、应用前置激活与 AppKit 窗口可见态查询。
- `dock_other.go`：Windows 与 Linux 平台下的 Dock 显隐、应用前置激活与平台可见态默认回退实现。
- `csp.go` / `csp_prod.go` / `csp_dev.go`：按构建标签（`production` / `!production`）注入生产严格策略或开发态内容安全策略（CSP）响应头。
- `menu.go`：按平台装配系统应用菜单栏（macOS 提供精简标准菜单与全屏切换，Windows / Linux 不挂载原生菜单栏）。
- `tray.go`：管理三端系统托盘图标、静态 Tooltip 与主菜单（工作台 / 动态更新项 / 退出），并随语言与更新状态按差量刷新。
- `tray_update.go`：按更新状态机、瞬态检查反馈与跳过版本配置生成托盘更新菜单项。
- `updater_window.go`：管理独立更新窗口（`/#/updater`，`448×176` 无边框居中单例）的按需创建、锁定态防误关与销毁。
- `quit.go`：统一三端正常退出守卫，协调更新收口等待、更新安装/重启期免任务确认、活跃任务收口与服务清理，合并重复退出请求。
- `updater.go`：连接更新状态机、`update:state` 事件广播、托盘检查瞬态反馈、启动自动检查与安装重启退出交接。

## 开发规范

- **职责边界**：仅负责桌面宿主装配、窗口/托盘交互与事件桥接，不承载文本处理或配置校验逻辑。
- **平台一致性**：macOS 挂载精简应用菜单，隐藏至托盘时先退出全屏再隐藏并切换 Accessory 模式；Windows / Linux 不挂载原生菜单栏，左键单击托盘直接显示并聚焦主窗口。

## 验证

```bash
go test -race ./internal/app/...
```
