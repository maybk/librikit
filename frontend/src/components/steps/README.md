# 五步处理表单组件 (`src/components/steps`)

由单书工作台步骤面板与预设配方编辑器共同复用的五步配置表单。

## 目录结构

- `RecognitionStep.vue`：自动与手动章节识别配置（模式切换、规则选择、自定义表达式编辑，工作台下支持本地草稿与显式重新识别）。
- `recognitionForm.ts`：识别配置克隆、等价比对、默认手动规则回退与本地草稿表单状态编排。
- `RecognitionScoreCard.vue`：自动识别胜出规则五维得分条与次优候选展示卡片。
- `CleanStep.vue`：清洗规则组选择及内置/自定义清洗规则编排。
- `CleanApplyCard.vue`：受影响章数摘要、全书应用清洗入口与二次确认弹窗。
- `CleanBuiltinRuleRow.vue`：单条内置清洗规则的开关、参数面板与命中行跳转。
- `CleanUserRuleRow.vue`：单条自定义清洗规则编辑行（支持 `replace` / `delete-line` / `delete-block` 及正则/大小写选项）。
- `FilterStep.vue`：章节过滤主开关与 AND/OR 条件构建器。
- `FilterConditionRow.vue`：单条过滤条件编辑行。
- `SplitStep.vue`：五种切分模式分段控件及动态参数输入。
- `OutputStep.vue`：输出格式、编码、换行符、命名模板、目录位置与冲突策略。
- `OutputFormatOptions.vue`：TXT 与 Markdown 格式专属输出选项块。
- `NamingTemplateField.vue`：命名预设选择、占位符快捷插入与按切分模式联动的实时示例文件名预览。
