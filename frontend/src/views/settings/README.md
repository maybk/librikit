# 设置二级子页面 (`src/views/settings`)

承载设置页（`/settings/:tab`）下的三个二级路由子视图。

## 目录结构

- `GeneralView.vue`：通用设置子页，管理自动检查更新、关闭窗口、界面语言、默认配方、输出目录、冲突策略、并发任务数、调试日志与打开本地日志目录。
- `AppearanceView.vue`：外观设置子页，管理明暗外观模式、品牌主题色、专注阅读主题与阅读排版预览设置。
- `AboutView.vue`：关于子页，展示客户端版本、两阶段版本更新检查、配置与日志目录路径及开源仓库入口。

## 开发规范

- **职责边界**：通过 `useSettingsStore`、`useAppearanceStore` 与 `useSystemStore` 读写状态，复用 `components/settings/` 下的 `SettingCard` 与 `SettingRow` 保持视觉密度一致。
- **依赖约束**：禁止直接导入 `@/api/*`、`@bindings/*` 或 `@wailsio/runtime`。
