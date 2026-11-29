# 浏览器预览模拟实现 (`src/api/preview`)

用于 `vp dev --mode preview` 离线界面调试与 Vitest 集成测试的内存端口实现，严禁被生产构建引入。

## 目录结构

- `settings.ts`、`system.ts`、`update.ts`、`window.ts`、`workbench.ts`、`workbenchRecent.ts`、`workbenchRead.ts`、`workbenchPlan.ts`、`merge.ts`、`tasks.ts`、`presets.ts`：各领域端口、书单元数据、有界读取与切分预览的纯内存模拟实现与测试重置入口。
- `fixtures/`：预览与测试使用的中文样例书籍文本、目录树、诊断与内置预设夹具。
