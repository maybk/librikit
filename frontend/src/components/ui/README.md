# 基础 UI 控件 (`src/components/ui`)

由 `shadcn-vue` 官方 CLI 生成并同步的底层原子控件目录（L0，配置定义于 `frontend/components.json`，底层基于 `reka-ui`）。

## 目录结构

- `alert-dialog/`：模态确认对话框控件。
- `button/`：按钮控件。
- `dialog/`：模态弹窗控件。
- `dropdown-menu/`：下拉菜单控件。
- `input/`：单行文本输入框控件。
- `label/`：表单标签控件。
- `select/`：下拉选择器控件。
- `tabs/`：标签页切换控件。
- `textarea/`：多行文本输入框控件。
- `tooltip/`：文字提示控件。

## 开发规范

- **官方 CLI 同步**：新增或升级控件在 `frontend/` 目录通过 `pnpm dlx shadcn-vue@latest add <component> --yes --overwrite` 同步；若上游注册表生成 `from 'cn'` 或向 `src/styles/index.css` 注入外部字体，保持 `from '@/lib/utils'` 统一导入并还原全局样式入口。
- **零业务定制**：严禁在 `ui/` 内掺杂业务样式、领域逻辑或多语言词条；桌面视觉收口放入 `src/components/base/`，跨业务复合封装放入 `src/components/common/`。
- **依赖约束**：仅允许依赖 `@/lib/utils`、同级 `@/components/ui/*` 及第三方基础 UI 库（由 `tests/architecture/architecture.spec.ts` 校验）。
