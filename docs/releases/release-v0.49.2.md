# Micro-One API v0.49.2 发布公告

> 2026-12-01 · 上一版：[v0.49.1](./release-v0.49.1.md) · [GitHub Release](https://github.com/mengbin92/micro-one-api/releases/tag/v0.49.2)

v0.49.2 是 **PATCH 修复版本**。本版恢复可备份 Passkey 的正常登录，修正登录失败提示，并更新 Relay 的 WebSocket 连接复用校验。既有客户端继续使用原有接口。升级 Identity 前须应用迁移 153。

## 1. 可备份 Passkey 登录

**根因。** 注册成功后，Identity 保存了公钥和签名计数，遗漏了认证器的备份资格等标志。后续登录读取到零值，合法的可备份凭据也会被 WebAuthn 一致性校验拒绝。登录页把这类主验证失败误报为动态验证码错误。

**修复与影响。** Identity 保存经过验证的认证器标志，并在后续成功断言后更新记录。Web 分别提示通行密钥与第二因子错误。已开启双重认证的账号仍需完成第二因子才能建立会话。 [C1 真机记录与隔离回归](../runbooks/c1-passkey-acceptance-2026-11-12.md)

## 2. Relay WebSocket 握手指纹

**根因与修复。** Responses WebSocket 连接池原先直接对握手信息计算摘要。本版为每个连接池生成随机密钥，以 HMAC-SHA256 计算并比较握手指纹，再决定能否复用连接。影响服务为 Relay Gateway。 [连接池实现](../../internal/server/openai_ws_pool.go)

## 兼容性说明

- Identity 迁移 153 为 MySQL、PostgreSQL 和 SQLite 的 `identity_passkey` 增加 `authenticator_flags`。已有记录保留，新增列默认值为 0。旧记录沿用原有校验语义。
- 在旧版注册的可备份凭据需要重新注册，才能保存注册阶段的备份资格。保留一个已验证的登录会话或其他登录方式，先登记并验证新凭据，再按需吊销旧凭据。现有密码、MFA 和恢复码继续有效。

## 升级步骤

1. 保存 Identity、Relay、Web 的回滚点并备份 Passkey 表。在 Identity 所属数据库应用对应方言的 `153_add_passkey_authenticator_flags`，核对迁移记录、列默认值和既有凭据数量。
2. 更新 Identity 和 Relay 的镜像。Web 静态目录由宿主机挂载，先上传资源并核对摘要，最后切换首页。 [部署手册](../deployment.md)
3. 检查服务健康、Web 首页与资源，再以新注册的临时凭据完成登录及第二因子验证。回滚时恢复旧镜像、Compose 配置和 Web 备份，保留新增列与凭据记录。

## 验证

- [x] 公开签名样本在修复前复现备份资格不一致。修复后同一断言通过，旧零值记录仍拒绝不匹配的断言。
- [x] SQLite、MySQL 8.4、PostgreSQL 18 的凭据存储与更新专项均通过 race。SQLite 从 149 表结构升级至 153 后，既有行原字段一致，新列为 0。
- [x] 桌面及移动视口的 Chrome 均通过真实 Identity 与管理入口的隔离流程。虚拟可备份凭据完成注册和签名，账号在第二因子验证成功后进入仪表盘。
- [x] `make verify` 全部门禁通过，含前端 817 项测试、229 项关键覆盖用例及生产构建。OCR 高强度评审覆盖 8 个选中变更，唯一反馈为登录按钮表达式的可读性，复核未发现阻断发布的问题。
- [x] 12 月 1 日生产 Identity 迁移 153 已登记一次，迁移前后均为 1 条凭据，原凭据标志为 0。凭据表和 Web 回滚副本均已校验。
- [x] Identity 与 Relay 的 linux/amd64 容器均运行，重启数为 0，两者源码摘要均以 `d6b6ea967d7e3a9a` 开头。九个常驻服务均在运行。两项服务自本次启动以来日志中 fatal/panic 命中均为 0，镜像回滚标签为 `rollback-20261201-171922`。
- [x] Web 挂载目录中本次 88 个文件摘要一致。公网登录页、入口脚本和登录脚本与本地构建逐字节相同。Admin/Relay 的公网健康检查返回 200，匿名模型列表返回 401。公网 Passkey 登录挑战返回 200，RP、challenge 与 ceremony 均通过核对。
- [ ] 生产新凭据的桌面与手机注册、登录、吊销及吊销后拒绝待真机复验。

## 完整变更日志

- `docs(runbook): record the full review and production settlement verification`
- `docs(runbook): record admin session and Redis backup verification`
- `fix(relay): key WebSocket handshake fingerprints`
- `fix(ci): refresh WebSocket pool RBAC source digest`
- `docs(backup): distinguish recovery drill results from the stopped schedule`
- `docs(deploy): list all required MySQL Compose settings`
- `docs(release): align current release and deployment references`
- `docs(release): record the verified scope of redemption exports`
- `docs(acceptance): record Passkey and rerank readiness checks`
- `fix(identity): preserve WebAuthn flags across passkey sign-ins`
- `docs(acceptance): distinguish desktop enrollment from failed assertions`
- `docs(release): v0.49.2`
