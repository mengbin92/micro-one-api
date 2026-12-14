# Micro-One API v0.50.0 发布公告

> 2026-12-14 · 上一版：[v0.49.3](./release-v0.49.3.md) · [GitHub Release](https://github.com/mengbin92/micro-one-api/releases/tag/v0.50.0)

v0.50.0 是 **MINOR 版本**。本版修复 Relay、Billing、Identity、Channel 和运营控制台的评审问题。余额充值客户端须提交报价版本，Billing 升级前须执行两项迁移。

## 1. WebSocket 和预扣生命周期

**根因**　响应终态与预扣分开跟踪，旧终态可能认领后续请求。固定预扣到期时间也可能早于长请求完成。

**修复**　按响应 ID 绑定每轮预扣，连接保留最近完成轮次的身份，达到 32 轮后换连接。失败或取消且没有可计费用量时不扣费。普通预扣随 HTTP、WebSocket 和 gRPC 请求续租，最长两小时，已关闭预扣会返回明确错误。

**影响服务**　Relay、Billing。

## 2. 结算任务、额度和精确分摊

**根因**　过期清理、外部释放及 worker 状态更新缺少统一的认领边界。部分订阅抵扣经浮点往返可能偏差一个钱包最小单位，Key 和会话额度回写缺少可恢复记录。

**修复**　受理与释放共用预扣锁，结算任务只允许当前持有者更新状态。按固定点分摊订阅和钱包金额，在账本事务中登记额度回写，Identity 和 Redis 使用预扣标识去重。Channel 防止迟到事件覆盖当前周期，Relay 对每个 WebSocket 生成轮次执行用户 RPM 检查。

**影响服务**　Billing、Identity、Channel、Relay。

## 3. 概览、充值报价和启动补录

**根因**　运营概览将渠道样本与全量汇总混用，充值量在浏览器和服务端分别换算，渠道启动探测只读取首批数据。

**修复**　渠道汇总覆盖当前授权范围，支付概览只统计最近 8 笔已支付订单。Identity 提供同源报价，提交金额最多两位小数，报价变化时返回 409 和新报价；已有幂等订单保留冻结价格。Channel 遍历全部分页，并限制同时运行的探测数。Redis 实现移入数据层，清理废弃的计费批写。npm 锁文件统一使用官方仓库，保留版本和完整性校验值。

**影响服务**　Admin、Identity、Channel、Billing、Relay 和 Web。

## 兼容性说明

- Billing 增加 `154_add_settlement_claim_id.sql` 和 `155_create_billing_quota_writebacks.sql`，包含 MySQL、PostgreSQL 和 SQLite。两项迁移为新增结构。
- `GET /api/user/pay?amount=20.00` 取得报价。调用 `POST /api/user/pay` 或 `POST /api/user/amount` 时须在请求中提交 `quote_version`。
- Responses WebSocket 客户端应在完成 32 轮后重新建立连接。使用相同的 `Idempotency-Key` 可重试已受理的充值订单。

## 升级步骤

1. 备份 Billing 数据库，按方言应用迁移 154 和 155。
2. 先更新 Channel，再停止旧 Billing 异步 worker 并启动新 Billing。随后逐个更新 Admin、Relay、Identity，核对各服务健康状态。
3. 发布与 Identity 配套的 Web 静态资源。测试报价接口认证、静态资源版本和账务任务状态。 [部署手册](../deployment.md)
4. 需要回滚时恢复原服务镜像和 Web 静态资源，保留新增的数据库结构及已写入的额度回写记录。

## 验证

- 原评审的 12 条失败断言和 4 条对照均通过两轮。全仓 `make verify`、`go vet ./...`、前端 817 项测试通过。
- SQLite 增量升级、MySQL 和 PostgreSQL 迁移与账务回归通过。模拟支付场景在桌面及移动 Chrome 通过。
- 生产连续两轮通过五个服务的健康检查、镜像身份和 Web 摘要校验。154、155 已登记，额度回写无积压，公网 HTTPS 的报价接口要求登录。

## 完整变更日志

- `chore(deps): update minimatch to resolve Dependabot alerts`
- `chore(deps-dev): bump minimatch`
- `fix(relay): settle websocket responses against their own turn`
- `fix(billing): renew quota holds while requests stay active`
- `fix(billing): serialize settlement intake, release and recovery`
- `fix(billing): split wallet and subscription cost in fixed-point units`
- `fix(quota): persist final writebacks and enforce request windows`
- `fix(operations): align overview, recharge quotes and model backfill`
- `refactor(storage): isolate Redis adapters and retire unused billing code`
- `fix(relay): share quota renewals across ingress paths`
- `fix(build): make clean npm installs use one registry`
- `docs(release): v0.50.0`
