# 设计系统基座组件 (`src/components/base`)

基于 `src/components/ui/`（`shadcn-vue` / `reka-ui`）封装的 LibriKit 桌面端无业务耦合、无多语言耦合的统一交互基座层（L1）。负责收口桌面控件尺度、光影表面、圆角阶梯、动画曲线与无障碍行为。

## 目录结构

- `button/`：桌面端统一按钮变体与 `AppButton` 组件（默认 `type="button"`）。
- `card/`：卡片表面变体（`elevated` / `interactive` / `inset` / `divided`）与 `AppCard` 组件。
- `AppAlertDialog.vue`：确认对话框根组件（透传 `reka-ui` `AlertDialogRoot`）。
- `AppAlertDialogCancel.vue`：确认对话框取消触发器包装组件（透传 `reka-ui` `AlertDialogCancel`）。
- `AppAlertDialogContent.vue`：确认对话框内容壳层，统一遮罩、圆角、单层浮层阴影与像素锁定宽度（`sm` / `md`）。
- `AppAlertDialogDescription.vue`：确认对话框说明文案组件。
- `AppAlertDialogTitle.vue`：确认对话框主标题组件。
- `AppContextMenu.vue`：上下文菜单根组件（透传 `reka-ui` `ContextMenuRoot`）。
- `AppContextMenuContent.vue`：桌面紧凑密度上下文菜单浮层容器（含 Portal、碰撞翻转与单层浮层阴影）。
- `AppContextMenuItem.vue`：上下文菜单单项组件（支持危险态与禁用态）。
- `AppContextMenuLabel.vue`：上下文菜单分组标题组件。
- `AppContextMenuSeparator.vue`：上下文菜单分组分隔线。
- `AppContextMenuTrigger.vue`：上下文菜单触发器包装组件（支持 `as-child` 事件委托单实例挂载）。
- `AppDialogContent.vue`：模态弹窗内容壳层，封装四档锁定宽度、居中/顶部定位（`placement`）、自适应/定高模式（`height`）、Portal 挂载、缩放淡入动效与关闭按钮。
- `AppDialogDescription.vue`：弹窗副标题说明组件。
- `AppDialogTitle.vue`：弹窗主标题组件。
- `AppDropdownMenu.vue`：下拉菜单根组件（透传 `reka-ui` `DropdownMenuRoot`）。
- `AppDropdownMenuContent.vue`：桌面紧凑密度下拉菜单浮层容器。
- `AppDropdownMenuItem.vue`：下拉菜单单项组件（支持危险态与禁用态）。
- `AppDropdownMenuSeparator.vue`：下拉菜单分组分隔线。
- `AppDropdownMenuTrigger.vue`：下拉菜单触发器包装组件。
- `AppInput.vue`：单行输入框基座（支持 `default` / `sm` 双档尺度、`mono` 等宽模式与错误焦点环）。
- `AppLabel.vue`：桌面表单标签基座。
- `AppNumberField.vue`：基于 `reka-ui` `NumberField` 的桌面紧凑步进数字输入控件（默认关闭滚轮误触，支持 `xs` / `sm` / `default` 三档尺度）。
- `AppPopover.vue`：气泡浮层根组件（透传 `reka-ui` `PopoverRoot`）。
- `AppPopoverContent.vue`：桌面紧凑密度气泡浮层容器。
- `AppPopoverTrigger.vue`：气泡浮层触发器包装组件。
- `AppRadioGroup.vue`：单选组根组件（透传 `reka-ui` `RadioGroupRoot`）。
- `AppRadioGroupItem.vue`：单选组选项组件（透传 `reka-ui` `RadioGroupItem`）。
- `AppSelectContent.vue`：下拉选择器弹出面板容器。
- `AppSelectItem.vue`：下拉选择器选项组件。
- `AppSelectTrigger.vue`：下拉选择器触发器（支持 `default` / `md` / `sm` 尺寸、`default` / `ghost` / `pill` 变体与 `#prefix` 插槽）。
- `AppSwitch.vue`：基于 `reka-ui` `SwitchRoot` 的开关控件（支持 `default` / `sm` 尺寸并隔离父级行点击冒泡）。
- `AppTabs.vue`：标签页根组件（透传 `reka-ui` `TabsRoot`）。
- `AppTabsContent.vue`：标签内容面板容器（兼容 `:unmount-on-hide="false"` 状态隐藏）。
- `AppTabsList.vue`：标签栏列表容器（支持 `pill` / `line` 变体与 `sm` / `default` 双档尺度）。
- `AppTabsTrigger.vue`：标签切换触发器（支持 `sm` / `default` 尺度）。
- `AppTextarea.vue`：多行文本输入框基座（支持 `mono` 等宽模式与 `vertical` / `none` 缩放控制）。
- `AppToggle.vue`：基于 `reka-ui` `Toggle` 的二态按压开关基座。

## 开发规范

- **零业务与零词典耦合**：仅允许导入 `@/lib/utils`、`@/components/ui/*`、同级 `@/components/base/*` 及第三方基础库（`reka-ui`、`@vueuse/core`、`@lucide/vue`、`class-variance-authority`）；严禁导入 `@/stores/*`、`@/api/*`、`@/domain/*` 或 `@/lib/i18n`。
- **上层收口**：`views/`、`layouts/` 与 `components/<domain>/` 统一消费 `base/` 或 `common/`，禁止绕过 `base/` 直接引用已封装的 `components/ui/*` 原子件（由 `tests/architecture/architecture.spec.ts` 校验）。
