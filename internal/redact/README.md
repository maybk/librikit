# 敏感凭据与日志脱敏 (`internal/redact`)

提供零内部依赖的敏感文本遮蔽工具，保障运行日志与路径输出的脱敏一致性。

## 目录结构

- `text.go`：脱敏常量、敏感字段名判定、多行文本脱敏编排、URI 凭据与 Bearer / Basic 令牌遮蔽。
- `kv.go`：独立赋值、引号与 JSON 转义感知的键值/嵌套容器扫描及 HTTP 认证头遮蔽。
- `network.go`：非回环地址与目标键值脱敏及自定义替换回调。
- `pseudonymize.go`：单次导出作用域的分类伪匿名化，保留回环与排障关联。
- `literal.go`：回环地址判定与保护键名/伪匿名标签的敏感字面量替换。
- `path.go`：三端用户主目录路径中的用户名脱敏。

## 开发规范

- **零内部依赖**：严禁导入 `librikit/internal/*`、`librikit/libricore/*` 或 Wails。
- **宁严勿漏**：未闭合引号等截断行按行尾遮蔽以防尾部泄漏；单行编排集中在 `text.go`。

## 验证

```bash
go test -race ./internal/redact/...
```
