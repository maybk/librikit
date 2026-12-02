# libricore/codec

格式读写接口与全局注册表，支持纯文本、Markdown 及后续扩展格式即插即用。

## 目录结构

- `codec.go`：格式读写抽象契约、文档流与分段输入模型、注册表查询及共享换行解析。
- `txt/`：纯文本读写实现（支持 UTF-8 / UTF-8 BOM / GB18030 / UTF-16LE、标题样式与 Markdown 语法剥离）。
- `md/`：Markdown 读写实现（`goldmark` AST 读入、动态层级映射、转义与文内/独立目录）。

## 边界约定

- 各子 codec（`txt/` 与 `md/`）之间严禁互相导入。
