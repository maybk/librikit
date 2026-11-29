# 合并领域组件 (`src/components/merge`)

多文件合并页面的列表排序与选项配置组件。

## 目录结构

- `MergeInputList.vue`：支持拖拽与键盘调序的待合并文件列表，提供逐文件编码覆盖、大小展示、快速预览与移除。
- `MergeFilePreviewDialog.vue`：单文件前 80 行解码预览与实时切换编码弹窗。
- `MergeOptions.vue`：合并书名、文件名生成卷/章标题（含实时示例）、文件间空行与预览合并面板。
