# 工作台领域组件 (`src/components/workbench`)

构成单书与合并工作台顶栏、诊断抽屉、三栏视图与底部输出预览栏的领域组件。

## 目录结构

- `FileBar.vue`：单书会话顶部工具条（合并标记、编码切换、统计、结构诊断入口与快速配方选择）。
- `RecentBookCard.vue`：单本最近书籍摘要卡片（展示清洗书名、活跃编辑标记、作者与题材副标题、章数与紧凑字数、底栏轻文字结构状态与相对打开时间，悬停提供编辑与移除操作及完整路径提示）。
- `WorkbenchHubEmpty.vue`：工作台大厅 0 条记录时的居中拖放与添加书籍空态区。
- `BookMetadataFields.vue`：添加与编辑书籍弹窗复用的受控表单字段组（书名、作者、单级题材分类）。
- `AddBookDialog.vue`：添加书籍弹窗，支持选择本地文件后自动清洗书名并提取作者，确认后扫描摘要并加入书单（不强迫打开会话）。
- `BookEditDialog.vue`：编辑单本书籍书名、作者与题材分类的弹窗。
- `EncodingPicker.vue`：编码置信度徽标与手动切换编码弹层。
- `DiagnosticsPanel.vue`：按类别分组的结构诊断面板，支持跳转、忽略与批量并入上一章。
- `OutlineBatchActions.vue`：目录多选状态条与批量合并/保留/排除操作栏。
- `OutlineTree.vue`：虚拟滚动目录树，支持搜索、键盘导航与 F2 改名、多选与框选、相邻章合并、切分边界标注与底部统计栏。
- `OutlineRow.vue`：章节节点行，支持层级缩进、双通道处置样式、手动标记、切分首章标与双击/F2 改名。
- `outlineFocus.ts`：`OutlineTree` 专用的虚拟目录键盘解析、滚动定位与焦点恢复辅助。
- `DispositionMenu.vue`：节点处置、层级调整与撤销手动拆章下拉菜单。
- `SourcePreview.vue`：中央三态预览容器，统筹顶栏、原文视图、清洗对比、输出预览与拆章弹窗。
- `SourceTextViewer.vue`：双向分页虚拟滚动原文视图，协调阅读/文本双模式与共享右键菜单。
- `SourceTextLine.vue`：单行原文渲染单元，负责自适应行号槽原位拆章与阅读/文本双模式排版。
- `lineGutter.ts`：原文与输出预览共用的行号槽宽度与折行初始行高估算辅助。
- `SourceLineContextMenu.vue`：基于 `AppContextMenu*` 的正文行单实例共享右键菜单内容（在此拆章与复制此行/选中内容）。
- `sourceLineContextMenu.ts`：`SourceTextViewer` 专用的行右键菜单状态、选区读取与操作派发组合辅助。
- `SourcePreviewToolbar.vue`：基于容器查询的预览顶栏（上下章翻页、标题、并入提示、阅读/文本模式切换与三态视图分段控件）。
- `ChapterBreakDialog.vue`：正文行内手动拆章的标题与层级弹窗。
- `OutputFilePreview.vue`：渲染输出文件与独立目录（TOC）的虚拟滚动内容预览视图。
- `CleanDiffView.vue`：清洗前后左右并排差异样本视图。
- `StepPanel.vue`：承载五步表单标签页的右侧步骤面板。
- `StepPanelToggle.vue`：中央预览区与右侧步骤面板之间的分界线贴边拉耳（展开态跨线浮丸、收起态贴右缘拉耳）。
- `OutputPreview.vue`：底部输出计划摘要、含章节范围与子段标注的文件列表、单文件预览入口、阻断告警、另存配方与执行按钮。
