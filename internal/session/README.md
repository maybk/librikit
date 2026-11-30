# `internal/session`

受管书籍按需计算缓存模块，负责将 `internal/library` 中的当前受管书籍按 `bookID + bookRevision` 懒装配为 `libricore/pipeline.Session`，提供 LRU 容量控制、空闲淘汰与按计算域取消合并，不持有持久化事实、不依赖 Wails。

## 目录结构

- `session.go`：缓存管理器、零 I/O 规划/预检快路径、按修订自动重装、输出预览及会话失效关闭。
- `lifecycle.go`：LRU 容量控制、按需空闲 TTL 定时回收与锁外资源释放。
- `session_test.go`：规划/输出预览、修订刷新与导出预检单测。
- `lifecycle_test.go`：LRU 淘汰、TTL 回收与并发失效竞态单测。
