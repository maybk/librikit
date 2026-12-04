# 路由页面视图 (`src/views`)

存放与路由表一一对应的顶层页面组件，负责页面级布局与业务模块编排。

## 目录结构

- `WorkbenchHubView.vue`：工作台书卡起始大厅页（`/workbench`），承载整页拖放、纯书卡网格、添加/编辑书籍弹窗与极简空态。
- `WorkbenchSessionView.vue`：单书三栏精校工作台页（`/workbench/session`），承接章节识别校对、三态正文视图与专注阅读模式、贴边可折叠步骤面板及流水线执行。
- `MergeView.vue`：多文件合并页，用于多文件排序、编码核对与合并会话装配。
- `BatchView.vue`：批量处理页，用于多文件统一套用配方并提交后台任务。
- `PresetsView.vue`：预设库页（`/presets/:tab`），管理规则、清洗方案、命名模板与配方预设。
- `TasksView.vue`：后台任务队列页，展示运行进度、完成结果、取消与重试操作。
- `SettingsView.vue`：设置分区容器，由左侧专用 `SettingsSidebar` 与右侧 `<RouterView>` 内容面板组成。
- `UpdaterView.vue`：独立更新窗口主视图（`/updater`），根据统一更新状态切换可用版本与下载安装进度区块。
- `settings/`：设置分区下的二级路由子页面目录。

## 开发规范

- **命名约定**：页面组件统一以 `*View.vue` 命名。
- **职责与行数**：页面只负责组合 Store、Composable 与业务子组件，单文件不超过 300 行（建议控制在 200 行以内）；复杂表单草稿下沉至 `composables/`，独立展示或弹窗区块拆分至 `components/<domain>/`。
- **依赖约束**：页面导航统一使用 Vue Router，严禁直接导入 `@/api/*`、`@runtime/*`、`@bindings/*` 或 `@wailsio/runtime`。
