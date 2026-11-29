# 路由与导航表 (`src/router`)

维护 Vue Router Hash 路由实例与全局导航配置，作为导航与视图状态的唯一事实源。

## 目录结构

- `routes.ts`：定义主导航项、设置子页导航、应用路由表（含独立更新窗口 `/updater`）、设置路由名构造与路由元信息类型扩展。
- `index.ts`：创建 Hash 路由实例，在当前会话内记忆最近访问的主视图与设置子路由（忽略 `/updater`）。

## 开发规范

- **单一事实源**：主页面路由 `name` 与 `NavKey` 一一对应，设置子路由为 `/settings/:tab`；侧边栏高亮、顶栏标题（`meta.titleKey`）、快捷键（`Mod+1..5` / `Mod+,`）与宿主导航跳转均从当前路由派生，禁止另行维护视图切换状态。
- **按需加载**：首屏 `WorkbenchView` 使用静态导入，其余主视图与设置子视图统一使用动态 `import()` 懒加载。
- **依赖约束**：禁止导入 `stores/`、`api/`、`@bindings/*` 或 `@wailsio/runtime`。
