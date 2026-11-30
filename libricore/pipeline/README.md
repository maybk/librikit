# libricore/pipeline

内核唯一编排包，按固定九步顺序组合 `codec`、`textio`、`clean`、`outline`、`filter`、`split`、`merge`、`naming` 与 `publish`，保证预览与最终执行同源一致。

## 文件索引

- `inspect.go`：单文件与多文件合并打开入口（`Inspect` / `InspectMerge`）与首次识别装配。
- `session.go`：`Session` 生命周期、编码切换、重算、手动拆章重放、输入版本校验与校对签名。
- `recognition.go`：识别参数快照、清洗后识别缓存复用与原始节点 ID 保留。
- `chapters.go`：受管章节流式装配（`InspectChapters`）与零 I/O 元数据虚拟目录构建。
- `plan.go`：`PreviewPlan`、受管章节元数据快路径与共享计划构建器（串联清洗、校对、过滤、切分、命名与同源校验）。
- `preview.go`：原文区间/窗口读取、`PreviewOutput` 有界渲染预览与清洗文档缓存。
- `execute.go`：`Execute` 正式渲染与原子发布（含按实际文件名生成 Markdown 独立目录）。
- `helpers.go`：输出目录解析、命名批处理、层级汇总、过滤命中收集与清洗缓存键计算。
- `pipeline_test.go`、`chapters_test.go`、`preview_test.go`、`consistency_test.go`、`document_bench_test.go`：端到端一致性、章节快路径等价性、清洗缓存复用、冲突目录链接、确定性与大文件基准测试。

## 边界约定

- 仅被桌面层 `internal/session` 与 `internal/task`（及测试）调用；严禁引用 `librikit/internal/**` 或 Wails。
