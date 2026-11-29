# Wails 绑定映射器 (`src/api/wails/mappers`)

负责在 Wails 生成的 Go DTO 模型与前端稳定领域类型之间进行受控转换，隔离未知枚举值与可选字段。

## 目录结构

- `response.ts`：枚举值白名单校验与参数字典规范化工具。
- `systemMapper.ts`：设置与系统信息模型映射。
- `updateMapper.ts`：版本检查结果、下载进度与统一更新状态快照映射。
- `recipeMapper.ts`：处理配方（`Recipe`）、识别/清洗/过滤/切分/输出配置与节点处置的双向映射。
- `workbenchMapper.ts`：会话快照、目录树、诊断、清洗报告、输出计划、最近文件与扫描文件映射。
- `taskPresetMapper.ts`：任务记录、任务进度、四类预设、规则命中与导入预览结果映射。
