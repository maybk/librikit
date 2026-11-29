# 基础设施初始化 (`src/lib`)

存放第三方基础设施的轻量初始化封装。

## 目录结构

- `utils.ts`：`shadcn-vue` 约定的 `cn()` 样式类名合并函数（基于 `clsx` 与 `tailwind-merge`）。
- `i18n.ts`：`vue-i18n` 实例初始化、系统语言偏好解析、运行期语言切换与全局 `t()` 翻译入口。

## 开发规范

- **路径稳定**：保持 `@/lib/utils` 与 `@/lib/i18n` 导出签名稳定，以兼容 `shadcn-vue` 组件与全局多语言调用。
- **职责收敛**：本目录不再新增业务文件；通用纯函数放入 `utils/`，领域规则放入 `domain/`，表单校验放入 `validate/`，响应式逻辑放入 `composables/`。
