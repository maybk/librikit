# 前端工作台源码 (`frontend/src`)

承载桌面工作台的视图、状态管理、领域逻辑、数据校验与宿主 API 适配实现。

## 目录结构

- `main.ts`：前端应用挂载入口。
- `App.vue`：根组件，按当前路由布局元数据异步挂载工作台壳层或独立更新窗口壳层。
- `vite-env.d.ts`：Vite 客户端环境类型声明。
- `router/`：客户端路由表与导航配置。
- `views/`：顶层路由页面与设置子页面。
- `components/`：按四层组件架构（`ui` 官方可升级原子层 -> `base` 桌面设计系统基座 -> `common` 跨领域复合组件 -> `<domain>` 业务域组件）组织的 UI 组件。
- `assets/`：经 Vite 打包的前端静态品牌资源。
- `layouts/`：三端融合标题栏、侧边导航栏与工作台布局壳层。
- `composables/`：跨组件交互逻辑与表单草稿编排。
- `stores/`：Pinia 状态模块，承接后端快照、增量事件流与状态写操作。
- `presentation/`：面向视图的展示文案、分类与时间格式化转换。
- `domain/`：与框架无关的纯业务规则与模型计算。
- `validate/`：基于 Valibot 的表单、导入配置与本地存储数据校验。
- `constants/`：语义色通道、语言、外观、更新阶段与发布地址等静态常量。
- `utils/`：字节/时间格式化、列表重排、语言解析与 DOM 辅助纯函数。
- `api/`：宿主能力端口契约及 Wails / Preview 双模适配器。
- `lib/`：`vue-i18n` 实例与样式类名合并工具。
- `locales/`：严格类型对齐的中英文双语词典。
- `styles/`：主题令牌、品牌色方案与全局样式。
- `types/`：按领域拆分的共享 TypeScript 类型定义。

## 开发规范

- **单向依赖**：视图与组件通过 `composables/` 与 `stores/` 访问数据，仅 `api/wails/` 允许调用 `@bindings` 与 `@wailsio/runtime`；组件严格遵循 `ui -> base -> common -> <domain>` 分层边界（由 `tests/architecture/architecture.spec.ts` 门禁守护）。
- **代码与多语言约束**：`.vue` 文件 `<= 300` 行，`.ts`/`.js`/`.mjs`/`.cjs` 源码 `<= 400` 行（豁免 `components/ui/`、`locales/`、`api/preview/fixtures/` 与 `*.d.ts`）；除 `locales/` 与预览夹具外禁止硬编码中文文案。
