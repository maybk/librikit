# Wails 桌面适配实现 (`src/api/wails`)

通过 `@bindings/*` 与 `@wailsio/runtime` 实现各领域端口契约，仅在 Wails 正式构建中引入。

## 目录结构

- `events.ts`：前后端 Wails 事件名常量表（与生成绑定静态对齐）。
- `settings.ts`、`system.ts`、`update.ts`、`window.ts`、`workbench.ts`、`merge.ts`、`tasks.ts`、`presets.ts`：各领域端口的 Wails 适配器实现。
- `mappers/`：生成绑定 DTO 与前端稳定领域类型之间的双向映射器。
