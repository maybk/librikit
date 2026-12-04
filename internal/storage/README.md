# 本地文件存储基础设施 (`internal/storage`)

统一管理 `~/.librikit` 数据目录路径、受管边界判定、布局加固、私有原子落盘、目录原子替换、损坏文件隔离、流式校验复制、三端权限收紧、防符号链接有界读取与跨轮转日志脱敏读取。

## 目录结构

- `paths.go`：`~/.librikit` 五域路径（`config/`、`books/`、`state/`、`tmp/run-<runId>/`、`logs/`）解析与受管路径标识符白名单校验。
- `boundary.go`：受管目录归属判定原语，递归解析已有祖先与悬空符号链接并按平台应用大小写折叠策略。
- `root.go`：启动期只读布局加固、受管目录逐级防链接创建、`tmp/` 按需初始化与 `CACHEDIR.TAG` 维护、受管私有文件写入及统一损坏/超限文件隔离。
- `bookmeta.go`：从本地文件名自动清洗书名、剥离常见网文噪音标签并提取作者的纯函数解析器。
- `output_dirs.go`：近期输出根目录（`state/output-dirs.json`，最多 20 条）的原子持久化存储与损坏备份恢复。
- `dir_replace.go`：基于 `state/journals/` WAL 与临界区备份的跨目录同卷原子替换、防越界自愈恢复与待恢复目标枚举。
- `filecopy.go`：防符号链接流式复制与摘要校验、私有暂存目录复制、同卷硬链接与跨卷分块拷贝回退。
- `atomic.go`：私有目录与防符号链接常规目录校验、`CACHEDIR.TAG` 幂等标记、原子文件落盘、常规文件有界读取及 UTF-8 BOM 剥离。
- `fsops_windows.go`：Windows 写穿原子替换、瞬时锁退避重试与防重解析点的数据目录免索引标记。
- `fsops_other.go`：类 Unix 原子重命名、父目录持久化与常规目录免索引校验。
- `acl_windows.go`：Windows NTFS 卷能力判定、防重解析点文件与可继承目录 Protected DACL 收紧及只读属性清除。
- `acl_other.go`：macOS / Linux 防符号链接句柄的文件 `0600` / 目录 `0700` 幂等权限收紧与宽权限检测。
- `tail.go`：按字节与行数上限读取单个或跨轮转（`.1` + 当前）日志尾部，并遮蔽敏感键值与本机用户名。
- `tail_unix.go`：macOS / Linux 不跟随符号链接（`O_NOFOLLOW`）的常规文件安全只读打开。
- `tail_windows.go`：Windows 拒绝重解析点的常规文件安全只读打开。
- `tail_other.go`：其他平台常规文件安全只读打开回退。

## 开发规范

- **原子落盘与私有权限**：受管目录与持久化数据须经统一受管布局与原子写原语逐级加固并落盘，在替换前收紧权限（Unix `0600` / Windows Protected DACL），严禁直接截断覆写或绕过存储层手工预建子域。
- **职责边界**：仅提供路径、权限与文件 I/O 原语（仅依赖标准库、`golang.org/x/sys` 与 `internal/redact`），不解析业务配置 schema。

## 验证

```bash
go test -race ./internal/storage/...
```
