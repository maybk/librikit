# 卡片基座 (`src/components/base/card`)

提供遵循同心圆角法则与单层光学阴影的桌面级卡片表面容器。

## 目录结构

- `AppCard.vue`：支持多态标签（`as` / `asChild`）、四档表面变体、内边距档位与 `active` 激活环的卡片容器。
- `variants.ts`：定义 `elevated`、`interactive`、`inset`、`divided` 四种表面变体及 `none` / `sm` / `md` / `lg` 内边距规格。

## 开发规范

- **单层表面**：`elevated`、`interactive` 与 `divided` 复用 `.surface-card*` 的单层光学微边环与阴影，避免额外叠加实线双边框；表单内嵌分组统一使用 `variant="inset"`。
