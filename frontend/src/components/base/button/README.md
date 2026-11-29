# 按钮基座 (`src/components/base/button`)

提供 LibriKit 桌面端统一的按钮尺寸标尺（标准 `h-9`、工具栏紧凑 `h-8`、行内辅助 `h-7`）、语义变体与微按压反馈。

## 目录结构

- `AppButton.vue`：基于 `reka-ui` `Primitive` 的多态按钮组件（支持 `as` 与 `asChild`）。
- `variants.ts`：基于 `class-variance-authority` 定义的按钮变体（`default` / `destructive` / `outline` / `secondary` / `ghost` / `link`）与尺寸规格。

## 开发规范

- **标签清晰优先**：页面级主操作（如添加代理、添加规则、新建配置）应携带图标与明确文本标签；纯图标 `size="icon*"` 仅用于工具栏次要开关或行内操作且必须声明 `aria-label`。
