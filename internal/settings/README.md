# `internal/settings`

管理 `~/.librikit/config/settings.json` 中的应用通用、外观与更新偏好，提供并发安全读写、严格字段校验与损坏自动备份恢复。

## 目录结构

- `settings.go`：设置数据结构、进程内修订号、默认值、局部补丁合并与字段约束校验。
- `store.go`：并发安全缓存、进程内单调修订号维护、原子持久化与损坏备份恢复。
