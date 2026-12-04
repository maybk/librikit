# 设计语言与页面布局规范

LibriKit 采用 **Kit Instrument** 原生桌面设计语言：克制、清晰、两层表面封顶、零跳变，三端（macOS / Windows / Linux）保持一致的空间与视觉秩序。视觉与几何令牌集中定义于 [`frontend/src/styles/tokens/`](../../frontend/src/styles/tokens/)，不在页面中散装硬编码；反馈载体、弹窗语义、动作状态与异步并发契约另见 [`interaction.md`](./interaction.md)。

---

## 1. 视觉基础

### 1.1 表面层级、描边与语义色

| 层级 / 通道 | Token | 用途 |
| :--- | :--- | :--- |
| 画布层 | `--surface-0` / `bg-background` | 主窗口画布、全幅编辑侧栏与预设编辑画布 |
| 卡片层 | `--surface-1` / `bg-card` | 主面板卡片、右侧栏、分组列表与浮层 |
| 次级表面 | `--surface-2` / `bg-muted` / `--sidebar` | 侧边栏、内嵌分组、分段底槽与悬停态 |
| 三档描边 | `border-border-subtle` / `border-border` / `border-border-strong` | 依次用于内部分割线、分组与面板边框、悬停与强边界 |
| 6 通道语义色 | `tone-{neutral,brand,info,success,warning,danger}-{solid,fg,soft,border}` | 状态徽标、诊断告警、品牌强调与危险操作 |

- **两层表面封顶**：画布 → 面板；白底卡片内使用 `OptionGroup` 的 `inset` 变体，避免卡中卡。
- **对比度与排版**：品牌文字与图标统一用 `text-tone-brand-fg`（禁裸用 `text-primary`）；动态数值与时间用 `tabular-nums`；路径、正则与模板用 `font-mono`（含中文徽标不套 `font-mono`）。
- **圆角同心阶梯**：内嵌微件 `rounded-sm`（6px）/ 常规控件 `rounded-md`（8px）/ 分组与列表行 `rounded-lg`（10px）/ 顶层卡片 `rounded-xl`–`rounded-2xl`。
- **专注阅读主题隔离**：阅读主题通过 `[data-reading-theme]` 与 `[data-reading-scheme]` 覆写语义色板，仅在专注阅读与外观预览生效，不污染常规工作台。

### 1.2 字号体系

| 令牌 | 字号 | 用途 |
| :--- | :--- | :--- |
| `text-micro` | `11px` | 徽标、计数、辅助路径与说明文案 |
| `text-caption` | `12px` | 区块标题（弱色）、表单标签、导航与按钮 |
| `text-control` | `13px` | 选项行标题与列表主行 |
| `text-body` | `13.5px` | 卡片标题、空状态标题与右栏头部标题 |
| `text-title` | `15px` | 顶栏页面标题与弹窗标题 |

---

## 2. 空间与布局几何契约

定义于 [`frontend/src/styles/tokens/scale.css`](../../frontend/src/styles/tokens/scale.css)，作为全局空间唯一事实源：

| Token | 默认值 | 适用位置 |
| :--- | :--- | :--- |
| `--desktop-chrome-height` | `3.25rem` (52px) | 桌面融合标题栏高度 |
| `--layout-page-px` | `1.5rem` (24px) | 常规页面左右安全边距 |
| `--layout-page-pt` | `0.875rem` (14px) | 常规页面顶部安全边距 |
| `--layout-page-pb` | `1.25rem` (20px) | 常规页面底部安全边距 |
| `--layout-page-gap` | `1rem` (16px) | 双栏工作页主区与右轨栏距 |
| `--layout-rail-width` | `21rem` (336px) | **全局右侧常驻栏统一宽度**（工作台编辑态步骤面板、合并、批量） |
| `--layout-list-width` | `19.5rem` (312px) | 次级左侧列表栏宽度（工作台目录树、预设列表） |
| `--layout-sheet-width` | `24rem` (384px) | 右侧覆盖抽屉宽度（`DetailSheet`） |
| `--layout-card-min-width` | `18.5rem` (296px) | 书卡网格单列最小宽度（工作台起始大厅自适应 2~4 列） |

