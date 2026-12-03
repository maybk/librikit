# 版本检查与应用内更新 (`internal/update`)

负责官方版本检查、安装形态识别、安装包校验下载与三端自更新执行。

## 目录结构

- `checker.go`：更新检查器装配、单飞调度与重定向防降级。
- `release_source.go`：GitHub Release 拉取、302 降级、平台资产匹配与官方摘要获取。
- `version.go`：语义化版本比较、官方链接白名单校验、按安装形态匹配资产名与 `SHA256SUMS.txt` 解析。
- `install_mode.go`：安装形态模型、POSIX 与 Windows 四级惰性判定及 NSIS 升级参数构造。
- `install_mode_windows.go`：Windows Scoop 探测、64 位卸载注册表校验与无残留目录写探测。
- `install_mode_other.go`：非 Windows 平台的当前安装形态入口。
- `state.go`：统一十态更新状态机、单调修订号快照与监听器分发。
- `shutdown.go`：应用退出时的下载取消、安装收尾等待与恢复协调。
- `options.go`：检查器可选配置项（HTTP 客户端、安装形态、平台、安装器与生命周期钩子）。
- `download.go`：镜像回退流式下载、节流进度上报与常量时间 SHA-256 校验。
- `updater.go`：两阶段更新编排（下载暂存、安装前二次校验、任务暂停协调与重启）。
- `archive.go`：ZIP / `.tar.gz` 有界安全解压、目标文件提取与 SHA-256 计算。
- `replace.go`：可执行路径解析、备份替换回滚、瞬时占用重试与残留清理。
- `replace_windows.go`：Windows 替换瞬时错误识别、目录可写判断与临时安装目录回收。
- `replace_other.go`：非 Windows 平台的替换错误与清理默认实现。
- `script_sh.go`：POSIX 提权替换回滚与 macOS 延迟重启脚本生成。
- `apply_darwin.go`：macOS `.dmg` 挂载校验、`.app` 原子替换与重启。
- `apply_linux.go`：Linux 归档替换、即时清理与提权回退。
- `apply_windows.go`：Windows 官方安装版被动升级与可写便携版原地替换。
- `apply_unsupported.go`：不支持平台的更新占位实现。
- `elevate_darwin.go`：macOS 受限目录更新的系统提权脚本执行实现。
- `elevate_linux.go`：Linux 受限目录更新的提权执行实现（优先 `pkexec`，无代理时回退无密码 `sudo`）。
- `elevate_windows.go`：Windows 安装程序非阻塞 UAC 提权启动实现。
- `process_unix.go`：Unix 平台按进程号探测进程存活状态。
- `process_windows.go`：Windows 平台按进程句柄与系统快照探测进程存活状态。
- `process_other.go`：其他平台的进程存活探测降级实现。
- `restart_parent.go`：重启参数解析与等待旧父进程退出。

## 开发规范

- **可信来源与校验**：元数据与 `SHA256SUMS.txt` 仅直连官方源并校验白名单；加速镜像仅用于下载安装包，下载与安装前均须校验 SHA-256。
- **安装形态与权限边界**：Windows 官方安装版调用安装程序被动升级，可写便携版原地替换；Scoop、Linux 系统包及只读路径仅引导手动下载；严禁特权进程清理用户临时目录。
- **两阶段更新与任务协调**：先下载校验再暂停后台任务队列，替换前失败保留暂存包并恢复任务调度；应用退出时取消在途下载或等待安装收尾。
- **回滚与重启时序**：原地替换失败须逆序还原备份，主文件缺失时保留唯一残留备份；覆盖安装、清理备份与获取单实例锁前须等待旧进程退出。

## 验证

```bash
go test -race ./internal/update/...
```
