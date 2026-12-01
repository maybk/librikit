# 本地文件存储基础设施 (`internal/storage`)

统一管理 `~/.librikit` 数据目录路径、私有原子落盘、目录原子替换、流式校验复制、三端文件权限收紧、防符号链接有界读取与跨轮转日志脱敏读取。

## 目录结构

- `paths.go`：应用数据目录、受管书库目录（`books/`）、状态文件、设置、任务历史、预设方案、缓存与日志文件路径解析。
- `bookmeta.go`：从本地文件名自动清洗书名、剥离常见网文噪音标签并提取作者的纯函数解析器。
- `output_dirs.go`：近期输出根目录（`state/output-dirs.json`，最多 20 条）的原子持久化存储与损坏备份恢复。
- `dir_replace.go`：跨平台目录原子替换（备份旧目录 -> 移入新目录 -> 失败回滚）与带 `0700` 权限目录创建辅助。
- `filecopy.go`：防符号链接有界流式文件复制（含摘要校验与落盘刷盘）、私有暂存目录无刷盘复制、同卷硬链接与跨卷分块零拷贝回退。
- `atomic.go`：私有目录创建与权限收敛、同目录临时文件原子写入（含权限收紧与父目录持久化）、防符号链接常规文件打开与有界读取，以及 UTF-8 BOM 剥离。
- `fsops_windows.go`：Windows 写穿原子替换、瞬时锁退避重试与防重解析点的数据目录免索引标记。
- `fsops_other.go`：类 Unix 原子重命名、父目录持久化与常规目录免索引校验。
- `acl_windows.go`：Windows NTFS 同句柄卷能力判定、防重解析点文件与幂等可继承目录 Protected DACL 收紧、宽权限检测与只读属性清除。
- `acl_other.go`：macOS / Linux 防符号链接句柄的文件 `0600` / 目录 `0700` 幂等权限收紧与宽权限检测。
- `tail.go`：按字节与行数上限读取单个或跨轮转（`.1` + 当前）日志尾部，并遮蔽敏感键值与本机用户名。
- `tail_unix.go`：macOS / Linux 不跟随符号链接（`O_NOFOLLOW`）的常规文件安全只读打开。
- `tail_windows.go`：Windows 拒绝重解析点的常规文件安全只读打开。
- `tail_other.go`：其他平台常规文件安全只读打开回退。

## 开发规范

- **原子落盘与私有权限**：所有持久化设置、受管书库元数据、预设与任务历史须经 `atomic.go` / `dir_replace.go` 原子落盘，并在替换前收紧权限（Unix `0600` / Windows Protected DACL），严禁直接截断覆写。
- **职责边界**：仅提供路径、权限与文件 I/O 原语（仅依赖标准库、`golang.org/x/sys` 与 `internal/redact`），不解析业务配置 schema。

## 验证

```bash
go test -race ./internal/storage/...
```
