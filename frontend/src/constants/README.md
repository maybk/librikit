# 静态常量与枚举元数据 (`src/constants`)

集中维护业务枚举注册表、静态展示元数据与全局常量。

## 目录结构

- `appearance.ts`：主题模式（`light` / `dark` / `system`）与品牌强调色（`kit` / `pine` / `ink`）注册表及默认值。
- `bookGenres.ts`：工作台单级书籍题材分类 ID 元组与类型守卫。
- `desktop.ts`：桌面平台标识、原生非客户区控制字面量元组与顶栏动作挂载点 ID 常量。
- `language.ts`：支持语言代码（`zh-CN` / `en-US`）、语言偏好选项与默认回退语言。
- `reading.ts`：专注阅读主题元数据、排版枚举常量与度量映射。
- `releases.ts`：官方 GitHub 仓库与 Release 页面地址常量及校验提取函数。
- `storage.ts`：前端 `localStorage` 持久化键名常量。
- `system.ts`：默认数据目录展示路径常量。
- `tone.ts`：六种语义色调定义及其 Tailwind 样式映射表。
- `update.ts`：应用更新十态阶段、下载安装进度阶段与已是最新反馈时长常量。

## 开发规范

- **命名与导出**：常量统一使用 `UPPER_SNAKE_CASE`，调用方按具体文件直接导入（如 `@/constants/tone`），不设汇总重导出入口。
- **元数据格式**：枚举展示元数据只保存语义色 `tone` 与词条键 `labelKey`（渲染时组合 `TONE_CLASSES[meta.tone]` 与 `t(meta.labelKey)`），严禁使用 `get label()` 访问器或预拼 `badgeClass` / `textClass` / `pillClass` 样式字段。
- **单一派生源**：可枚举联合类型与 Valibot Schema 优先从本目录的 `as const` 元组派生，避免在 `types/` 和 `validate/` 中重复手写字面量列表。
- **纯度约束**：仅存放纯静态数据与纯字符串守卫，严禁依赖 Vue、Pinia、Router、Store、API 或 `lib/i18n`。
