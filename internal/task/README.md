# internal/task

有界并发任务队列引擎：五态状态机（`queued`/`running`/`completed`/`failed`/`cancelled`）、1..4 动态并发、受管书籍冻结快照执行、先持久化 `tasks.json` 后广播、进度 200 ms 节流与重启中断恢复。

## 文件索引

- `model.go`：`Status`、`Kind`、`Record`（含 `BookID`）、`SubmitRequest`、`ExecutionSnapshot` 与 `ProgressEvent`。
- `queue.go`：`Manager` 提交、取消、重试、列表查询、活跃任务与快照目录查询、历史清理与可重试有序退出。
- `book_snapshot.go`：受管书籍导出快照目录加载与终态临时快照清理。
- `pause.go`：面向更新安装的可逆任务队列暂停与恢复门控（取消运行中 worker 并将未完成任务回退至 `queued` 持久化）。
- `worker.go`：后台调度循环、暂停重排处理、执行快照校验与持久化失败退避重试。
- `persistence.go`：有界流式 JSON 编解码、原子落盘、损坏/超限备份恢复及终态历史裁剪（上限 500）。
- `task_test.go`：并发执行、重启恢复 `task.interrupted`、重试与 50 文件批处理稳定性测试。
- `persistence_test.go`：保存失败回滚、超限历史备份恢复、执行快照冻结与输入变动拦截测试。
- `lifecycle_test.go`：基于虚拟时钟的重复启动幂等、退出重试与持久化退避等待测试。
- `pause_test.go`：更新暂停回退重排、重启续跑、用户取消保留与超时自动恢复测试。

## 边界约定

- 仅依赖 `libricore`、`libricore/pipeline`、`libricore/textio`、`libricore/outline/builtin`、`internal/storage`、`internal/apperr` 与标准库；严禁依赖 Wails 与 `internal/i18n`。
- 写入前先完成落盘再广播状态；单次提交保留产物落盘空间（16 MiB），历史读写上限为 64 MiB；损坏或超限文件自动带时间戳备份后恢复，权限/路径异常则保留原文件并上报错误。
