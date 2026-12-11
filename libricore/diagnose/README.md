# libricore/diagnose

纯 Go 离线确定性结构与质量诊断引擎（单一事实源），为 `libricore/pipeline` 与 `internal/library` 提供统一结构审计与定向正文探针。

## 目录结构

- `engine.go`：诊断主入口、输入输出契约、文档正文读回调、动作安全收口与排序去重。
- `stats.go`：目录风格判定、书籍长度画像与分段 LIS 序号主干建模。
- `book_checks.go`：整书健康检查（标题过稀/过密、超大前言与切规则建议）。
- `sequence_checks.go`：分段 LIS 序号缺号、乱序、重号、非卷重置、卷级缺号与层级跳变审计。
- `chapter_checks.go`：超大章节、内嵌目录簇、极短章、重名、疑似误判标题与标题型作者感言检查。
- `content_probes.go`：有界定向正文探针调度、增量快照复用与章节正文流扫描。
- `probe_scoring.go`：候选行打分、放宽强规则兜底、章内有序序列提取与孤立排版标题启发式。
- `author_note.go`：作者感言标题关键词与短章正文前段启发式判定。

## 边界约定

- 仅依赖标准库、`libricore`、`libricore/textio` 与 `libricore/outline`；严禁被 `libricore/outline` 反向依赖，严禁依赖 `librikit/internal/**` 或 Wails。
- 元数据审计与定向正文探针分层执行，探针受最大探查章数与单章字节上限约束。
