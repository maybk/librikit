# 全局样式与设计变量 (`src/styles`)

维护全局设计变量（Design Tokens）、基础重置样式与语义工具类。

## 目录结构

- `index.css`：样式总入口，定义 Tailwind CSS v4 与样式模块的导入顺序。
- `base.css`：全局基础重置、字体栈、选区与滚动条样式。
- `utilities.css`：窗口拖拽区、卡片与语义表面（`.surface-card` / `.surface-card-interactive` / `.surface-tone-*`）、内嵌槽位（`.surface-inset`）、行内搜索高亮（`.search-mark*`）、状态呼吸晕环（`.status-halo`）、拖拽态、折叠与提示叠卡过渡（`.notice-*` / `.collapse-section-*`）、弹窗细滚动条（`.dialog-scroll-body`）及主题切换过渡抑制类。
- `tokens/`：基础色阶、品牌强调色（`kit` / `pine` / `ink`）、语义色、空间几何（`--desktop-chrome-*` / `--layout-*`）、阅读排版变量（`--reading-*`）、圆角阴影与 Tailwind `@theme inline` 映射。

## 开发规范

- **语义变量优先**：颜色、圆角、阴影与边框统一使用 `tokens/` 中定义的语义变量（如 `bg-surface-1`、`text-muted-foreground`），避免在组件中硬编码色值。
- **主题机制**：明暗模式通过根节点 `.dark` 类切换，品牌强调色通过 `html[data-accent]` 属性切换。
- **品牌色分工**：实心填充使用 `bg-primary` 与 `text-primary-foreground`；表面上的品牌文字、图标与指示元素统一使用 `tone-brand-*`（禁止裸用 `text-primary`），保障明暗双模式对比度。
