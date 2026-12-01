# 交互、弹窗与动作规范

本文档定义 LibriKit 跨平台桌面端（macOS / Windows / Linux）在反馈载体、弹窗、按钮动作、编辑与任务并发控制、错误呈现与双语文案上的交互行为契约，与 [`design-system.md`](./design-system.md)（视觉令牌与页面空间几何）互补。规范综合参考 Apple Human Interface Guidelines、Microsoft Fluent 2、IBM Carbon Design System 及 Nielsen Norman Group（NN/g）人机交互研究，并结合本地书籍整理与长篇文本编辑工作台的使用特性制定。

## 1. 核心原则

1. **克制打断，保护心流**：打断强度必须匹配操作风险。阅读、预览、常规参数调节与可撤销编辑不得弹出模态框打断校对心流。
2. **原书不可变，可逆优于确认**：导入书库默认保存独立副本，绝不修改磁盘原文件；单章删除优先采用“移入书内回收站 + Toast 撤销”替代每次弹窗打断，仅在不可逆损失或大范围覆写时要求二次确认。
3. **单一反馈面**：同一状态在当前视口只占一个主反馈位置；页面控件本身已有清晰视觉反馈时（如主题切换、面板折叠、模式切换），不再叠加多余 Toast，避免布局跳动与信息重复。
4. **影响前置披露，权威状态收敛**：大范围覆写（如重新识别编码/规则、重置书籍）先做后端影响预检再请用户确认；保存态、任务进度、设置修订号与更新阶段均以权威状态源为准，操作收敛后自动清理过期提示。
5. **三端语义一致与可访问**：macOS、Windows、Linux 保持一致的快捷键、对话框与反馈语义；遵守 WAI-ARIA `role="status"` / `role="alert"`、清晰键盘焦点轮廓与可见的禁用原因说明。

## 2. 反馈载体分级与选型

| 载体 | 对应组件 / 位置 | 适用场景 | 生命周期与交互 | 禁止用法 |
| :--- | :--- | :--- | :--- | :--- |
| **内联提示与状态微件** | 字段下方说明、编辑器状态栏、目录诊断徽标 | 正则/命名模板校验错误、编码与章节结构诊断、编辑保存状态（保存中/已保存/失败）、禁用按钮前置原因 | 随表单或会话状态实时显隐，不阻塞操作 | 把阻止操作的关键原因只藏在悬浮 Tooltip 中 |
| **浮动通知（Toast）** | `NoticeToast`（`useNoticeStore`） | 非阻塞操作回执（导入完成、预设保存、清空已完成任务）、可逆操作快捷撤销（单章删除后「撤销」）、启动损坏配置自动备份提醒 | 自动消隐（带动作或重要告警适当延长），悬停或键盘聚焦时暂停计时；同槽位使用 `replaceKey` 原地覆盖防堆叠 | 同一动作链中把旧成功提示与新告警堆叠显示；塞入长篇文件清单或错误堆栈 |
| **详情抽屉（Sheet）** | `DetailSheet` / `TaskDetailSheet` | 承载单个导出或批量任务的阶段详情、输出文件列表、失败摘要与文件管理器定位操作 | 右侧滑出覆盖，固定宽 `--layout-sheet-width`（`384px`），不挤压主列表 | 把多文件输出列表或详细日志塞进 ConfirmDialog 或 Toast |
| **模态确认弹窗** | `ConfirmDialog`（及封装如 `ReRecognizeImpactDialog`、`OutlineDialogs`） | 不可逆数据损失（删除书籍、永久清空回收站、删除自定义预设）或大范围覆盖操作（全书应用清洗、重识别覆盖已有章节编辑、恢复整章/整书改动） | 阻塞背景直至确认或取消；异步提交期间锁定按钮并拦截 `Esc` 关闭 | 用模态弹窗播报纯通知信息，或对可单步撤销的常规单章删除反复确认 |
| **功能与预览弹窗** | `AppDialog`（如 `MergeFilePreviewDialog`、`OutlineTrashDialog`）与独立更新窗口（`UpdaterLayout`） | 聚焦的短任务检视与恢复（预览待合并文本与标题注入、浏览/恢复书内回收站、版本更新下载与重启） | 用户主动唤起；独立更新窗在安装锁定态拦截误关 | 在弹窗内嵌套多级业务弹窗或塞入整页级主工作区 |

