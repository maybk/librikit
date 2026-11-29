# 工作台领域纯函数 (`src/domain/workbench`)

与 Vue/Pinia 解耦的工作台核心计算逻辑，通过 `index.ts` 统一导出。

## 目录结构

- `defaults.ts`：默认配方与输出编码基线、内置清洗规则与预设新建草稿构造、文件名净化与命名模板示例渲染。
- `disposition.ts`：节点有效处置/标题/层级推导、悬空并入阻断校验与自然排序比较器。
- `diagnostics.ts`：诊断按错误码分组、前后诊断节点跳转与疑似误判节点收集。
- `outlineProjection.ts`：目录统计汇总、切分文件边界映射、并入归属提示、相邻章合并校验与手动插分标题建议。
- `index.ts`：对外唯一入口。
