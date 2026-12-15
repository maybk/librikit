# 组合式函数 (`src/composables`)

封装跨页面复用的生命周期、快捷键、拖放、剪贴板反馈与防抖调度逻辑，不直接依赖 `@/api` 或界面组件。

## 目录结构

- `useAppBootstrap.ts`：主工作台启动时的设置、系统信息、更新状态、任务队列与预设库加载及事件监听生命周期管理。
- `useUpdaterBootstrap.ts`：独立更新窗口启动时的平台同步、主题/语言、更新状态与任务快照同步及非锁定态 `Esc` 关闭绑定。
- `useClipboard.ts`：跨平台纯文本剪贴板读写（桌面端走原生剪贴板）。
- `useCopyFeedback.ts`：基于 `useClipboard` 的复制与短暂反馈状态。
- `useDebouncedRecompute.ts`：带作用域自动清理的 300 ms 防抖异步重算调度器。
- `useDelayedLoading.ts`：带作用域自动清理的延迟加载态门控，避免毫秒级本地读取闪现加载动画。
- `useDetailSheet.ts`：详情抽屉打开焦点与逃逸键管理。
- `useFileDropTarget.ts`：原生 Wails 拖放与 Web 拖拽兼容目标绑定。
- `useGlobalShortcuts.ts`：全局导航与功能快捷键注册。
- `useMeasuredVirtualizer.ts`：支持动态行高测量与容器宽度变化重算的虚拟列表封装。
- `usePresetDraft.ts`：预设编辑器草稿同步（仅变更排序或启停时保留未保存表单编辑）。
- `useRelativeNow.ts`：共享相对时间刷新时钟。
- `useSortableList.ts`：跨端零闪烁列表拖拽排序封装（Vue 主导 DOM 顺序、拖拽态悬停抑制与落位过渡冻结）。
- `useFocusReadingSession.ts`：单书工作台专注阅读态切换、栏位快照恢复、阅读排版微调与自动退出守卫。
- `useWorkbenchReadingShortcuts.ts`：单书工作台专注阅读切换、逐层 `Esc`、翻章与字号快捷键绑定。
- `useEditorFindBar.ts`：编辑态章内查找与替换浮条状态管理及 Headless 编辑器搜索桥接。
- `useWorkbenchSearchShortcuts.ts`：工作台三端无冲突全书与章内搜索替换快捷键统一路由。
- `useWorkbenchDiagnosticActions.ts`：单书工作台诊断快捷处置（跳行、拆章、并入上一章、删章、切规则与展开识别步骤）编排。
- `useWorkbenchSession.ts`：单书工作台页面的路由参数同步、离页自动保存、重切影响确认与快捷操作编排。
