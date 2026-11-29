# Store 内部辅助模块 (`src/stores/helpers`)

封装复杂 Store 内部的无状态/局部状态流程编排，保持各 Store 体积紧凑清晰。

## 目录结构

- `workbenchSession.ts`：工作台会话生命周期、修订号单调采纳、识别/清洗/规划重算、配方应用保存与执行提交。
- `workbenchEdits.ts`：目录单选/多选/连续框选、节点处置与相邻合并、标题改名与手动插分/撤销流程。
- `workbenchPreview.ts`：预设配方合并、按章原子窗口加载（带会话缓存）与输出文件预览流程。
- `workbenchRecent.ts`：最近打开文件列表的刷新、单项移除与一键清空。
