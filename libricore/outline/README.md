# libricore/outline

章节标题识别、多规则五维竞争打分、层级判定、LIS 漏章回扫、置信度去噪与处置编译子包。

## 目录结构

- `builtin/`：13 条内置章节识别规则（`go:embed` 单一事实源）。
- `numeral.go`：阿拉伯/全角/中文大小写/罗马数字/英文词（1..99）数字解析原语。
- `ordinal.go`：标题语境序号、合章区间、小数插章与分部标记提取。
- `skeleton.go`：标题前缀/后缀骨架提取（兼容合章、小数插章与 `#` 前缀）。
- `candidate.go`：零宽剥离、快速候选行筛选、纯数字/纯中文数字与内置噪声排除表。
- `rule.go`：`*` 简易模板编译、规则编译、只读并发安全探针规则池与展示标题清洗。
- `sequence.go`：LIS 主干算法、连续递增序列筛选与自推导骨架候选生成。
- `score.go`：五维结构打分、稳健长度离群画像与超长块局部子切分评分。
- `hierarchy.go`：主规则与辅助层级叠加、结构风格判定与特殊章自适应层级。
- `hunt.go`：LIS 驱动缺号回扫（多规则兜底）与稳健超长章节二次切分。
- `denoise.go`：夹心异构标题置信度降权（结构审计统一交由 `libricore/diagnose`）。
- `compile.go`：四种处置（保留/排除/并入上一章/并入下一章）编译为升序多区间章节单元。
- `manual.go`：手动章节断点校验、确定性重放（`manual:split`）与 `full_text` 拆分后结构重建。
- `builder.go`：复用缓冲区的单遍候选扫描、原生标题提示装配、节点构建与诊断归属回填。
- `recognize.go`：章节识别主入口与多规则竞争主流程编排。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio`、`libricore/outline/builtin` 与 `libricore/internal/regexguard`；不反向依赖 `libricore/diagnose`。
- 识别过程只产出过程事实诊断（`no_heading` / `low_structure_score` / `recovered`），不自动删除任何源文本。
