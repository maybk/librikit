# libricore/filter

基于编译章节单元的 AND/OR 条件过滤子包，支持有界内存流式滑动窗口字面量匹配与按行安全正则匹配。

## 目录结构

- `filter.go`：章节条件过滤入口、空白归一化流式匹配与整词边界检查。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 `libricore/internal/regexguard`。
