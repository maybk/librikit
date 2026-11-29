# 软件更新窗口组件 (`src/components/update`)

专用于独立更新窗口（`/#/updater`）的内容视图区块组件（L3）。

## 目录结构

- `UpdateAvailableSection.vue`：发现新版本阶段的版本对比、更新说明链接、跳过此版本与立即更新/手动下载操作区。
- `UpdateProgressSection.vue`：下载、校验、就绪安装与重启阶段的进度条、状态提示（含活跃任务自动暂停提示）及取消/安装重启操作区。

## 开发规范

- **展示组件定位**：组件仅消费 `UpdateViewModel` 与属性并向外抛出交互事件，不直接读写 Pinia Store 或操作窗口关闭。
