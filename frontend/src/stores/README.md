# 状态管理 (`src/stores`)

基于 Pinia Setup Store 按单一职责管理跨组件共享状态与宿主交互编排。

## 目录结构

- `useWorkbenchStore.ts`：工作台会话快照（修订号单调采纳）、选中节点、处置校对、配方草稿与执行编排。
- `useMergeStore.ts`：多文件合并输入列表、排序与打开合并预览会话状态。
- `useBatchStore.ts`：批量处理文件列表、配方选择、输出覆盖与批量提交状态。
- `usePresetsStore.ts`：四类预设目录、启停排序、规则实时测试与导入导出状态。
- `useTasksStore.ts`：后台任务摘要列表、按需详情加载与防串台保护、尝试号/修订号/单调进度防护、筛选与侧栏运行数同步。
- `useSettingsStore.ts`：应用通用与外观设置的读取、串行保存、跨窗口单调修订号同步与实时订阅。
- `useSystemStore.ts`：宿主系统信息、文件/目录选择、原生剪贴板、本地定位/打开与仓库外链跳转。
- `useUpdateStore.ts`：统一更新状态机订阅、手动检查、跳过版本、两阶段下载安装与独立更新窗口唤起编排。
- `useDesktopWindowStore.ts`：三端平台形态识别、全屏/最大化状态与侧栏折叠控制。
- `useFocusReadingStore.ts`：专注阅读模式开关、进入前工作台栏位快照恢复与左右翼抽屉悬停/固定状态机。
- `useAppearanceStore.ts`：明暗主题、品牌强调色、界面语言与阅读排版 CSS 变量的运行期投影。
- `useNoticeStore.ts`：全局浮动通知（Toast）队列与自动消隐管理。
- `helpers/`：Store 内部复用的会话生命周期、目录校对、原文与输出预览及最近打开辅助模块。
