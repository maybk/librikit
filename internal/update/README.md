# 版本检查与应用内更新 (`internal/update`)

负责多源版本更新检查、发布资产匹配、SHA-256 完整性校验、三端原地替换回滚与父子进程重启交接。

## 目录结构

- `checker.go`：官方 GitHub Release 元数据拉取、单飞检查去重、当前平台资产匹配与官方发布地址白名单校验。
- `state.go`：统一十态更新状态机（单调修订号）、锁定阶段判定与状态监听快照分发。
- `shutdown.go`：应用退出时的更新清理、进行中下载取消与安装事务退出等待协调。
- `options.go`：更新检查器可选配置项（HTTP 客户端、安装器、前置/完成钩子与状态/进度监听）。
- `checksum_fetch.go`：发布资产筛选、官方校验和清单（`SHA256SUMS.txt`）获取与安装包下载加速前缀拼接。
- `version.go`：语义化版本号（SemVer）解析、归一化与新旧版本比较。
- `download.go`：多源流式下载、节流字节进度回报、可取消控制与常量时间 SHA-256 校验。
- `updater.go`：两阶段自更新编排（阶段一下载暂存、阶段二二次 SHA-256 复验与安装重启）、维护钩子协调及退出清理。
- `archive.go`：更新压缩包安全解压、路径穿越防护、目标组件提取与更新残留清理。
- `script_sh.go`：生成 macOS 与 Linux 提权替换回滚及 macOS 重启脚本。
- `script_cmd.go`：生成 Windows `.cmd` 提权替换与失败回滚脚本。
- `apply_darwin.go`：macOS `.dmg` 挂载校验、`.app` 原地原子替换、失败回滚、授权更新与重启交接。
- `apply_linux.go`：Linux 客户端备份、替换、回滚、授权更新与脱离会话重启。
- `apply_windows.go`：Windows 客户端替换、回滚、受限目录授权更新与脱离会话重启。
- `apply_unsupported.go`：非标准或只读安装形态下的原地更新能力判定与拒绝提示。
- `elevate_darwin.go` / `elevate_linux.go` / `elevate_windows.go`：三端受限目录原地更新的按需系统提权脚本执行。
- `process_unix.go` / `process_windows.go` / `process_other.go`：新旧进程脱离会话启动与父进程退出等待。
- `restart_parent.go`：更新后新进程等待旧父进程退出的同步入口。

## 开发规范

- **可信更新来源**：版本元数据和 SHA-256 摘要仅从官方 GitHub 获取，安装包可经镜像下载；官方来源不可用时不信任镜像摘要。
- **两阶段更新与维护守卫**：阶段一下载并校验 SHA-256 至私有临时目录且可随时取消；阶段二安装前须二次校验 SHA-256（防 TOCTOU）；取消授权时保留已校验暂存包以便重试，应用退出时统一清理；严禁加载非白名单发布地址。
- **原子回滚与重启时序**：组件替换失败时必须自动还原备份，回滚仍失败则保留备份供排查；`WaitForRestartParent` 必须在创建 GUI 窗口、获取单实例锁和清理旧备份前调用。

## 验证

```bash
go test -race ./internal/update/...
```
