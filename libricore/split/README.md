# libricore/split

五种切分模式（不切分 / 按大小 / 智能聚合 / 逐章·卷·部 / 每 N 章）的纯数据规划器，不执行任何写盘操作。

## 文件索引

- `model.go`：`Plan`/`Segment`/`Heading` 模型与基于目标输出编码/换行符的精确字节计数器。
- `context.go`：部/卷祖先上下文追踪、纯容器卷标判定、短标题标签提取与序号汇总。
- `chapter.go`：逐章/卷/部与每 N 章切分规划（支持独立前言与按卷边界分组）。
- `size.go`：按字节上限切分区间，优先行尾切分、单行超限退化至合法 UTF-8 字符边界。
- `planner.go`：`Build` 主入口、不切分、按体积与智能按章聚合规划。
- `split_test.go`：五种模式字节守恒、多卷重置章号、独立前言与非 UTF-8（GB18030 / UTF-16LE）精确计量测试与基准。

## 边界约定

- 仅依赖 `libricore`、`libricore/textio` 与 `golang.org/x/text/encoding`。
