# libricore/merge

多文件/文件夹递归扫描、自然排序与流式合并子包。

## 文件索引

- `merge.go`：`Scan`、`NaturalCompare` 与 `Build`（合并为统一 `textio.Document` 进入工作台流水线）。
- `merge_test.go`：自然排序、递归扫描与标题注入合并测试。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 Go 标准库。
