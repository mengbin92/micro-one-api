# C1：Passkey 无密码登录

2026-11-12 建档，2026-12-01 复核（北京时间）。**生产桌面注册已通过。桌面登录在 Passkey 主验证阶段受阻，修复已通过隔离回归并随 v0.49.2 部署。吊销及移动端真机验收待补。** [当前路线图](../design/next-stage-plan-2026-11-08.md) · [生产部署](../releases/release-v0.46.3.md#验证)

## 执行摘要

Passkey（WebAuthn）注册/登录随 v0.41.0 发布（identity `dd347f03`、web `777d9fbd`、rbac `cf0e7318`），复用安全中心做凭据管理。功能保持暗开关：未配置 `IDENTITY_PASSKEY_RP_ID` / `IDENTITY_PASSKEY_ORIGIN` 时 ceremony 返回 503 `MFA_UNAVAILABLE`（内部 reason 不外泄）。

## 验收结果

| 状态 | 检查项 | 结果 |
|------|--------|------|
| ✅ | 单元/集成门禁 | identity 包测试、全仓 `make test-unit`（126 包）、`make test-race`、`make migration-check` 全绿 |
| ✅ | 生产迁移 149 | 运行账号 DML-only 且 root@'%' 锁定，按 147/148 先例用本地 root socket 手工落 DDL；`identity_passkey` 表结构与迁移文件一致 |
| ✅ | schema_migrations | 已登记 `149_create_identity_passkey` |
| ✅ | 运行账号授权 | `iamd_identity_*` 获 `identity_passkey` 的 SELECT/INSERT/UPDATE/DELETE；模板沉淀为 `migrations/manual/149_passkey_runtime_grants.example.sql` |
| ✅ | 生产部署 | identity-service v0.41.0 运行中，日志无权限报错 |
| ✅ | 暗开关行为 | `POST /api/user/security/passkey/login/begin` → 503 `MFA_UNAVAILABLE`（非 404，路由存在） |
| ✅ | 生产 RP 配置及挑战烟测（2026-11-20） | 以已核对的 HTTPS 控制台 Origin 与主机名设置 `IDENTITY_PASSKEY_RP_ID` / `IDENTITY_PASSKEY_ORIGIN`，随 v0.46.3 同次重启 Identity。公网 begin 返回 200，RP ID、challenge 和 ceremony 均校验通过。 |
| ✅ | 桌面真实注册（2026-12-01） | Chrome 安全中心显示临时凭据，生产注册成功审计与凭据创建时间一致。 |
| ❌ | 桌面登录（修复前） | 注册后连续三条主验证失败审计，尚未进入第二因子。 |
| ⏳ | 后续真机验收 | 修复后用新注册的桌面凭据复测登录、吊销及吊销后拒绝，另验移动端与恢复码。 |

11 月 20 日按维护者决定保留「待验收」。生产探测验证 RP 与挑战，尚缺可与桌面和移动测试对应的注册、登录及吊销审计。

## 2026-12-01 复核

- 使用临时测试用户名从公网发起登录挑战，HTTP 200。RP ID 与控制台 Origin 匹配，challenge 可解码，ceremony 非空。桌面注册前，生产凭据与三类成功审计均为 0。
- Identity 业务和数据层的 Passkey 专项通过。凭据存储用例在隔离 SQLite、MySQL 8.4 和 PostgreSQL 18 上分别通过。前端登录页、安全中心和 WebAuthn 转换的三个测试文件共 39 项通过。浏览器凭据交互使用测试替身。

北京时间 16:39:29，桌面临时凭据写入生产。安全中心显示“最近使用：从未”，同一账号有一条匹配名称的凭据，创建时间与唯一一条成功的 `credential.passkey.enroll` 审计一致。此时凭据的 `last_used_at` 为 0。

### 桌面登录与隔离回归

16:49:57 前，生产共记录三次 Passkey 主验证失败，均无克隆计数器告警。凭据的最近使用时间仍为 0，用户当时看到“验证码无效、过期或已使用”。该阶段由 Identity 校验 WebAuthn 断言，尚未要求输入第二因子。生产审计仅记录验证结果，未细分签名或注册属性错误。

使用公开 ES256 签名样本复现了可备份凭据的兼容问题：同一断言保留注册时的备份资格标志后通过，旧凭据转换路径则报 `Backup Eligible flag inconsistency`。迁移 153 新增 `authenticator_flags`，Identity 保存注册标志并在验证成功后持久化库返回的更新值。既有行沿用零值，原本可备份的旧凭据需要经过正常注册获得新记录。

修复后，同一签名样本通过，旧零值与可备份断言不匹配时仍被拒绝。SQLite、MySQL 8.4、PostgreSQL 18 的凭据往返通过 race。真实 Identity 和管理入口的 Chrome 隔离测试在桌面及移动视口均通过，虚拟可备份凭据完成注册、主验证、第二因子和登录。 [签名回归](../../app/identity/internal/biz/passkey_test.go) · [存储回归](../../app/identity/internal/data/passkey_test.go) · [浏览器回归](../../web/e2e/a2-security.spec.ts)

### 12 月 1 日生产更新

迁移 153 已应用，迁移前后凭据行数均为 1，旧行标志为 0。Identity 与 Web 的新制品已上线。公网登录页及登录脚本与构建制品一致，公网挑战返回 200。该次烟测覆盖登录起点，使用新凭据完成真实设备签名、第二因子和吊销仍待验收。 [生产验证与回滚](../releases/release-v0.49.2.md#验证)

## 待维护者验收项

1. 更新后在已登录的安全中心注册新的临时桌面凭据，再到独立会话用它登录并完成第二因子验证。移动端另行注册临时凭据并登录。
2. 吊销临时凭据并确认旧凭据无法再次登录，核对第二因子及恢复码路径。

## 回滚

恢复 11 月 20 日部署前的 Identity Compose 配置可撤回 RP 启用。迁移 149 为纯新增表，回滚保留该表和已有凭据记录。 [v0.46.3 回滚边界](../releases/release-v0.46.3.md#升级步骤)
