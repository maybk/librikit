# 设置页组件 (`src/components/settings`)

提供设置分区的专用左侧二级导航栏、统一分组卡片与左右对齐设置项容器。

## 目录结构

- `SettingsSidebar.vue`：设置分区专用左侧垂直导航栏，支持折叠态、一键返回主工作台与二级路由切换。
- `SettingCard.vue`：设置分组卡片容器，基于 `AppCard variant="divided"` 渲染光学阴影表面与行间细分隔线。
- `SettingRow.vue`：单条设置项左右对齐行容器，左侧展示标题与说明，右侧承载表单控件。
- `UpdateCheckButton.vue`：关于页七态版本更新动作按钮，承载检查更新、原地已是最新确认态以及唤起独立更新窗口入口。

## 开发规范

- **布局统一**：`views/settings/` 下的所有设置子页面统一使用 `SettingCard` 与 `SettingRow` 组织表单项，主标题统一由顶栏 `DesktopChrome` 展示，不在内容区重复堆叠页面标题。
