# 浏览器预览模拟实现 (`src/api/preview`)

用于 `vp dev --mode preview` 离线界面调试与 Vitest 集成测试的内存端口实现，严禁被生产构建引入。

## 目录结构

- `settings.ts`、`system.ts`、`update.ts`、`window.ts`、`workbench.ts`、`workbenchChapter.ts`、`previewDiff.ts`、`workbenchStructure.ts`、`workbenchClean.ts`、`workbenchDiagnostics.ts`、`workbenchPlan.ts`、`merge.ts`、`tasks.ts`、`presets.ts`：各领域端口、受管书库、按章编辑、基线差异与按块/整章还原、拆并删章回收站、全书清洗、实时诊断刷新与切分预览的纯内存模拟实现与测试重置入口。
- `fixtures/`：预览与测试使用的受管样例书籍、章节正文、诊断与内置预设夹具。
