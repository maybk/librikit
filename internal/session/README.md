# internal/session

工作台与合并页预览会话管理器，提供 LRU≤3 容量控制、15 分钟空闲回收、修订号单调递增、锁外耗时重算、同类计算取消合并与行号锚点编辑保留。

## 文件索引

- `session.go`：`Manager`、`Snapshot`、`ExecutePayload`、会话打开/重算/换编码与按计算域取消控制。
- `edits.go`：节点处置更新、标题/层级编辑与手动章节断点新增/撤销。
- `preview.go`：清洗预览、输出计划预览、渲染输出文件预览与原文区间/窗口分页读取。
- `lifecycle.go`：会话注册、LRU 与空闲过期锁外清理、快照构造及重识别行号锚点编辑映射。
- `session_test.go`：LRU 淘汰、修订号递增、手动断点与重算保留用户编辑测试。
- `lifecycle_test.go`：空闲 TTL 淘汰与并发重算、读取及关闭竞态测试。

## 边界约定

- 仅依赖 `libricore`、`libricore/pipeline`、`internal/apperr` 与标准库；严禁导入 Wails 或 `internal/i18n`。
