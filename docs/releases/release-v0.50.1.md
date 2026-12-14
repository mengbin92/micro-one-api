# Micro-One API v0.50.1 发布公告

> 2026-12-14 · 上一版：[v0.50.0](./release-v0.50.0.md)（2026-12-14）· [GitHub Release](https://github.com/mengbin92/micro-one-api/releases/tag/v0.50.1)

v0.50.1 是 **PATCH 修复版本**。本版统一结算重放、会话准入和预扣失效处理，修正多笔订阅分摊、WebSocket 用量及充值重试。**升级应用前依次执行 Billing 迁移 156、157**。

## 修复内容

### 1. 结算重放与额度回写

**根因**　同步提交可能覆盖已受理任务的用量。Key 删除后，回写重试即使已有成功回执也无法确认。

**修复**　在同一预扣事务内核对首次受理的摘要，拒绝冲突载荷。按原用户、Key、预扣与金额确认回执。永久拒绝保留记录供核对，暂时失败继续重试。

**影响服务**　Billing、Identity、Relay。

### 2. 会话校验、预扣租约和 WebSocket 用量

**根因**　会话参数可能直到结算才被拒绝。预扣失效后上游仍可继续执行。仅含总量或缓存量的终态会丢失计量字段。

**修复**　普通和编排入口在预扣前校验会话范围。明确失去预扣时取消执行，暂时的网络错误仍可在有效期内恢复。解析失败及取消终态时保留独立用量桶。

**影响服务**　Relay、Billing。

### 3. 多笔订阅抵扣与充值重试

**根因**　浮点累计会影响最终分摊。等值金额的不同文本格式会生成不同的支付尝试。

**修复**　日、周、月窗口及冻结额统一按八位小数累计，钱包保留四位。未决订单按支付渠道与报价整数分复用幂等键。

**影响服务**　Billing、共享订阅域、Web 控制台。

### 4. 构建工具链和网络依赖

**根因**　上一版构建输入使用了需更新的 Go 工具链和网络库。

**修复**　将构建工具链固定至 Go 1.27.5，更新 `golang.org/x/net` 至 v0.64.0 和 `golang.org/x/crypto` 至 v0.60.0。

**影响服务**　所有 Go 镜像及 CI 构建。

## 兼容性说明

- 普通会话标识最多 256 字节，组名最多 128 字节。非法输入在准入阶段拒绝。
- 内部 `ConsumeTokenQuota` 区分金额冲突和无匹配回执的目标缺失。回写表的 `review_reason` 非空时暂停自动领取，需人工核对。
- 156 将 PostgreSQL 的三个订阅累计字段扩大至 `NUMERIC(18,8)`。MySQL 已有对应精度，SQLite 在应用层处理，这两种方言仍需登记 156。157 为三库新增待核对原因列。历史账本不重算。

## 升级步骤

1. 备份 Billing 数据库、Compose 配置和 Web 静态资源，保存当前服务镜像的回滚标签。
2. 使用匹配方言的迁移目录，在 Billing 库依次执行 `156_align_subscription_usage_precision` 和 `157_add_quota_writeback_review`。确认两条版本记录和列定义。PostgreSQL 应预留表锁窗口。
3. 先更新 Billing 全部实例，确保旧 worker 已退出，再更新 Identity、Relay 和其余 Go 进程。发布与服务配套的 Web 静态资源。
4. 核对健康检查、版本与前端资源摘要。复查结算冲突、过期预扣和待核对记录。回退保留新增列与原回执，避免旧 worker 自动领取待核对的任务。

## 验证

- 本地 Go 构建、vet 与 `make verify` 通过。Web 单测 819 项通过，桌面和移动浏览器模拟充值均通过。
- SQLite、MySQL、PostgreSQL 的首次受理、分摊、过期竞争和回写回归通过。MySQL 与 PostgreSQL 迁移冒烟通过。
- 六条 HTTP 路径均在预扣和转发前拒绝超长会话标识。独立压测中 51,200 次本地结算方法调用有 12,800 次预期冲突，非预期错误为零。该数字不代表线上容量。

## 完整变更日志

- `fix(deps): patch Go HTTP and x/net security advisories`
- `fix(billing): bind final settlement to the accepted payload`
- `fix(relay): validate metered session scope before forwarding`
- `fix(relay): cancel active execution when quota coverage ends`
- `fix(subscription): preserve window precision across split usage`
- `fix(relay): retain standalone usage buckets on websocket terminals`
- `fix(web): reuse pending recharge attempts by quoted cents`
- `fix(identity): confirm durable quota receipts after key deletion`
