# libricore/clean

可审计的文本清洗规则引擎，支持 10 条内置规则、3 类用户规则、硬换行合并启发式、只检测不修改的乱码评分与前后对比采样。

## 文件索引

- `rules.go`：内置规则元数据、`DefaultSpec()`、`Report`/`DiffSample` 数据结构与 `CompileRegex` 校验入口。
- `heuristics.go`：零宽/控制符/全半角/广告行处理、启发式硬换行合并与乱码行评分。
- `engine.go`：`Preview`（不落盘、大文件抽样）、`Apply`（无变化零复制、变更写缓存）与执行计划编译。
- `stages.go`：按固定规范顺序串联的四个清洗阶段与用户规则执行器。
- `clean_test.go`：幂等性、零误伤、硬换行恢复、乱码检出/误报率与模糊测试。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 `libricore/internal/regexguard`。
- 不直接导入 `libricore/outline`；通过 `Options.IsHeadingCandidate` 回调解耦标题候选判定。
