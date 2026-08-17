# 现场采集数据版本迁移与恢复中心

平台围绕模板版本、离线包预检、字段映射、迁移执行、失败恢复与备份演练形成闭环。迁移使用可恢复分段检查点：一个分段的目标记录、行级账本与 checkpoint 在同一事务内提交。未知字段默认形成阻断风险，只有明确选择保留为元数据后才能继续。

## 目录与启动

领域规则在 `internal/domain/migration`，用例在 `internal/application/migration`，PostgreSQL 契约与迁移在 `internal/repository/postgres` 和 `migrations`，HTTP API 在 `/api/v1`，Vue 前端位于 `web`。

```bash
cp .env.example .env
go run ./cmd/server
go test ./...
go test -race ./...
go vet ./...
```

`docker-compose.yml` 启动 PostgreSQL 和 Go 服务。演示数据包含已发布/已停用模板、带未知字段的数据包以及部分失败迁移。所有导出、备份、通知和作业均使用本地适配器，不调用网络服务。

## 状态规则

模板：`draft -> pending_approval -> published -> deactivated`。迁移：`draft -> previewed -> confirmed -> running -> completed/partial_failed -> recoverable/rolled_back`。确认时会重新校验模板仍为当前发布版本；同一预演和幂等键只能生成一个执行批次。
