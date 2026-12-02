# Store 内部辅助模块 (`src/stores/helpers`)

封装复杂 Store 内部的无状态/局部状态流程编排，保持各 Store 体积紧凑清晰。

## 目录结构

- `workbenchState.ts`：单书工作台核心响应式状态、全量与单章增量修订号单调采纳及可执行阻断派生状态。
- `workbenchLibrary.ts`：受管书籍列表刷新、文件名解析、单本/多路径导入、元数据更新及删除流程。
- `workbenchPreview.ts`：常规章完整加载与超长章分段 LRU 缓存、自动续载及预览模式管理，对外聚合规划与清洗预览能力。
- `workbenchSearch.ts`：左栏目录/搜索切换与防抖可取消全书搜索流程。
- `workbenchChapterFind.ts`：阅读/文本模式章内查找与正文统一高亮投影。
- `workbenchPlan.ts`：输出文件预览、输出计划重算与按需清洗预览/陈旧失效流程。
- `workbenchEditor.ts`：正文三模式切换、章节编辑器草稿状态、防抖自动保存、超大章节拦截与按书编辑器缓存回收钩子。
- `workbenchDiff.ts`：单章改动对比加载、按差异块撤回（含修订号冲突自刷新）与整章还原流程。
- `workbenchChapters.ts`：章节单选/多选/框选、改名调级、拆并章、删章撤销及回收站恢复/清空流程。
- `workbenchBook.ts`：单书打开/关闭、重切影响检查与重识别、应用清洗、预设配方应用与导出提交流程。
