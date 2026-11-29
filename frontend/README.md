# LibriKit 前端

LibriKit 前端是运行在 Wails v3 WebView 中的 Vue 3 桌面界面，提供工作台、多文件合并、批处理、预设方案、任务中心与设置六大模块。文本编码探测、分章解析、清洗渲染与本地文件 I/O 由 Go 后端与 `libricore` 负责。

## 技术栈

- Vue 3.5、TypeScript 6.0、Vite+（`vp`）
- Pinia、Vue Router、vue-i18n、Valibot
- Tailwind CSS v4、`shadcn-vue`、Lucide 图标
- `@vueuse/core`、`@wailsio/runtime` 与 Wails TypeScript bindings

## 快速开始

完整桌面开发从仓库根目录启动（默认加载 `wails` 客户端模式）：

```bash
pnpm --dir frontend install --frozen-lockfile
wails3 dev
```

单独启动浏览器预览（显式加载 `preview` 模式与模拟数据，仅用于布局与样式调试）：

```bash
pnpm --dir frontend run dev:preview
```

## 常用命令

在 `frontend/` 目录执行（未安装全局 `vp` 时加 `pnpm exec` 前缀）：

```bash
vp check
vp test run
vp run build
```

## 文档

- [前端概览与目录结构](./docs/guide/overview.md)
- [配置说明](./docs/guide/configuration.md)
- [前端开发与构建](./docs/guide/development.md)
- [UI 架构与样式规范](./docs/guide/theme-style.md)
- [前端测试](./docs/guide/testing.md)
