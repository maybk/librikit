# `internal/settings`

管理 `~/.librikit/settings.json` 中的应用通用、外观与更新偏好，提供并发安全读写、严格字段校验与损坏自动备份恢复。

## 目录内容

- `settings.go`：设置数据结构、进程内修订号、默认值、`Patch` 局部合并与字段约束校验
- `store.go`：并发安全缓存、进程内单调修订号维护、原子持久化与损坏备份恢复
- `store_test.go`：默认值、更新往返、非法参数校验与损坏恢复测试
- `skipped_version_test.go`：跳过版本号归一化校验与进程内修订号不落盘守卫测试
