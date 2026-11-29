# libricore/outline/builtin

内置章节识别规则的单一事实源（`go:embed` 静态嵌入，只读）。

## 文件索引

- `rules.json`：11 条自编内置章节识别规则（中文章/回/卷/部/节/话、特殊章、纯数字、英文章/部、装饰标题）。
- `builtin.go`：通过 `encoding/json/v2` 严格解析并提供 `Rules()` / `ByID()` 查询。

## 边界约定

- 仅依赖 `libricore` 与 Go 标准库。
- 所有内置规则均由本项目独立编写；Legado 仅在 `internal/preset` 做外部导入格式兼容，不拷贝其规则库。
