# UI 架构与样式规范

## 组件与样式归属

| 目录                       | 职责与边界                                                                                                                                                                                                    |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `src/layouts/`             | 桌面工作台壳层（`WorkbenchLayout`）、独立更新窗口壳层（`UpdaterLayout`）、顶栏（`DesktopChrome`）与导航栏（`AppSidebar`）                                                                                     |
| `src/views/`               | 页面装配、分段切换与页面内组合，不直接调用 `src/api/*`                                                                                                                                                        |
| `src/components/<domain>/` | 领域业务组件与领域弹窗（L3：`workbench`、`steps`、`merge`、`batch`、`presets`、`tasks`、`settings`、`update`）                                                                                                |
| `src/components/common/`   | 跨领域复合组件（L2：`AppDialog`、`SelectField`、`FacetedFilter`、`SearchField`、`DataPanel`、`EmptyState`、`DetailSheet`、`FieldGroup`、`AppIcon`、`NoticeToast`、`SegmentedControl`、`StateText` 等）        |
| `src/components/base/`     | LibriKit 桌面设计系统基座（L1：`AppButton`、`AppCard`、`AppInput`、`AppTextarea`、`AppSwitch`、`AppSelect*`、`AppTabs*`、`AppPopover*`、`AppDialog*`、`AppAlertDialog*`、`AppDropdownMenu*`，零业务/零 i18n） |
| `src/components/ui/`       | `shadcn-vue` 官方模板可升级原子控件（L0：按 `components.json` CLI 生成同步，零业务定制，仅允许依赖 `@/lib/utils` 与同级 `ui/*`）                                                                              |
| `src/styles/`              | 唯一样式入口 `index.css`，汇总 `tokens/`（色板、品牌色、表面与状态语义、标尺、Tailwind 映射）、`base.css` 与 `utilities.css`                                                                                  |

## 主题、表面与语义色

- **外观与品牌色**：支持 `system` / `light` / `dark` 三种外观模式与 `kit` / `pine` / `ink` 三套品牌主题色，持久化于 `~/.librikit/config/settings.json`（`theme` / `accent`）与 `localStorage['librikit:appearance']`。
- **防白屏同步**：`frontend/index.html` 在挂载前同步加载 `public/theme-init.js` 设置 `<html class="dark" data-theme="..." data-accent="...">`，并与 Go 端 `internal/app/window.go` 初始窗口底色对齐。
- **四级表面层级**：`bg-surface-0`（工作台画布与侧栏）、`bg-surface-1`（卡片与面板）、`bg-surface-2`（内嵌槽位与代码块）、`bg-surface-3`（弹窗与浮层）。
- **六色语义通道**：状态徽标、提示条与通知统一通过 `neutral` / `brand` / `info` / `success` / `warning` / `danger` 六色语义通道渲染，不在业务组件中硬编码调色板类名或十六进制色值。

## 弹窗与表单布局（`AppDialog`）

业务弹窗统一使用 `src/components/common/AppDialog.vue`（确认框用 `ConfirmDialog.vue`），不在业务视图或领域组件中直接组装底层 `DialogContent`。

- **响应式宽度档位**：提供 `sm`（`400px`）、`md`（`460px`，默认）、`lg`（`540px`）、`xl`（`640px`）四档，锁定上下界以防焦点环或分支切换引起水平抖动。
- **三段式结构与滚动**：固定为 `Header -> Body -> Footer`；仅 `Body` 滚动并开启稳定滚动槽与 `.dialog-scroll-body` 细滚动条。
- **单一提交边界**：仅底部保留一个右对齐 `footer` 操作区；异步提交期间传入 `busy` 锁定关闭按钮、Escape 与遮罩点击，关闭统一经 `update:open` 收口。
- **独立更新窗口**：版本更新采用固定尺寸无边框独立窗口（`UpdaterLayout`，`448×176`），下载、校验与安装阶段隐藏关闭按钮并拒绝关闭与 `Escape` 请求，取消或失败后恢复交互。

## 顶栏与窗口（`DesktopChrome`）

顶栏采用统一几何，窗口装饰按平台处理：macOS 保留原生交通灯，Windows 使用原生命中语义的自绘按钮，Linux 保留系统窗口装饰。

- `DesktopChrome.vue` 是唯一顶栏（高 `52px` / `--desktop-chrome-height`）：左侧轨道与 `AppSidebar` 延续通高侧栏表面及右分割线（非 macOS 窗口态直接在左轨内联渲染品牌标识），右侧标题列与工作区内容共享 `24px`（`px-6`）左轴线；子视图不再重复渲染页面标题。
- 仅空白占位段使用 `windowCaptionRegionStyle`；所有按钮、输入框和切换器必须声明 `windowInteractiveRegionStyle`（`no-drag`）。
- `macos` 窗口态左侧预留 `--desktop-chrome-macos-leading-inset`（`92px`），全屏态自动收回；`windows` 右侧渲染原生语义窗口按钮（`windowControlRegionStyle`）；`linux` 与 `web` 不渲染伪窗口按钮。

## 布局、字号与反馈

- **滚动与密度**：根容器 `h-screen w-screen overflow-hidden`，主视图在自身滚动容器内独立滚动（父级保持 `min-h-0 min-w-0`）。字数、章数、文件大小与时长使用 `tabular-nums` 等宽数字。
- **语义字号与控件尺度**：六级语义字号（`text-micro` 11px、`text-caption` 12px、`text-body` 13.5px、`text-title` 15px、`text-heading` 18px、`text-display` 26px）在 `src/lib/utils.ts` 的 `extendTailwindMerge` 中登记；桌面控件分标准档（表单/弹窗 `36px / h-9`）与紧凑档（工具栏 `32px / h-8`）。
- **错误反馈**：错误统一经 `errorMessage` 归一化后由 `useNoticeStore` 展示。
