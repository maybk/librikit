# LibriKit 前端开发规则

## 模块边界

- `src/main.ts` 注册 Pinia、Vue Router 与 `vue-i18n`，待路由就绪后挂载 `#app`；`src/App.vue` 仅按当前路由 `meta.layout` 异步切换 `WorkbenchLayout` 或 `UpdaterLayout`。
- `src/router/` 是导航的唯一事实源：侧栏导航、窗口标题、快捷键与托盘跳转均从路由表派生；`/updater` 路由专供独立更新窗口，不污染主界面会话记忆。
- `src/layouts/` 维护桌面工作台壳层（`WorkbenchLayout`、`DesktopChrome`、`AppSidebar`）、独立更新窗口壳层（`UpdaterLayout`）与窗口命中样式（`windowRegions.ts`）。
- `src/views/` 负责页面编排；领域子组件与弹窗放 `src/components/<domain>/`，跨领域复合组件放 `src/components/common/`，无业务/无词典设计系统基座放 `src/components/base/`，`shadcn-vue` 官方可升级原子控件放 `src/components/ui/`。
- `src/composables/` 维护与组件生命周期绑定的有状态组合式函数与交互逻辑。
- `src/stores/`（基于 Pinia）是共享响应式状态的唯一所有者；视图、组件、布局与 Composable 不得直接调用 `src/api/*`、`@bindings/*` 或 `@wailsio/runtime`。
- `src/api/` 定义统一端口契约（`ports.ts`）与导出入口，并在构建期通过 `@runtime/*` 静态切换桌面实现（`src/api/wails/`）与预览实现（`src/api/preview/`）。
- `src/domain/`、`src/utils/`、`src/validate/`、`src/constants/` 为无框架依赖的纯模块，禁止依赖 Vue、Pinia、Router、Store 或 API。
- `src/presentation/` 负责未知异常兜底、更新进度与相对时间的展示转换，并直接透传后端已本地化的出站错误提示。
- `src/types/` 只放共享领域类型，使用 `import type`；`src/locales/` 按领域模块维护前端独立的中英文界面词典（`zh-CN/`、`en-US/`），通过 `MessageSchema` 约束键值一致，严禁跨出 `frontend/` 引用后端目录；`src/lib/` 仅保留 `utils.ts`（`cn()`）与 `i18n.ts`。
- `src/styles/`（入口 `src/styles/index.css`）维护语义颜色 token、字号标尺与平台顶栏几何常量；优先复用语义类，不在模板中散落硬编码色值。

## 编码与命名规范

- **文件与导出命名**：页面视图 `*View.vue`，弹窗 `*Dialog.vue`，抽屉 `*Sheet.vue`，列表行 `*Row.vue`；Pinia Store 为 `use*Store.ts`（Setup 写法，ID 使用 `kebab-case`）；组合式函数为 `use*.ts`；API 单例为 `*Api`，DTO 映射函数为 `normalize*` / `toNative*`；校验 Schema 为 `*Schema` 与 `validate*` / `parse*`；静态常量使用 `UPPER_SNAKE_CASE`。
- **Vue 与类型约束**：组件统一使用 `<script setup lang="ts">`、`defineModel()` 与 `useTemplateRef()`；严禁使用 `createGlobalState`、`as unknown as`、手写 `Raw*` 接口、`get label()` 访问器或预拼 `badgeClass`/`textClass`/`pillClass` 字段。
- **文件行数与拆分边界**：仅对下列文件设行数上限：`src/` 下 `.vue` `<= 300` 行，`src/` 与 `config/` 下 `.ts`/`.js`/`.mjs`/`.cjs` `<= 400` 行，`tests/` 下同类脚本 `<= 800` 行（豁免 `src/components/ui/`、`src/locales/`、`src/api/preview/fixtures/`、`tests/fixtures/` 与 `*.d.ts`；其余目录与后缀不限）。超限时 `.vue` 优先抽 Composable 或领域子组件（高频列表行不拆多层空壳），测试按场景拆分并将大夹具迁入 `tests/fixtures/`；禁止删注释、压行或使用无语义命名（如 `extra.spec.ts`、`*-2.ts`）。
- **多语言与枚举元数据**：业务源码（除 `locales/` 与预览夹具外）禁止硬编码中文字符；静态元数据仅保存 `tone` 与 `labelKey`，校验失败统一返回词条 key。

## 状态与交互

1. 后端是设置、更新状态、会话数据与后台任务的唯一事实源；前端按需订阅 Wails 事件（`settings:changed`、`update:state`、`app:navigate`、`window:files-dropped`），不轮询后台状态或复制远端状态。
2. 表单、弹窗和设置使用独立草稿（draft）或乐观更新并支持失败回滚；取消或关闭操作不得污染已提交状态，保存后以后端返回值为准。
3. 业务弹窗统一使用 `src/components/common/` 下的 `AppDialog.vue` 或 `ConfirmDialog.vue`（通用弹窗基于 `base/App*DialogContent` 封装），通过显式 `size`（`sm | md | lg | xl`）锁定响应式宽度；右侧详情抽屉统一基于 `DetailSheet.vue` 封装。
4. 后端出站错误在保留结构化 `code` 的同时由后端直接返回本地化文案；操作反馈统一经 `useNoticeStore`，禁用浏览器原生 `alert / confirm / prompt`。

## Wails 与 Preview 边界

- 禁止手工修改 `bindings/`；Go `internal/api` 契约变更后在仓库根目录执行 `wails3 generate bindings -clean=true -ts -i` 重新生成。
- 客户端模式由 `config/client-mode.ts` 在构建期 Fail-Closed 校验：`development`（`wails3 dev`）与 `production`（`wails3 build`）固定绑定 `src/api/wails/*`，仅 `pnpm run dev:preview` 与单元测试绑定 `src/api/preview/*`。
- 两套适配器不互相引用；正式构建排除预览数据，浏览器预览不依赖 Wails runtime 或生成绑定，调用失败不切换实现。
- Wails 事件订阅（`settings:changed`、`update:state`、`app:navigate`、`window:files-dropped`、窗口焦点/最大化/全屏）必须返回并调用清理函数，避免重复监听。

## 测试

- 测试按分层存放于 `tests/{architecture,unit,api,stores,composables,components,views}/`，不把测试文件混入 `src/`。
- `unit` 项目运行纯函数与静态架构门禁；`integration` 项目通过 `tests/setup.ts` 自动创建/释放 Pinia、重置预览状态与路由，并管理事件订阅清理。
- 优先按用户可见文案、`data-testid` 与交互行为断言；修复缺陷先补失败用例。

## 常用命令

在 `frontend/` 目录执行（未安装全局 `vp` 时加 `pnpm exec` 前缀）：

```bash
vp check
vp test run
vp run build
```

浏览器预览调试执行 `pnpm run dev:preview`。不要混用包管理器，也不要手工编辑 `pnpm-lock.yaml`。

## 文档维护

- `README.md` 只做前端入口、快速开始和文档导航。
- 架构、配置、开发、样式与测试规范分别维护在 `docs/guide/` 指南与各目录 `README.md` 中；目录 `README.md` 只写职责、边界与规范，不枚举具体函数、方法或常量名；相关目录或结构变更时同步更新。
