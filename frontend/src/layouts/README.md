# 桌面工作台布局 (`src/layouts`)

负责三端统一的桌面工作台外壳、自适应标题栏与主导航框架。

## 目录结构

- `WorkbenchLayout.vue`：工作台根布局容器，负责主工作台启动引导，组合顶部融合标题栏（含工作台 Tab 与专注阅读顶栏/主题同步）、左侧导航栏、`<RouterView>`、全局通知与全局右键菜单宿主。
- `UpdaterLayout.vue`：独立更新窗口（`/#/updater`）极简无边框根布局，提供三端拖拽区、非锁定态关闭按钮、Linux 细描边与全局通知。
- `WorkbenchChromeTabs.vue`：挂载在融合标题栏内的工作台单入口 Tab 切换器（「全部书籍」与活跃书签页及关闭按钮），支持保留后台会话自由回大厅。
- `DesktopChrome.vue`：三端自适应标题栏（macOS 原生红绿灯安全区留白、Windows 融合窗口控制按钮、Linux 原生装饰适配、侧栏折叠按钮及 `TopBarActions` 动作槽挂载点）。
- `AppSidebar.vue`：主导航侧边栏，按路由表分层渲染独立置顶主区（含工作台活跃会话提示点与切回记忆）、工具与管理分组、实时任务角标与底部设置入口。
- `windowRegions.ts`：定义窗口拖拽区（`--wails-draggable: drag`）与交互控件非拖拽区的内联样式辅助对象。

## 开发规范

- **导航单一事实源**：侧边栏菜单项、顺序、图标与顶栏页面标题统一从 `@/router` 读取，不在布局层重复维护导航列表或标题映射。
- **依赖约束**：窗口最小化、最大化、关闭与平台状态统一通过 `useDesktopWindowStore` 访问，严禁直接导入 `@/api/*`、`@bindings/*` 或 `@wailsio/runtime`。