### Toast 槽位与防堆叠约定

- **同操作同槽位**：连续触发同一类高频动作或配置反馈时，复用同一 `replaceKey` 原地更新文案并重置计时器，避免右下角刷屏。
- **可逆操作优先给动作**：单章删除等进入回收站的轻量破坏操作，直接执行并在 Toast 提供单一「撤销」动作；带动作或异常恢复提示（如损坏配置备份）延长展示时长，并在鼠标悬停或焦点落入时暂停倒计时。
- **状态收敛即消隐**：当对应上下文关闭（如离开当前书籍或问题已解决）时，主动清理关联槽位通知，不留过期回执。

## 3. 弹窗设计规范

1. **按风险级别选择按钮语义**：
   - `default`（主按钮）：正向推进或可安全重置的确认（如重置内置预设恢复默认配置）。
   - `destructive`（危险红按钮）：**仅限**不可逆删除或大范围覆写已编辑内容（如删除书库书籍、永久清空回收站、批量删除章节、应用全书清洗、重识别覆盖、恢复整章/整书改动）。严禁把普通操作确认一律标红。
2. **大范围覆写须先预检再确认**：
   - 重新识别章节/切换编码或重置书籍前，先调用后端影响预检（如 `InspectReRecognizeImpact`），在弹窗正文清单中明确列出将受影响的已编辑章节数、回收站章节数与应用清洗次数，避免盲目覆盖。
3. **文案直击动作与后果**：
   - 标题用简短问句或动词短语说明动作本身（如「删除书籍？」「重新识别章节？」）。
   - 正文说明真实影响范围及是否可恢复，不暴露内部存储路径或实现细节。
   - 确认按钮直接写动词（如「删除」「清空」「覆盖重识别」「恢复」），避免空泛的「确定」「继续」。
4. **异步执行锁定与并发防呆**：
   - 涉及后端 I/O 的确认弹窗统一配置 `:close-on-confirm="false"` 并绑定 `:busy`，提交期间展示加载图标、禁用确认与取消按钮并阻止 `Esc` 关闭。
   - 存在额外前置条件的弹窗同步绑定 `:confirm-disabled`，防止窗口打开期间外部状态变化导致误提交。
5. **按需加载边界**：全局挂载或低频触发的重型视图、弹窗与编辑器组件可按需异步加载（如 `App.vue` 分离工作台与独立更新窗），首次打开后再挂载并保持关闭过渡完整。

## 4. 动作按钮、保存策略与并发控制

### 按钮层级与状态机

- **主动作唯一**：同一操作区（顶栏、右轨底部、弹窗页脚）至多保留一个主强调按钮（Primary），次要或重置动作使用 `outline` / `ghost`；列表清理固定遵循「行尾独立单删（不嵌套 `<button>`）+ 头部 `ghost` 清空」。
- **完整交互态**：按钮须明确区分可用、禁用、悬停、键盘聚焦（保留清晰焦点环）、按下与忙碌态（带 `aria-busy` 或加载图标）。
- **禁用原因可见且后端兜底**：按钮因前置条件不可用时，在同行或相邻说明区直接解释原因；前端禁用态仅用于防呆，后端服务（`internal/service` / `internal/library` / `internal/preset`）须独立执行最终校验。

### 不同变更类型的生效策略

| 变更类型 | 生效与持久化策略 | 交互反馈 |
| :--- | :--- | :--- |
| **桌面外观与工作区视图态**（主题、强调色、面板折叠、阅读/原文切换） | 即时生效；偏好项经 `useSettingsStore` 串行队列 + 乐观投影原子落盘 | 页面视觉已直接反馈，保持静默不弹多余 Toast |
| **通用应用设置**（语言、关闭行为、默认输出目录、冲突策略、任务并发数） | 经 `useSettingsStore` 串行提交与 `revision` 防乱序同步 | 控件即时更新，失败时自动回滚至已确认基线并弹错误 Toast |
| **章内正文编辑与目录微调**（编辑正文、单章重命名/拆并/删章） | 自动保存或即时持久化至受管书库；原书只读保留改动对比与回收站 | 状态栏内联展示保存状态；单章删除弹带「撤销」的 Toast |
| **大范围书库改写**（全书清洗应用、重新识别覆盖、重置书籍） | 先展示清洗对比或影响预检，用户显式确认后再原子落盘 | 确认弹窗 `:busy` 锁定，完成后刷新当前会话并给出轻量结果提示 |
| **导出与批量处理** | 后台冻结书籍导出快照后进入 1..4 并发任务队列，不阻塞继续阅读编辑 | 交由任务中心实时追踪进度，支持取消、失败重试与一键定位产物目录 |

