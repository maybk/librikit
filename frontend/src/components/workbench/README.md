# 工作台领域组件 (`src/components/workbench`)

构成受管书库大厅、单书工作台顶栏、诊断抽屉、三栏目录/编辑视图与底部输出预览栏的领域组件。

## 目录结构

- `FileBar.vue`：单书工作台顶部工具条（合并入库标记、字数章数统计、低置信度编码提示、恢复原书入口、结构诊断入口与快速配方选择）。
- `BookCard.vue`：单本受管书籍摘要卡片（展示书名、副标题、章字统计、底栏汇总状态与打开时间，悬停提供编辑与删除入口）。
- `WorkbenchHubEmpty.vue`：工作台大厅 0 本书籍时的居中拖放与添加书籍空态区。
- `BookMetadataFields.vue`：添加与编辑书籍弹窗复用的受控表单字段组（书名、作者、单级题材分类）。
- `AddBookDialog.vue`：添加书籍弹窗，支持选择本地文件后自动清洗书名并提取作者，导入受管书库并停留在首页。
- `BookEditDialog.vue`：编辑单本受管书籍书名、作者与题材分类的弹窗。
- `EncodingPicker.vue`：编码置信度徽标与手动切换编码弹层。
- `DiagnosticsPanel.vue`：按类别分组的结构诊断面板，支持章节定位、展开收起、跳转、忽略/恢复及批量并入上一章。
- `OutlineHeaderBar.vue`：目录树顶栏，承载标题、批量勾选切换、章节搜索框与多选操作条。
- `OutlineBatchActions.vue`：目录多选状态条，提供取消多选、相邻章合并与受保护批量删章操作。
- `OutlineFooterBar.vue`：目录树底栏，展示章节/均字数统计与本书回收站入口按钮。
- `OutlineTrashDialog.vue`：本书章节回收站弹窗，支持单章恢复、全部恢复与二次确认清空回收站。
- `OutlineTree.vue`：虚拟滚动目录树，统筹单实例右键菜单、键盘导航、多选与框选、相邻章合并、批量删章/章节还原确认与回收站管理。
- `OutlineDialogs.vue`：目录树复用的批量删章与整章还原确认弹窗。
- `outlineDialogs.ts`：`OutlineDialogs` 配套的批量删章与整章还原确认状态组合辅助。
- `OutlineRow.vue`：章节行，支持层级缩进、已修改蓝点、手动拆章与切分首章标、双击改名、右键触发与行尾操作菜单。
- `OutlineContextMenu.vue`：基于 `AppContextMenu*` 的目录树单实例右键菜单（重命名、查看改动、还原本章、并入上下章、调级、多选合并与删章）。
- `ChapterActionMenu.vue`：章节行尾 `...` 下拉菜单，与右键菜单共享单章操作与末章删除保护。
- `outlineContextMenu.ts`：`OutlineTree` 专用的目录右键菜单状态与动作派发组合辅助。
- `outlineFocus.ts`：`OutlineTree` 专用的虚拟目录键盘解析、动作分发、滚动定位与焦点恢复辅助。
- `SourcePreview.vue`：中央内容区容器，统筹顶栏、阅读/文本查看器、按需懒加载章节编辑器、章节改动对比、清洗对比、输出预览与拆章弹窗。
- `SourcePreviewToolbar.vue`：基于容器查询的内容顶栏（上下章翻页、章节标题、编辑保存状态徽标、改动对比入口、阅读/文本/编辑与正文/清洗对比/输出预览切换）。
- `ChapterEditor.vue`：基于 CodeMirror 6 的章节正文与标题编辑器，支持自动保存、章内查找替换、跨章撤销历史保留与超大章节保护提示。
- `chapterEditorEngine.ts`：CodeMirror 6 核心编辑器封装（自绘光标、主题令牌绑定、本地化查找替换面板、按章 LRU 状态缓存、按书缓存回收与 IME 安全同步）。
- `ChapterDiffView.vue`：章节改动对比视图，展示标题与正文行级/字级差异，支持按差异块撤回与整章确认还原。
- `WorkbenchLeftPane.vue`：工作台左侧双标签容器（目录 / 搜索）。
- `BookSearchPanel.vue`：全书搜索输入、匹配选项与结果状态面板。
- `BookSearchResultList.vue`：按章分组的虚拟滚动搜索结果列表。
- `ChapterFindBar.vue`：阅读/文本模式悬浮章内查找条。
- `HighlightedText.vue`：基于纯文本切片的安全高亮渲染组件。
- `SourceTextViewer.vue`：虚拟滚动正文查看器，支持阅读/文本分界呈现、常规章完整浏览、超长章滚底续载、匹配高亮与行右键拆章。
- `sourceViewerModel.ts`：`SourceTextViewer` 专用的排版指标派生、行渲染投影与底部提示计算辅助。
- `sourceViewerVirtual.ts`：正文查看器的虚拟滚动测量、排版变更首行锚定、静默续读定位与自动续载逻辑。
- `ChapterEndNav.vue`：专注阅读模式章节末尾的上下章翻页导航栏。
- `ReadingThemeGrid.vue`：专注阅读主题选择与样文预览网格。
- `ReadingTypographyControls.vue`：阅读排版参数（字号、字体、行距、版心、首行缩进）控制组。
- `FocusReadingChrome.vue`：专注阅读模式下融入顶部窗口栏的书名、当前章名与章序进度展示。
- `FocusOutlineDrawer.vue`：专注阅读左侧边缘悬停与可固定常驻的虚拟滚动章节目录抽屉。
- `focusOutlineDrawer.ts`：`FocusOutlineDrawer` 专用的悬停防抖、外部点击收起、虚拟筛选与键盘导航辅助。
- `FocusReadingDock.vue`：专注阅读右侧半透明悬浮快捷控制胶囊。
- `FocusReadingSettingsDrawer.vue`：专注阅读右侧可固定停靠的主题与排版设置抽屉。
- `SourceWindowBanner.vue`：正文查看器前后窗口分页加载提示横幅。
- `SourceTextLine.vue`：单行正文渲染单元，负责自适应行号槽原位拆章与阅读/文本双模式排版。
- `lineGutter.ts`：正文与输出预览共用的行号槽宽度与折行初始行高估算辅助。
- `SourceLineContextMenu.vue`：基于 `AppContextMenu*` 的正文行单实例共享右键菜单内容（在此拆章与复制此行/选中内容）。
- `sourceLineContextMenu.ts`：`SourceTextViewer` 专用的行右键菜单状态、选区读取与操作派发组合辅助。
- `ChapterBreakDialog.vue`：正文行内手动拆章的标题与层级弹窗。
- `ReRecognizeImpactDialog.vue`：编码切换、重新识别或恢复原书前展示受影响编辑、回收站与清洗数量的破坏性确认弹窗。
- `OutputFilePreview.vue`：渲染输出文件与独立目录（TOC）的虚拟滚动内容预览视图。
- `CleanDiffView.vue`：按章节展示清洗前后左右并排差异样本并支持跳转定位的视图。
- `StepPanel.vue`：承载五步表单标签页的右侧步骤面板（含识别步骤源文件编码切换）。
- `StepPanelToggle.vue`：中央内容区与右侧步骤面板之间的分界线贴边拉耳（展开态跨线浮丸、收起态贴右缘拉耳）。
- `OutputPreview.vue`：底部输出计划摘要、虚拟滚动计划文件列表（含章节范围与子段标注）、单文件预览入口、阻断告警、另存配方与导出按钮。
- `SaveRecipeDialog.vue`：将当前工作台配置另存为新配方的弹窗。
