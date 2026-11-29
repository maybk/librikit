# 前端概览与目录结构

## 调用与事件流

```text
视图与业务组件 (src/views / src/components / src/layouts)
  -> 组合式函数与共享状态 (src/composables / src/stores)
  -> 展示转换、领域规则与校验 (src/presentation / src/domain / src/validate / src/utils / src/constants)
  -> 端口契约与运行时入口 (src/api/{settings,system,update,window,workbench,merge,tasks,presets}.ts)
  -> 构建期静态解析 (@runtime/*)
     ├── 桌面模式 (wails): src/api/wails/* (含 mappers/) -> Wails bindings -> Go internal/api
     └── 预览模式 (preview): src/api/preview/* (仅限 pnpm dev:preview 与单元测试)
```

路由由 `src/router` 统一定义：`App.vue` 按 `meta.layout` 异步挂载工作台壳层（`WorkbenchLayout`）或独立更新窗口壳层（`UpdaterLayout`）；主视图涵盖工作台、合并、批处理、预设方案与任务中心，设置分区为 `/settings/:tab` 子路由（通用、外观、关于），独立更新窗口挂载 `/updater`。

## 数据所有权

| 数据域                                 | 所有者与事实源                                 | 边界约束                                                                  |
| -------------------------------------- | ---------------------------------------------- | ------------------------------------------------------------------------- |
| 应用通用偏好与默认输出配置             | 后端 `internal/settings` -> `useSettingsStore` | 按字段串行提交与失败回滚；按进程内单调 `revision` 合并 `settings:changed` |
| 外观模式、品牌色与语言缓存             | `useAppearanceStore`                           | 同步 `<html>` 类名/属性与 `localStorage['librikit:appearance']`           |
| 系统信息、目录打开、文件选择与拖放事件 | 后端 `SystemAPI` -> `useSystemStore`           | 异步状态与通知反馈在 Store 内闭环，外部仓库链接经后端接口打开             |
| 软件更新状态机与独立更新窗口操作       | 后端 `UpdateAPI` -> `useUpdateStore`           | 订阅 `update:state` 单调修订号快照；跳过版本与 `settings.json` 联动       |
| 桌面平台、焦点、最大化、全屏与侧栏折叠 | `useDesktopWindowStore`                        | 驱动 `DesktopChrome` / `UpdaterLayout` 平台分支与侧栏折叠状态             |
| 全局浮动通知（Toast）与动作撤销        | `useNoticeStore`                               | 统一承载操作反馈与悬停/聚焦暂停计时，禁用原生 `alert / confirm / prompt`  |

## 目录职责

```text
frontend/
├── bindings/                  # Wails 生成的 TypeScript 绑定与模型（工具维护）
├── config/                    # 构建期客户端模式解析与构建依赖门禁
├── docs/guide/                # 前端架构、配置、开发、样式与测试指南
├── public/                    # 静态资源与首帧主题同步脚本 theme-init.js
├── src/
│   ├── api/
│   │   ├── wails/             # 桌面正式运行时适配器与 DTO 转换器（纯 Wails 调用，零模拟回退）
│   │   ├── preview/           # 浏览器预览与测试适配器（仅在 preview/test 模式编译）
│   │   └── *.ts               # 纯类型端口契约 (ports) 与统一导出入口
│   ├── types/                 # 按领域拆分的共享模型，仅含类型
│   ├── constants/             # 语义色通道、外观、语言、存储键与发布地址常量
│   ├── domain/                # 与框架无关的纯业务规则（默认设置、结构化错误识别等）
│   ├── presentation/          # 未知错误兜底、更新进度与相对时间展示转换
│   ├── validate/              # 基于 Valibot 的表单与本地缓存校验
│   ├── utils/                 # 数值/时间格式化、列表操作与语言匹配纯函数
│   ├── styles/                # 语义颜色 token、字号标尺、顶栏几何常量与细滚动条
│   ├── assets/                # 经 Vite 打包的前端静态品牌资源
│   ├── components/
│   │   ├── ui/                # shadcn-vue (reka-ui) 官方可升级原子控件 (L0，零业务耦合)
│   │   ├── base/              # LibriKit 桌面设计系统基座 (L1，零业务/零 i18n)
│   │   ├── common/            # 跨领域复合组件 (L2，AppDialog、SelectField、DataPanel、EmptyState、NoticeToast 等)
│   │   ├── settings/          # 设置页专用侧栏、分组卡片与设置行组件 (L3)
│   │   └── update/            # 独立更新窗口的可用版本与下载安装进度视图区块 (L3)
│   ├── composables/           # 主窗口与更新窗口引导、全局快捷键与文件拖放目标
│   ├── layouts/               # 桌面工作台壳层、独立更新窗口壳层、顶栏、侧栏与窗口命中样式
│   ├── router/                # Vue Router 路由表与导航配置
│   ├── locales/               # 按领域模块组织的中英文词典（zh-CN/、en-US/）
│   ├── lib/                   # vue-i18n 实例 (i18n.ts) 与样式类合并 cn (utils.ts)
│   ├── stores/                # Pinia 状态模块
│   ├── views/                 # 顶层路由页面（含 UpdaterView）与 settings/ 设置子页面
│   ├── App.vue                # 按路由 meta.layout 异步切换工作台或更新窗口根布局
│   └── main.ts                # Vue、Pinia、Router 与 i18n 挂载入口（等待路由就绪）
├── tests/                     # 按架构、单元、API、Store、Composable、组件与视图分层的测试套件
└── vite.config.ts             # Vite+ 构建、测试、Lint 与格式化统一配置
```