### 异步动作与退出保护

- **异步兜底**：Toast 的 `onAction` 与弹窗 `@confirm` 若执行异步调用，调用方必须在 `try / catch / finally` 中捕获异常并交由 `noticeStore.showError` 反馈，且无条件释放忙碌态。
- **退出守卫协同**：应用退出时若存在运行中的导出/批量任务，由桌面宿主弹出原生确认对话框保护进度；在应用内更新进入安装与重启交接阶段时自动放行，避免重复打断用户。

## 5. 错误展示与状态同步契约

1. **人话优先、渐进披露**：
   - 后端错误统一封装为 `internal/apperr` 结构化错误，在出站边界由 `internal/i18n` 映射为中英文可读文案，前端经 `errorMessage()` 统一展示，避免裸露底层系统错误码或 Go 调用栈。
   - 详细排障信息写入 `~/.librikit/logs/` 的脱敏轮转日志（自动遮蔽本机路径用户名与凭据，绝不记录书籍正文），用户可在「设置 → 通用」按需开启调试日志并打开日志目录。
2. **权威状态与防乱序**：
   - 设置（`settings:changed`）、任务（`task:changed` / `task:progress`）与更新（`update:state`）均通过递增 `revision`（及任务 `attempt`）丢弃乱序到达的旧事件，终态任务不再接受滞后的进度回写。
   - 若后端结构体包含带 `omitempty` 的错误或可选状态字段，在状态恢复清空后序列化可能省略该键；事件映射层执行局部补丁合并时必须显式归零已省略字段，防止过期错误态残留。
3. **高频事件窄化订阅**：
   - 订阅 `task:progress`、`session:updated` 等高频推送触发副作用（如拉取详情、刷新预览）时，前端 `watch` 应仅依赖窄化后的语义键而非整个状态对象或总修订号，避免重复 IPC 请求与定时器抖动。

## 6. 信息展示与双语文案规范

- **克制清晰、去技术噪音**：界面主文案优先呈现用户可理解的书名、章节名与状态标签；路径、编码、正则与命名模板使用 `font-mono` 区分，数据目录内路径优先经 `formatDisplayPath` 缩短前缀，完整路径放入 `title` 或单行可复制区。
- **列表映射一次派生**：高频列表（如目录树、任务列表、合并文件队列）共用的映射与筛选条件在父容器按数据源计算一次后下发，避免每行重复计算。
- **双语单一事实源**：所有面向用户的界面文案统一通过多语言词典维护（源码禁写硬编码中文），前端 `frontend/src/locales/{zh-CN,en-US}/`、预览夹具与后端 `internal/i18n/locales/*.json` 保持术语一一对应。

## 7. 参考依据

- **Apple Human Interface Guidelines**：[Alerts](https://developer.apple.com/design/human-interface-guidelines/alerts)、[Action sheets](https://developer.apple.com/design/human-interface-guidelines/action-sheets)、[WWDC17: Writing Great Alerts](https://developer.apple.com/videos/play/wwdc2017/813/)
- **Microsoft Fluent 2 Design System**：[Dialog](https://fluent2.microsoft.design/components/web/react/core/dialog/usage/)、[Toast](https://fluent2.microsoft.design/components/web/react/core/toast/usage)、[MessageBar](https://fluent2.microsoft.design/components/web/react/core/messagebar/usage/)
- **IBM Carbon Design System**：[Notifications Pattern](https://www.carbondesignsystem.com/building-blocks/core/patterns/notifications)、[Dialogs Pattern](https://www.carbondesignsystem.com/building-blocks/core/patterns/dialogs)
- **Nielsen Norman Group (NN/g)**：[Error-Message Guidelines](https://nngroup.com/articles/error-message-guidelines)、[Confirmation Dialogs](https://nngroup.com/articles/confirmation-dialog)、[Modal & Nonmodal Dialogs](https://nngroup.com/articles/modal-nonmodal-dialog/)、[Indicators, Validations, and Notifications](https://nngroup.com/articles/indicators-validations-notifications)、[Button States](https://nngroup.com/articles/button-states-communicate-interaction)
