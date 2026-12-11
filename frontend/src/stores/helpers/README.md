# Store 内部辅助模块 (`src/stores/helpers`)

封装复杂 Store 内部的无状态/局部状态流程编排，保持各 Store 体积紧凑清晰。

## 目录结构

- `workbenchState.ts`：单书工作台核心响应式状态、全量与单章增量修订号单调采纳及可执行阻断派生状态。
- `workbenchLibrary.ts`：受管书籍列表刷新、文件名解析、单本/多路径导入、元数据更新及删除流程。
- `workbenchPreview.ts`：常规章完整加载与超长章分段缓存、自动续载及预览模式管理。
- `workbenchReading.ts`：单本书续读位置的防抖持久化、重开与模式切换静默恢复及恢复期防覆盖守卫。
- `workbenchSearch.ts`：左栏目录/搜索切换、防抖全书搜索、替换输入状态与高亮投影流程。
- `workbenchBookReplace.ts`：全书、单章与单条替换执行、编辑草稿冲刷、缓存失效同步与单槽位通知反馈。
- `workbenchChapterFind.ts`：阅读/文本模式章内查找与高亮投影流程。
- `workbenchPlan.ts`：输出文件预览、输出计划重算与按需清洗预览/陈旧失效流程。
- `workbenchEditor.ts`：正文三模式切换、章节编辑器草稿状态、防抖自动保存、超大章节拦截与单调编辑器缓存版本失效控制。
- `workbenchDiff.ts`：单章改动对比加载、按差异块撤回（含修订号冲突自刷新）与整章还原流程。
- `workbenchChapters.ts`：章节单选/多选/框选、改名调级、拆并章、删章撤销及回收站恢复/清空流程。
- `workbenchBook.ts`：单书打开/关闭、重切影响检查与重识别、应用清洗、预设配方应用与导出提交流程。