> **核心不变量**：在「工作台编辑态 ↔ 合并 ↔ 批量」间切换时，常驻右栏共用 `--layout-rail-width`（`336px`），中缝零横向跳变；工作台编辑态的左栏标签头、中栏顶栏与右栏步骤条同高（`h-11`），三栏横向分割线齐平。

---

## 3. 标准页面骨架

全应用收敛为标准页面骨架，新页面归入其一并复用对应组件：

| 骨架类型 | 适用页面 | 结构组成 | 公共组件 |
| :--- | :--- | :--- | :--- |
| **书卡起始页** | 工作台大厅（`/workbench`） | 统一 `--layout-page-*` 边距；顶栏 `#actions` 承载检索与添加书籍，画布为整页拖放响应 + `--layout-card-min-width` 纯书卡网格（0 记录时展示居中极简空态） | `SearchField` / `StatusBadge` / `EmptyState` |
| **双栏工作页** | 合并、批量 | 统一 `--layout-page-*` 边距；左侧 `flex-1` 实线主卡 + 右侧 `336px` 常驻配置右轨 | `SplitWorkspace` + `SideRail` + `DataPanel` + `EmptyState` |
| **全幅三栏编辑页** | 工作台会话（`/workbench/session`） | 无外边距贴边；顶栏呈现融合 Tab（`全部书籍` / `书名 ×`）与专注阅读入口，下方为文件栏 + 左导航栏（`312px`，目录 / 搜索）+ 中预览（含章内查找浮条，支持切换专注阅读态）+ 分界线贴边拉耳 + 可折叠右步骤栏（`336px`）+ 底输出栏 | `WorkbenchChromeTabs` / `FileBar` / `WorkbenchLeftPane` / `SourcePreview` / `StepPanelToggle` / `StepPanel` / `OutputPreview` / `Focus*` |
| **管理与列表页** | 预设、任务、设置 | 统一 `--layout-page-*` 边距；预设为主从分栏（左 `312px`），任务为满宽列表 + 覆盖抽屉（`384px`），设置为二级侧栏 + 定宽表单 | `DataPanel` / `DetailSheet` / `ListItem` / `SettingsSidebar` |

---

## 4. 组件与交互规范

组件分层遵循 `Token → base（L1 原子控件）→ common（L2 模式与布局组件）→ domain（L3 业务组件）`：

| 交互场景 | 规范与对应组件 |
| :--- | :--- |
| **导航与选择** | 工作流步骤导航用 `StepTabs`（下划线 + 状态点）；表单值选择用 `SegmentedControl`（铺满时传 `block`）或 `AppSwitch`。 |
| **分组与选项行** | 区块头用 `PanelSection`，选项列表用 `OptionGroup` + `OptionRow`（支持徽标、元信息与 `#sub` 子参数）。 |
| **数字与匹配标志** | 数字参数统一用 `AppNumberField`（步进器、默认防滚轮误触）；正则 / 大小写 / 整词标志用 `ToggleChip` 内嵌于输入框右侧。 |
| **空态与列表行** | 工作台空态、合并、批量采用无内框通透 `EmptyState`（拖入由 `useFileDropTarget` 呈现内嵌品牌高亮环），合并与批量空态隐藏重复工具栏；队列、预设与任务行复用 `ListItem`。 |
| **右轨与清理语义** | `SideRail` 固定三段结构（头 / 滚动主体 / 底操作区）；列表清理统一「行尾独立单删（不嵌套 `<button>`）+ 头部 `ghost` 清空」。 |

---

## 5. 工程边界

- `components/base/` 零业务、零词典耦合，独占封装 `reka-ui` 原语；`components/common/` 仅沉淀跨业务域模式组件，严禁向上依赖 `views/`、`layouts/` 或领域组件。
- 业务与基础组件一律复用 `--layout-*` Token 及标准控件，禁止 `type="number"`、`rounded-[...]` 与 `border-border/<n>` / `divide-border/<n>`。
- 单文件行数（`.vue <= 300`、脚本 `<= 400`）、分层边界与设计系统约束由 `frontend/tests/architecture/architecture.spec.ts` 自动守护。
