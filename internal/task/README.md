# `internal/task`

有界并发任务队列引擎：五态状态机（`queued`/`running`/`completed`/`failed`/`cancelled`）、1..4 动态并发、受管书籍冻结快照执行、先持久化 `tasks.json` 后广播、进度 200 ms 节流与重启中断恢复。

## 目录结构

- `model.go`：任务状态、类型、记录、提交请求、执行快照与进度事件数据模型。
- `queue.go`：任务队列管理器，负责提交、取消、重试、列表查询、活跃任务与快照目录查询、历史清理及可重试有序退出。
- `book_snapshot.go`：受管书籍导出快照目录加载与终态临时快照清理。
- `pause.go`：面向更新安装的可逆任务队列暂停与恢复门控（取消运行中 worker 并将未完成任务回退至 `queued` 持久化）。
- `worker.go`：后台调度循环、暂停重排处理、执行快照校验与持久化失败退避重试。
- `persistence.go`：有界流式 JSON 编解码、原子落盘、损坏/超限备份恢复及终态历史裁剪（上限 500）。

## 边界约定

- 仅依赖 `libricore`、`libricore/pipeline`、`libricore/textio`、`libricore/outline/builtin`、`internal/storage`、`internal/apperr` 与标准库；严禁依赖 Wails 与 `internal/i18n`。
- 写入前先完成落盘再广播状态；单次提交保留产物落盘空间（16 MiB），历史读写上限为 64 MiB；损坏或超限文件自动带时间戳备份后恢复，权限/路径异常则保留原文件并上报错误。
