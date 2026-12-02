# 版本检查与应用内更新 (`internal/update`)

负责多源版本更新检查、发布资产匹配、SHA-256 完整性校验、三端原地替换回滚与父子进程重启交接。

## 目录结构

- `checker.go`：更新检查单飞去重、状态提交与检查器装配。
- `release_source.go`：官方 Release 元数据拉取、302 跳转降级、官方校验和解析与镜像下载源拼接。
- `state.go`：统一十态更新状态机（单调修订号）、锁定阶段判定与状态监听快照分发。
- `shutdown.go`：应用退出时的更新清理、进行中下载取消与安装事务退出等待协调。
- `options.go`：更新检查器可选配置项（HTTP 客户端、发布源、安装器、生命周期钩子与状态/进度监听）。
- `version.go`：语义化版本号（SemVer）解析、归一化、官方发布/下载链接白名单校验与新旧版本比较。
- `download.go`：多源流式下载、节流字节进度回报、可取消控制与常量时间 SHA-256 校验。
- `updater.go`：两阶段自更新编排（阶段一下载暂存、阶段二二次 SHA-256 复验与安装重启）、维护钩子协调及退出清理。
- `archive.go`：更新压缩包有界安全解压、目标组件提取与 SHA-256 计算。
- `replace.go`：可执行路径解析、原地更新能力判定、残留清理与带回滚的原子替换实现。
- `replace_windows.go`：Windows 平台可执行文件替换瞬态占用错误（共享/锁冲突与内存映射占用）判定。
- `replace_other.go`：非 Windows 平台的替换瞬态占用错误默认回退实现。
- `script_sh.go`：生成 macOS 与 Linux 提权替换回滚及 macOS 重启脚本。
- `script_cmd.go`：生成 Windows `.cmd` 提权替换与失败回滚脚本。
- `apply_darwin.go`：macOS `.dmg` 挂载校验、`.app` 原地原子替换、失败回滚、授权更新与重启交接。
- `apply_linux.go`：Linux 客户端备份、替换、回滚、授权更新与脱离会话重启。
- `apply_windows.go`：Windows 客户端替换、回滚、受限目录授权更新与脱离会话重启。
- `apply_unsupported.go`：非标准或只读安装形态下的原地更新能力判定与拒绝提示。
- `elevate_darwin.go`：macOS 受限目录更新的系统提权脚本执行实现。
- `elevate_linux.go`：Linux 受限目录更新的提权脚本执行实现（优先 `pkexec`，无代理时回退无密码 `sudo`）。
- `elevate_windows.go`：Windows 受限目录更新的 UAC 提权脚本执行实现。
- `process_unix.go`：Unix 平台按进程号探测进程存活状态的实现。
- `process_windows.go`：Windows 平台按进程句柄与系统快照探测进程存活状态的实现。
- `process_other.go`：其他平台的进程存活探测降级桩实现。
- `restart_parent.go`：更新后新进程等待旧父进程退出的启动同步入口。

## 开发规范

- **可信更新来源**：版本元数据和 SHA-256 摘要仅从官方 GitHub 获取，安装包可经镜像下载；官方来源不可用时不信任镜像摘要。
- **两阶段更新与维护守卫**：阶段一下载并校验 SHA-256 至私有临时目录且可随时取消；阶段二安装前须二次校验 SHA-256（防 TOCTOU）；取消授权时保留已校验暂存包以便重试，应用退出时统一清理；严禁加载非白名单发布地址。
- **原子回滚与重启时序**：组件替换失败时必须自动还原备份，回滚仍失败则保留备份供排查；重启父进程等待入口必须在创建 GUI 窗口、获取单实例锁和清理旧备份前调用。

## 验证

```bash
go test -race ./internal/update/...
```
