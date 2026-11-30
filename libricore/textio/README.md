# libricore/textio

编码检测、流式转码规范化与 4096 行分块紧凑索引子包。

## 文件索引

- `charset.go`：字符集规范名映射、`GBK`/`GB2312` 升级 `GB18030` 策略与编解码器工厂。
- `detect.go`：四级编码检测（BOM → 流式严格 UTF-8 → 三段 64 KB 抽样 `chardet` → 混乱度复核与回退）。
- `index.go`：16 字节 `lineEntry` 分块行索引与 UTF-8 单遍校验建索引实现。
- `document.go`：`Document` 打开、自动/手动编码分派、区间元信息与生命周期清理。
- `reader.go`：源文件变更校验、索引短读检测、大缓冲顺序行读取、按需有界读取与流式拷贝。
- `version.go`：普通源文件元信息版本快照的采集与变更校验。
- `window.go`：整行对齐的双向窗口分页读取（`ReadWindow`）与零缓存前段快速预览（`PreviewHead`）。
- `transcode.go`：非 UTF-8 源文件一次性流式转码与缓存建索引。
- `textio_test.go`、`window_test.go`：编码检测、行索引边界、源文件截断检测、窗口分页、前段快速预览与缓存生命周期测试。

## 边界约定

- 仅依赖 `libricore`、标准库、`golang.org/x/text` 与 `github.com/wlynxg/chardet`。
- 单文件默认上限为 2 GiB 与 800 万逻辑行，调用方可按格式收紧边界。
- 原地索引绑定打开时的源文件身份、体积与修改时间，检测到变更时拒绝继续读取并提示重开。
- 原地打开的 UTF-8 源文件在 `Close()` 时永不删除；非 UTF-8 转码缓存由调用方提供目录并在 `Close()` 时清理。
