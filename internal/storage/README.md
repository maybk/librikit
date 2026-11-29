# 本地文件存储基础设施 (`internal/storage`)

统一管理 `~/.librikit` 数据目录路径、私有原子落盘、三端文件权限收紧、防符号链接有界读取与跨轮转日志脱敏读取。

## 目录结构

- `paths.go`：应用数据目录、设置、最近记录、任务历史、预设方案、缓存与日志文件路径解析。
- `bookmeta.go`：从本地文件名自动清洗书名、剥离常见网文噪音标签并提取作者的纯函数解析器。
- `recent.go`：版本化的最近书籍记录（最多 12 条，含书名/作者/题材元数据、嵌套结构摘要与原地更新）与近期输出根目录（最多 20 条）的原子持久化存储。
- `atomic.go`：同目录临时文件原子写入（支持流式生成、私有落盘与重命名前权限收紧）、防符号链接常规文件打开与有界读取，以及 UTF-8 BOM 剥离。
- `acl_windows.go`：Windows NTFS 同句柄卷能力判定、防重解析点 Protected DACL 收紧、宽权限检测与只读属性清除。
- `acl_other.go`：macOS / Linux 基于防符号链接句柄的 `0600` 权限收紧与宽权限检测。
- `tail.go`：按字节与行数上限读取单个或跨轮转（`.1` + 当前）日志尾部，并遮蔽敏感键值与本机用户名。
- `tail_unix.go`：macOS / Linux 不跟随符号链接（`O_NOFOLLOW`）的常规文件安全只读打开。
- `tail_windows.go`：Windows 拒绝重解析点的常规文件安全只读打开。
- `tail_other.go`：其他平台常规文件安全只读打开回退。

## 开发规范

- **原子落盘与私有权限**：所有持久化设置、预设与任务历史须经 `atomic.go` 原子落盘，并在替换前收紧权限（Unix `0600` / Windows Protected DACL），严禁直接截断覆写。
- **职责边界**：仅提供路径、权限与文件 I/O 原语（仅依赖标准库、`golang.org/x/sys` 与 `internal/redact`），不解析业务配置 schema。

## 验证

```bash
go test -race ./internal/storage/...
```
