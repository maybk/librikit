# libricore/codec

格式读写接口（`Reader` / `Writer`）与全局注册表，支持 V1 的 `txt`/`md` 与 V2 的 `epub`/`docx` 即插即用。

## 文件与子目录索引

- `codec.go`：统一 `Reader`、`Writer`、`Stream`、`SegmentInput`、`BookMeta`、注册表查询与共享换行解析。
- `txt/`：纯文本读写实现（支持 UTF-8 / UTF-8 BOM / GB18030 / UTF-16LE、标题样式与 MD→TXT 剥离）。
- `md/`：Markdown 读写实现（`goldmark` AST 读入、动态层级映射、转义与文内/独立目录）。

## 边界约定

- 各子 codec（`txt/` 与 `md/`）之间严禁互相导入。
