# Wails 桌面适配实现 (`src/api/wails`)

通过 `@bindings/*` 与 `@wailsio/runtime` 实现各领域端口契约，仅在 Wails 正式构建中引入。

## 目录结构

- `events.ts`：前后端 Wails 事件名常量表（与生成绑定静态对齐）。
- `settings.ts`：应用通用与外观设置端口的 Wails 适配器实现。
- `system.ts`：系统信息、原生对话框、剪贴板、路径打开与外部链接端口的 Wails 适配器实现。
- `update.ts`：版本检查、下载安装与状态事件订阅端口的 Wails 适配器实现。
- `window.ts`：桌面窗口控制与运行平台探测端口的 Wails 适配器实现。
- `workbench.ts`：受管书库、章节读写编辑、结构调整、清洗、规划预览与导出端口的 Wails 适配器实现。
- `merge.ts`：多文件扫描、预览与合并入库端口的 Wails 适配器实现。
- `tasks.ts`：任务队列查询、提交、取消、重试与清理端口的 Wails 适配器实现。
- `presets.ts`：四类预设管理、规则测试与导入导出端口的 Wails 适配器实现。
- `mappers/`：生成绑定 DTO 与前端稳定领域类型之间的双向映射器。
