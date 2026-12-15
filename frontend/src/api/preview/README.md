# 浏览器预览模拟实现 (`src/api/preview`)

用于 `vp dev --mode preview` 离线界面调试与 Vitest 集成测试的内存端口实现。

## 目录结构

- `settings.ts`：应用通用与外观设置的内存读写及测试重置模拟。
- `system.ts`：系统信息、文件/目录选择、剪贴板、路径打开、拖放/导航事件与外部仓库打开模拟。
- `update.ts`：版本更新检查、下载与应用状态的离线模拟。
- `window.ts`：窗口状态控制与运行平台探测的浏览器模拟。
- `workbench.ts`：受管书库与单书工作台端口总装配及测试状态重置入口。
- `workbenchChapter.ts`：单章分页预览、受限编辑加载、正文保存、续读位置读写、改名调级与差异还原模拟。
- `previewDiff.ts`：受管章节正文基线差异计算与按块撤回的轻量实现。
- `workbenchStructure.ts`：行内拆章、相邻合章、并入上下章、回收站与重识别模拟。
- `workbenchClean.ts`：全书清洗预览、差异样本采集与应用落盘模拟。
- `workbenchDiagnostics.ts`：基于当前活跃目录实时刷新诊断、目录风格与序号的模拟实现。
- `workbenchPlan.ts`：章节过滤、切分规划、输出文件预览与模拟导出任务构造。
- `workbenchSearch.ts`：全书与单章只读搜索模拟。
- `workbenchReplace.ts`：全书、单章与单条搜索替换（含基线保留与空标题保护）模拟。
- `merge.ts`：多文件扫描、编码预览与合并入库模拟。
- `tasks.ts`：任务队列、状态流转与导出任务记录模拟。
- `presets.ts`：四类预设的增删改查、规则测试与导入导出模拟。
- `fixtures/`：预览与集成测试使用的受管样例书籍、正文、诊断与内置预设夹具。

## 边界约定

- 仅用于预览开发模式与前端测试，严禁被生产构建或 Wails 适配器引入。
- 不依赖 `stores/`、`composables/`、`components/`、`views/` 或 `presentation/`。
