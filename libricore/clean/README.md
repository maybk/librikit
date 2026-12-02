# libricore/clean

可审计的文本清洗规则引擎，支持 10 条内置规则、3 类用户规则、硬换行合并启发式、只检测不修改的乱码评分与前后对比采样。

## 目录结构

- `rules.go`：内置清洗规则元数据、默认方案构造、清洗报告/差异样本模型与正则校验入口。
- `heuristics.go`：零宽/控制符/全半角/广告行处理、启发式硬换行合并与乱码行评分。
- `engine.go`：非破坏预览抽样、文档与按行清洗应用（无变化零复制、变更写缓存）及执行计划编译。
- `stages.go`：按固定规范顺序串联的四个清洗阶段与用户规则执行器。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 `libricore/internal/regexguard`。
- 不直接导入 `libricore/outline`；通过外部回调解耦标题候选行判定。
