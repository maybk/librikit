# libricore/filter

基于编译章节单元的 AND/OR 条件过滤子包，支持有界内存流式滑动窗口字面量匹配与按行安全正则匹配。

## 文件索引

- `filter.go`：`Evaluate` 过滤入口、空白归一化流式匹配与整词边界检查。
- `filter_test.go`：AND/OR、范围（标题/正文/全部）、大小写、整词、正则与空结果测试。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 `libricore/internal/regexguard`。
