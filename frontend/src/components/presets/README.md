# 预设管理领域组件 (`src/components/presets`)

四类预设（识别规则、清洗规则组、命名模板、配方）的列表、编辑器与导入导出组件。

## 目录结构

- `PresetList.vue`：支持拖拽与键盘排序、内置只读标识、启停切换、复制与删除的预设列表。
- `RuleEditor.vue`：识别规则编辑器（支持模板/正则、层级与字数上限）。
- `RuleTester.vue`：实时输入样本文本并展示命中行与解析序号的测试区。
- `CleanSetEditor.vue`：清洗规则组编辑器，复用 `CleanStep`。
- `NamingEditor.vue`：命名模板编辑器，复用 `NamingTemplateField`。
- `RecipeEditor.vue`：完整配方编辑器，复用五步表单组件并提示失效引用。
- `ImportPreviewDialog.vue`：支持 LibriKit 预设包与 Legado JSON 的预检导入弹窗。
- `ExportPresetDialog.vue`：导出预设 JSON 预览与一键复制弹窗。
- `PresetDialogs.vue`：恢复内置默认与删除预设的二次确认弹窗。
