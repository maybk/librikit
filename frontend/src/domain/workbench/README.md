# 工作台领域纯函数 (`src/domain/workbench`)

与 Vue/Pinia 解耦的工作台核心计算逻辑，通过 `index.ts` 统一导出。

## 目录结构

- `defaults.ts`：默认配方与输出编码基线、内置清洗规则与预设新建草稿构造、文件名净化与命名模板示例渲染。
- `diagnostics.ts`：诊断按错误码分组、前后诊断章节跳转与疑似误判章节收集。
- `outlineProjection.ts`：目录章节汇总统计、切分文件边界映射、相邻章合并校验、手动拆章标题建议与自然排序比较器。
- `searchHighlight.ts`：字面量与正则搜索匹配器编译、章内内存扫描与纯文本高亮切片。
- `index.ts`：对外唯一入口。
