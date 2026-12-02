# libricore/codec/txt

纯文本（TXT）格式读写器，支持多输出编码（`UTF-8` / `UTF-8 BOM` / `GB18030` / `UTF-16LE`）、换行符切换、标题样式规范化与 Markdown 转纯文本语法剥离。

## 目录结构

- `txt.go`：纯文本编解码注册、流式读取打开与多编码写出实现。

## 边界约定

- 严禁导入 `libricore/codec/md`。
