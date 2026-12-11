# libricore

LibriKit 纯 Go 章节感知长文本处理内核。严禁导入 `librikit/internal/**` 或 Wails，可独立复用并跨平台编译。

## 目录结构

- `doc.go`：内核包职责声明与依赖红线。
- `document.go`：输入来源、编码元信息、字节/行区间与文档统计模型。
- `outline.go`：章节目录树、层级、处置模型、编译单元与不变量校验。
- `recipe.go`：处理配方（识别 / 清洗 / 过滤 / 切分 / 输出）与静态校验。
- `diagnostic.go`：结构化诊断模型（作用域、来源、候选行与建议动作）与全量诊断码常量表。
- `errors.go`：内核结构化错误契约与稳定错误码。
- `internal/`：内核私有辅助子包（不对 `libricore` 外部暴露）。
- `textio/`：四级编码探测、流式转码缓存与 4096 行分块紧凑索引。
- `diff/`：零三方依赖的行级 Myers 差异计算、中文字符级行内高亮区间与按块确定性回退。
- `outline/`：章节识别、五维竞争打分、层级判定、漏章回扫、一致性去噪与处置编译。
- `diagnose/`：独立结构与质量诊断引擎（稳健离群统计、分段 LIS 序号审计、全书健康与定向章内探针）。
- `clean/`：可审计清洗规则引擎、硬换行合并启发式、乱码评分与差异采样。
- `filter/`：AND/OR 流式滑动窗口字面量与按行正则过滤。
- `split/`：五种切分模式纯数据规划与目标编码字节计数。
- `merge/`：多文件递归扫描、自然排序与流式合并。
- `codec/`：统一格式读写注册表及纯文本、Markdown 编解码实现。
- `naming/`：命名模板渲染与跨平台安全文件名清洗。
- `publish/`：基于 `os.Root` 沙箱的两阶段原子发布与同源保护。
- `pipeline/`：九步处理流水线唯一编排器（预览与执行同源）。
- `libritest/`：确定性语料生成器、F1 评估与协程泄漏测试辅助（仅测试用）。
- `testdata/`：离线公版书与误判边界回归语料集。

## 验证命令

```bash
go test -race ./libricore/...
go vet ./libricore/...
GOOS=darwin  GOARCH=arm64 go build -o /dev/null ./libricore/...
GOOS=windows GOARCH=amd64 go build -o /dev/null ./libricore/...
GOOS=linux   GOARCH=amd64 go build -o /dev/null ./libricore/...
```
