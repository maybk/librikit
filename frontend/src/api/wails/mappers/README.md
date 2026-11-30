# Wails 绑定映射器 (`src/api/wails/mappers`)

负责在 Wails 生成的 Go DTO 模型与前端稳定领域类型之间进行受控转换，隔离未知枚举值与可选字段。

## 目录结构

- `response.ts`：枚举值白名单校验与参数字典规范化工具。
- `systemMapper.ts`：设置与系统信息模型映射。
- `updateMapper.ts`：版本检查结果、下载进度与统一更新状态快照映射。
- `recipeMapper.ts`：处理配方（`Recipe`）及识别、清洗、过滤、切分、输出配置的双向映射。
- `workbenchMapper.ts`：受管书籍清单、摘要、目录与回收站、章节窗口/编辑内容及结构操作结果映射。
- `workbenchPreviewMapper.ts`：书籍打开快照、清洗报告、输出计划与输出渲染预览结果映射。
- `mergeMapper.ts`：多文件合并扫描结果与单文件首段预览映射。
- `taskPresetMapper.ts`：任务记录、任务进度、四类预设、规则命中与导入预览结果映射。
