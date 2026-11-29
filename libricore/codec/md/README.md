# libricore/codec/md

Markdown 格式读写器，基于 `goldmark` 提取 ATX/Setext 标题提示，渲染时按全书实际结构动态映射 `#` 层级、自动转义正文行首语法并支持文内目录与独立目录文件。

## 文件索引

- `md.go`：`Codec` 注册、`ExtractHeadingHints`、`ComputeHeadingDepthMap`、`Write` 与 `EscapeLeadingSyntax`。
- `toc.go`：文内目录与独立目录文件（支持按卷子目录路径转义与卷分组）生成。
- `md_test.go`：动态层级映射快照、正文语法转义后 `goldmark` 回解析校验与跨目录独立目录测试。

## 边界约定

- 严禁导入 `libricore/codec/txt` 或 `libricore/outline`。
- 完整 AST 标题解析上限为 64 MiB 规范化正文与 100 万逻辑行，超限时返回结构化错误。
