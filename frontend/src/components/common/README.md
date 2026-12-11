# 通用业务组件 (`src/components/common`)

存放跨多个业务视图复用的复合交互与展示组件（L2），基于 `src/components/base/` 与 `src/components/ui/` 组合构建。

## 目录结构

- `AppDialog.vue`：统一模态弹窗容器，封装四档宽度、居中/顶部定位与定高模式、标题栏、滚动内容区（支持 `scrollResetKey` 切页复位）、底部操作栏与 `busy` 防误关锁。
- `AppIcon.vue`：应用图标展示组件，处理图片加载失败回退、首字母占位与内描边。
- `CollapseSection.vue`：通用平滑折叠容器，用于表单条件区块与高级选项展开收起。
- `ConfirmDialog.vue`：基于 `AppAlertDialog*` 的二次确认弹窗（支持危险警示态、尺寸档位与 `busy` 锁）。
- `DataPanel.vue`：列表与数据工作区容器，统一顶部工具栏插槽（支持 `hideToolbar` 按需隐藏）、页面边距（`page`）与光学卡片表体。
- `DetailSheet.vue`：右侧详情抽屉外壳，统一处理打开聚焦、键盘关闭与焦点归还。
- `DragHandle.vue`：统一列表拖拽手柄（支持禁用态及 `ArrowUp`/`ArrowDown` 键盘调序与焦点保持）。
- `EmptyState.vue`：统一空状态占位组件（柔和图标盒、防孤字排版与 `#actions` 操作插槽）。
- `FacetedFilter.vue`：分面筛选胶囊与浮层组件，支持单/多选、命中计数、折叠摘要徽标、自适应检索及一键重置。
- `FieldGroup.vue`：表单字段行容器（默认横排，`vertical` 纵排），通过作用域插槽关联 `fieldId`、`labelId`、`errorId` 与 `invalid`。
- `HelpTip.vue`：问号图标悬浮说明气泡。
- `InlineAlert.vue`：五态语义内联提示条（`danger` / `warning` / `info` / `success` / `neutral`）。
- `KitMark.vue`：随浅色/深色主题自动切换的透明品牌标识组件。
- `ListItem.vue`：统一列表行容器（支持前置图标/拖拽柄、主副内容、元信息、行尾操作、悬停与选中态）。
- `NavItem.vue`：侧边栏导航项按钮，支持折叠态、激活态与计数角标。
- `NoticeToast.vue`：右下角单条可打断浮动通知组件（支持快捷动作回调）。
- `OptionGroup.vue`：桌面分组列表容器（统一圆角、描边与行分割线，支持常规与内嵌两种表面）。
- `OptionRow.vue`：分组内的标准设置行（标题、说明、徽标、右侧控件及可展开子参数区）。
- `PageTitle.vue`：桌面顶栏当前视图标题与父级面包屑组件。
- `PanelSection.vue`：侧栏与检查器区块头容器（弱化区块标题、右侧操作插槽与底部说明）。
- `QuickNavCard.vue`：快捷跳转与操作入口卡片。
- `SearchField.vue`：搜索与替换输入框组，支持常规/扁平变体、三档尺寸、可选前置图标与清空按钮、`#suffix` 插槽及工具栏宽度契约。
- `SegmentedControl.vue`：横向分段单选控件，支持 `xs` / `sm` / `default` 三档尺寸、`block` 等宽铺满、方向键导航与单项禁用。
- `SelectField.vue`：选项数组下拉选择器，透明处理空字符串哨兵值、`#prefix` 插槽与测试桥接。
- `SideRail.vue`：标准右侧常驻栏卡片（统一 `--layout-rail-width`、固定头部、可滚动主体与可选底部操作区）。
- `SplitWorkspace.vue`：标准双栏工作页容器（统一页面安全边距、`--layout-page-gap` 与可选 `#rail` 右轨插槽）。
- `StateText.vue`：按钮与轻量状态标签的平滑跨状态文案过渡组件。
- `StatusBadge.vue`：统一语义色文本徽标（支持 `outline` / `soft` 变体、可点击态与等宽短令牌光学垂直居中）。
- `StatusDot.vue`：统一语义色状态圆点（支持运行脉冲动画）。
- `StepTabs.vue`：工作流下划线步骤导航条（支持每步语义状态指示点）。
- `ToggleChip.vue`：基于 `AppToggle` 的紧凑二态开关（支持输入框内嵌与独立轻徽章形态）。
- `TopBarActions.vue`：将当前路由页面专属的顶栏操作安全传送至 `DesktopChrome` 动作槽的通用组件。

## 开发规范

- **准入边界**：仅沉淀至少两个业务域共用的稳定交互模式；单一页面的专属组件放入对应的 `components/<domain>/`，且 `common/` 严禁反向引用 `views/`、`layouts/` 或 `components/<domain>/`。
- **可访问性**：复合表单控件须通过 `FieldGroup` 的 `fieldId` / `labelId` 或显式 `aria-label` 建立无障碍关联。
