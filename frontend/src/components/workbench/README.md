# 工作台领域组件 (`src/components/workbench`)

构成受管书库大厅、单书工作台顶栏、诊断抽屉、三栏目录/编辑视图与底部输出预览栏的领域组件。

## 目录结构

- `FileBar.vue`：单书工作台顶部工具条（合并入库标记、编码切换、字数章数统计、结构诊断入口与快速配方选择）。
- `BookCard.vue`：单本受管书籍摘要卡片（展示书名、活跃打开标记、作者与题材副标题、章数/字数/已编辑/回收站徽章、健康度与相对打开时间，悬停提供编辑与删除入口）。
- `WorkbenchHubEmpty.vue`：工作台大厅 0 本书籍时的居中拖放与添加书籍空态区。
- `BookMetadataFields.vue`：添加与编辑书籍弹窗复用的受控表单字段组（书名、作者、单级题材分类）。
- `AddBookDialog.vue`：添加书籍弹窗，支持选择本地文件后自动清洗书名并提取作者，导入受管书库并停留在首页。
- `BookEditDialog.vue`：编辑单本受管书籍书名、作者与题材分类的弹窗。
- `EncodingPicker.vue`：编码置信度徽标与手动切换编码弹层。
- `DiagnosticsPanel.vue`：按类别分组的结构诊断面板，支持跳转、忽略与批量并入上一章。
- `OutlineHeaderBar.vue`：目录树顶栏，承载标题、批量勾选切换、章节搜索框与多选操作条。
- `OutlineBatchActions.vue`：目录多选状态条，提供取消多选、相邻章合并与受保护批量删章操作。
- `OutlineFooterBar.vue`：目录树底栏，展示章节/均字数统计与本书回收站入口按钮。
- `OutlineTrashDialog.vue`：本书章节回收站弹窗，支持单章恢复、全部恢复与二次确认清空回收站。
- `OutlineTree.vue`：虚拟滚动目录树，统筹单实例右键菜单、键盘导航与 F2 改名、多选与框选、相邻章合并、批量删章确认与回收站管理。
- `OutlineRow.vue`：章节行，支持层级缩进、已编辑圆点、手动拆章与切分首章标、双击/F2 改名、右键触发与行尾操作菜单。
- `OutlineContextMenu.vue`：基于 `AppContextMenu*` 的目录树单实例右键菜单（在任意右侧模式下均可触发重命名、并入上下章、调级、多选合并与删章）。
- `ChapterActionMenu.vue`：章节行尾 `...` 下拉菜单，与右键菜单共享单章操作与末章删除保护。
- `outlineContextMenu.ts`：`OutlineTree` 专用的目录右键菜单状态与动作派发组合辅助。
- `outlineFocus.ts`：`OutlineTree` 专用的虚拟目录键盘解析、动作分发、滚动定位与焦点恢复辅助。
- `SourcePreview.vue`：中央内容区容器，统筹顶栏、阅读/文本查看器、章节编辑器、清洗对比、输出预览与拆章弹窗。
- `SourcePreviewToolbar.vue`：基于容器查询的内容顶栏（上下章翻页、章节标题、编辑保存状态徽标、阅读/文本/编辑三模式切换与正文/清洗对比/输出预览三态切换）。
- `ChapterEditor.vue`：章节正文与标题编辑器，支持自动保存状态提示、`Cmd/Ctrl+S` 立即落盘与超大章节安全保护提示。
- `SourceTextViewer.vue`：双向分页虚拟滚动正文查看器，支持章首标题横幅、阅读/文本双模式排版、空正文提示与行右键拆章。
- `SourceWindowBanner.vue`：正文查看器前后窗口分页加载提示横幅。
- `SourceTextLine.vue`：单行正文渲染单元，负责自适应行号槽原位拆章与阅读/文本双模式排版。
- `lineGutter.ts`：正文与输出预览共用的行号槽宽度与折行初始行高估算辅助。
- `SourceLineContextMenu.vue`：基于 `AppContextMenu*` 的正文行单实例共享右键菜单内容（在此拆章与复制此行/选中内容）。
- `sourceLineContextMenu.ts`：`SourceTextViewer` 专用的行右键菜单状态、选区读取与操作派发组合辅助。
- `ChapterBreakDialog.vue`：正文行内手动拆章的标题与层级弹窗。
- `ReRecognizeImpactDialog.vue`：编码切换或重新识别前展示正文编辑、回收站与全书清洗重置影响的破坏性确认弹窗。
- `OutputFilePreview.vue`：渲染输出文件与独立目录（TOC）的虚拟滚动内容预览视图。
- `CleanDiffView.vue`：按章节展示清洗前后左右并排差异样本并支持跳转定位的视图。
- `StepPanel.vue`：承载五步表单标签页的右侧步骤面板。
- `StepPanelToggle.vue`：中央内容区与右侧步骤面板之间的分界线贴边拉耳（展开态跨线浮丸、收起态贴右缘拉耳）。
- `OutputPreview.vue`：底部输出计划摘要、含章节范围与子段标注的文件列表、单文件预览入口、阻断告警、另存配方与导出按钮。
