# 项目 TODO

> 最后核对为 2026-12-14（北京时间）。
>
> **当前执行入口**为 [计价核验、备份恢复与真实用户验收](./design/next-stage-plan-2026-11-08.md)。
>
> **发布基线**为 [v0.50.1](./releases/release-v0.50.1.md)。生产验收见[部署与结算核对记录](./runbooks/v0.50.1-production-2026-12-14.md)。

## 第二轮代码评审

- [x] 已完成 R01–R07 本地修复与独立验收。[结算、租约、用量和回写](./design/llm-billing-explained.md)、[会话准入](./design/subscription-account-quota-follow-up.md)、[订阅分摊](./design/subscription-priority-deduction-design.md)、[充值重试](./design/current-architecture.md)已同步。三库计算与迁移、桌面及移动模拟支付已通过。
- [x] v0.50.1 发布及生产部署。先备份并应用 Billing 迁移 156、157，再切换十个应用容器与 Web。补齐回写表最小权限后，原有四笔失败任务自动完成，消费账和 Identity 回执均覆盖四笔。冲突、租约失效与分摊边界在隔离环境验证，未在生产制造异常或人工调账。

## 当前阶段待办

P1–P3 表示建议处理顺序。完整退出条件及证据见[当前路线图](./design/next-stage-plan-2026-11-08.md)。

### 已实现，待验收

- [ ] **P1 · C1 Passkey**。12 月 1 日桌面真实注册通过，生产凭据与成功审计一致。旧版桌面主验证失败，修复已通过隔离回归并上线，待新注册凭据的桌面登录和吊销、移动端完整验收及恢复码回归。 [C1 记录](./runbooks/c1-passkey-acceptance-2026-11-12.md)
- [ ] **P1 · C2 Rerank**。隔离结算回归通过。12 月 1 日生产目录、上游模型映射及价目均未检出重排标识，待确认上游渠道、模型价格和小额预算，实测 quota、账单及 usage。 [C2 记录](./runbooks/c2-rerank-acceptance-2026-11-12.md)
- [ ] **P1 · v0.46.3 真实业务验收**。生产交付与 Billing 对账热修复已通过。待真实续期、语音终态与截断、管理写与审计翻页、通知及 Redis 恢复场景。 [发布验收](./releases/release-v0.46.3.md#验证)
- [ ] **P1（启用时）· A1 Turnstile**。11 月 20 日生产回读为关闭，site key 和 secret 均未注入。配置后补真实挑战验收。 [A1 记录](./runbooks/a1-self-service-acceptance-2026-10-27.md)
- [ ] **P2 · 独立 usage 留证**。原窗口跨 3 个版本，完整 Chat 终态均为 `unsupported`。新版本的 48 个初样均为 `verified`，待同版本及配置 48 小时、协议与样本量、amd64 性能、真实收件及 ACK。 [观察手册](./runbooks/upstream-usage-observation.md#8-未完成与未验证)
- [ ] **P2 · 新增 usage producer 生产验收**。Relay 已部署逐轮留证和探针接线，待验证生产 Log 收件与 ACK。 [观察手册](./runbooks/upstream-usage-observation.md)
- [ ] **P2 · 实时语音扩展生产验收**。Billing、Relay 和 TTS 公网反代已部署，Realtime 与 TTS 的公网无凭据握手均返回 401。待核对真实音频、逐轮账本及截断释放。 [语音验收](./runbooks/step-plan-model-compatibility-2026-11-18.md#2026-11-20-增量部署)
- [ ] **P2 · Kimi 设备码 OAuth 生产验收**。Channel 和 Web 已部署，设备码客户端尚未配置。待上游批准注册后验证真实授权、refresh token 轮换和选路。 [绑定手册](./runbooks/subscription-oauth-binding-runbook.md#34-kimi-设备码授权)
- [ ] **P2 · Executor 全量准入**。11 月 20 日生产复核仍缺同入口、协议及时段的可比流量，正式七天未起算。 [观察手册](./design/v0.23-executor-observation.md)
- [ ] **P2（外部条件）· 微信 Native、原生 Gemini、订阅账号**。微信待真实商户实付回调与发放。Gemini 采用 Go SDK 最新稳定版，账号待确认。订阅账号待真实 OAuth 轮换及多副本故障切换，专属组待固定组令牌及生产端到端证据。 [路线图](./design/next-stage-plan-2026-11-08.md#3-已实现待验收)
- [ ] **P2（保留）· 上游供应商账单证据**。扫描按既有决定停用，历史核验保留 `pending`。新核验须具备最终报告、执行覆盖及 owner。渠道 1 未提供记账接口，接口对账为 `N/A`，实际采购扣费保留 `unknown`。 [账务证据](./runbooks/vendor-evidence-overdue-2026-10-26.md#2026-11-20-渠道-1-账务证据)

### 未实现

- **P3（范围外）· 管理化备份扩展**。PostgreSQL/SQLite 后台备份、Redis Cluster/副本、在线备份、生产覆盖恢复和 PITR 尚未覆盖。 [B3 契约](./design/b3-managed-backup-contract-2026-10-30.md)

### 未立项

| 候选优先级 | 事项 |
| --- | --- |
| P2 | C3 原生 Bedrock/Vertex，C4 Gemini CLI/Code Assist 等订阅平台。先确认真实客户、授权来源和计价。 |
| P3 | C5 账号有界排队，C6 持续返佣与推广中心，C7 图片编辑与异步图片任务，C8 视频/音乐任务，C9 插件运行时与表达式计价。 |

候选优先级用于安排评估，正式优先级与排期在立项时确认。 [候选池](./design/next-stage-plan-2026-11-08.md#5-未立项)

### 已完成与运维跟踪

- [x] **N2 异地备份下线**。11 月 20 日经维护者确认，异地备份 worker 与独立 MinIO 均已停止并取消自动启动。下线时控制库仍为 `enabled=true`，实际调度已停止，异地归档目录已缺失。 [下线记录](./runbooks/n2-offsite-recovery-2026-11-09.md#异地备份下线)

A1–A4、B1–B4 工程和生产部署已完成。B1 日历已延至 2027-12-31。 [归档计划](./design/next-stage-plan-2026-10-26.md)

- [x] **P2 · 受限固定组 Key**。支持到期时间、有限 Token 配额和白名单，沿用二次验证。隔离链路及桌面、移动验证通过，Identity、Admin、Web 已更新生产。 [签发说明](./runbooks/routing-groups-runbook.md#56-签发短期固定组-key)
- [x] **P1 · N1 跨时段计价**。13:59:57.146 预扣，14:00:01.420 收到完整终态，唯一账本按闲时价结算订阅 49 quota，钱包扣 0。上游原始数字与账本一致，独立观察解析问题继续单列。 [N1 记录](./runbooks/n1-pricing-closure-2026-11-14.md)
- [x] **P2 · Billing MySQL 对账索引回归**。新装和混合排序规则的隔离库均使用 `PRIMARY / eq_ref`，三库金额回归通过。生产已上线并验证相同索引访问及自然对账 #1455。 [发布验收](./releases/release-v0.47.0.md#验证)
- [x] 核对远端分支/tag 与既有证据，建立新规划草案并同步入口。
- [x] 维护者授权 N1 只读核账；完成逐模型分类、2,971 笔七天账本及监控取证。
- [x] N2 异机直连、当前停写窗口、每 24h/保留 7 份已获维护者确认。
- [x] N3 首批范围：`admin` 密码登录、GitHub OAuth 条件核对及二维码绑定；GitHub 应用已新建并安全交接凭据。
- [x] N3 GitHub 四项运行配置已启用，公网 provider/重定向核对通过，原镜像及 MFA 状态保留。
- [x] N3/N4 真实授权、实际验证器、恢复码消费、两个全局强制策略、公告与本人模型真实旅程均完成；见 [N3 记录](./runbooks/n3-mfa-auth-acceptance-2026-11-11.md) 与 [N4 记录](./runbooks/n4-announcements-acceptance-2026-11-12.md)。
- [x] N1 决定：维护者接受 3 笔舍入差额，确认 `qwen3.8-flash` 采购同售价，并授权清理 `glm-5.2` 残留。
- [x] N1 配置治理：补采购同售价、删除 `glm-5.2` 两个旧倍率键和停用账号 4 模型引用/ability；owner 写入、12 条成功审计及历史基线验证通过。
- [x] N1 三库专项：28 叶子场景通过，0 失败/跳过，带 race detector；本机一次性容器/数据卷已清理。
- [x] N1 闲时付费：仅分时来源，4 入口/4 尝试，平台 191 quota；独立小时费用 0.019168 CNY、原币合计差额 0，临时 Key/授权/分组清理通过，见[验收记录](./runbooks/n1-off-peak-paid-2026-11-08.md)。
- N/A：维护者明确忙时和普通计价无需重测，本轮获准计价验收范围收口；不冒充新增实测通过。
- [x] N1 兜底治理：所有启用渠道要求显式 registry mapping；未注册模型 503 且无 reservation/账本。
- [x] N1 档位/长上下文：上游不支持真实三档切换；1M 统一费率，190,610 tokens 实测通过。
- [x] N1 上游最终实扣：余额 43.66→43.47 CNY，平台账本 0.1908 CNY。
- [x] N2 / P1：异机直连、首个生产备份、异机独立读回、真实归档隔离恢复及原 owner 核对通过。
- [x] N2 / P1：每天策略启用，首个实际日槽、writer 恢复、存储峰值与健康核对通过。
- [x] N2 / P2：修复 MySQL 同槽空闲轮询 409 并部署 worker（`66709a1b`）；三库 9 项/race、单元门禁、OCR 及连续 ready 通过。
- [x] N2 / P1：11 月 10 日第二个实际日槽成功，归档 31.674 MiB、整份读回摘要一致，日槽 2/2；本窗重建最大备份年龄 19h21m31s，见 [N2 记录](./runbooks/n2-offsite-recovery-2026-11-09.md)。
- [x] N2 / P1：按原计划退出条件确认完成；首备、隔离恢复、异机读回、实测及两次实际日调度均已通过。
- [x] C1 / P1：Passkey 已随 v0.41.0 完成工程、生产迁移与暗开关验证，见 [C1 记录](./runbooks/c1-passkey-acceptance-2026-11-12.md)。
- [x] C2 / P1：Rerank 已随 v0.41.0 完成工程、生产部署、路由与鉴权验证，见 [C2 记录](./runbooks/c2-rerank-acceptance-2026-11-12.md)。
- [x] v0.46.3 / P1。6 个生产服务、同源 Channel worker 和 Web 已升级并通过烟测。Relay、Notify 沿用 `09ad6874` 制品。 [发布验收](./releases/release-v0.46.3.md#验证)
- [x] Billing / P1。热修复单独上线，生产自然对账 #1450 完成，无新增 1267，两条旧差异与回滚后的 #1449 一致。 [发布验收](./releases/release-v0.46.3.md#验证)

## 历史交付快照说明

以下保留各条登记时间的过程。当前状态以本页顶部和[当前路线图](./design/next-stage-plan-2026-11-08.md)为准。

## A1 历史交付（2026-10-27）

- [x] 注册策略、邮箱/邀请码/验证码/Turnstile、中英忘记密码与重置页、BFF 代理。
- [x] 共享 Redis challenge、实际 SMTP、失败撤销/重试、异步恢复隐私、奖励幂等及重置后旧会话失效。
- [x] `make verify`（616 项前端测试）、16 项中英桌面/移动浏览器、真实三库、BFF/Identity 双实例与隔离 SMTP 链路验收。
- [x] 复用线上现有 SMTP 提交 1 封授权测试邮件（05:10 CST），2026-10-27 收件人已确认收到。
- [x] Identity/Admin/Web 于 07:28 CST 部署生产；公网浏览器、API 和配置核对通过。
- [ ] Turnstile 保持关闭，启用时另做真实挑战验收；未发布新版本/tag。

配置和证据见 [A1 实施验收记录](./runbooks/a1-self-service-acceptance-2026-10-27.md)。A2 状态见下节；A3 见下方 A3 节，A4 保留原排期。

## A2 历史交付（2026-10-27）

- [x] TOTP/恢复码、统一 MFA challenge、安全中心、首批 step-up 与迁移 143；初次生产部署通过。
- [x] 8 项复核问题修复；630 项 Web、191 项 critical、认证 race 和桌面/移动完整本地链路通过。
- [x] 14:01 CST 更新 Identity/Admin/Web 至 `e56fd37d`，原密钥、策略与 14 个非目标运行容器保持不变（[部署证据](./runbooks/evidence/a2-review-production-deployment-2026-10-27.json)）。
- [x] 新 MFA 表逐表权限遗漏已修复，Identity `e1da0017` 已部署；原凭据真实登录和管理员只读访问通过（[故障记录](./runbooks/a2-login-permission-hotfix-2026-10-27.md)）。
- [x] 真实外部 OAuth/手机验证器、生产 enrollment 与强制策略启用；后续由 N3 完成并验收。

## A3 历史交付（2026-10-28）

- [x] 单来源/模型的 default/priority/flex 五桶售价与可选采购估价、`actual_or_max_v1` 缺失策略、输入/输出成本上界、reserve 时冻结配置；PricingSnapshot v2 与账本六个解释字段。
- [x] Chat Completions/Responses 的 HTTP JSON/SSE 分别保存请求与实际档位；executor、WS 与其他协议明确拒绝；三库迁移 144/145、所有权与升级顺序。
- [x] Admin 原子保存与售价/采购双权限、管理端与自助账单中英文解释；Web 专项 47 项、build/budget 与真实 Chrome 桌面/移动验收通过。
- [x] 复核修复：Billing 档位准入拒绝统一为 400（不再误报 402、不再重试、不计来源健康）；重试策略把 400 视为可重试时仍只预扣一次。
- [x] 已提交并推送 `develop`；Go 门禁与三库真实 owner 链路通过（[验收记录](./runbooks/a3-service-tier-acceptance-2026-10-27.md)）。
- [ ] 指定真实渠道/模型并核对项目档位权限、审阅真实三档售价与采购价、授权付费探测、生产备份/迁移/部署与收费启用；未发布版本/tag。

## 历史进度（2026-10-20—23）

> **阶段执行入口（已归档）**：[计时内存预算与供应商证据可读性](./design/next-stage-plan-2026-10-20.md)。N1/N2 原生最大输入、前端隔离及完整三库容量验收通过；2026-10-20 已完成 [生产部署](./runbooks/p1-production-deployment-2026-10-20.md)，2026-10-21 已发布 [v0.36.3](./releases/release-v0.36.3.md)，完整 Release、分支 CI 和安全检查均 SUCCESS。见 [发布核验及剩余任务](./runbooks/post-v0.36.3-followups-2026-10-21.md)。以下为当时记录，后续状态见当前排期及 v0.36.6。
>
> **N3/N4 现场推进**：DeepSeek 渠道 11 的 10/21–22 闭窗已核对 203 请求、30,832,706 token、2.04700896 CNY，时间分组原币重算差额为 0；原 owner 已保存 1 report / 1 run、pending。后续按序复现执行准入/发送时间的独立条件，实现 owner 事后补证、不可变 run、最终性来源及页面展示；维护者确认该账期不会再更正，已留存继任版本。已本机跨构建并发布 Billing/前端，经原 IAM owner 导入继任报告；生产共 2 reports / 2 runs、继任 sequence=1、actor iam-user:1、审计成功，原 payload 保留。历史执行覆盖仍不足，N3 保持 pending。见 [owner 补证收口](./runbooks/deepseek-owner-retrospective-2026-10-23.md)。N4 仍待独立 reviewer、已审候选和预算，不自动扩大 executor。
>
> **独立生产验收**：原 48h 窗口已结束，结论 FAIL，自动任务 PAUSED；新 Jaeger 实例、TTL 与生产 WS 仍须独立验收。本轮不重开窗口或修改证据，见 [最终记录](./runbooks/post-v0.36.0-acceptance-2026-10-18.md)。

## 历史进度（2026-10-18）

> **当轮执行入口（已归档）**：[v0.36.0 运行验收、证据收口与双语入口](./design/next-stage-plan-2026-10-18.md)。v0.35.1 审查修复、v0.35.2 定价原子保存/协议与实库验收、v0.36.0 请求计时/账单关联已交付。本轮告警标签修复与五组规则测试通过，生产已追加四条 request-timing 告警并热加载，业务实例保持；见 [当轮执行记录](./runbooks/post-v0.36.0-acceptance-2026-10-18.md)。
>
> **文档交付**：中文 README 精简历史升级内容，新增英文 README 和英文 Lite Quickstart，保留中文默认与互链；文档索引与旧计划归档同步。本轮按常规提交交付，不发布新 tag。
>
> **P1/P2 隔离补验完成**：原生 Linux/amd64 四组长时交替性能对照 P95 +1.09%–1.32%，摘要/OTLP 无丢失；普通 WS 1200 轮、结算关联与 race 通过；Lite 安装、首请求、重启和 SQLite/Redis 空卷恢复通过。修复普通 WS 第 33 轮误断开及 Lite 缺独立服务身份的首请求 503，实现已提交为 `6b656cd8` 并纳入 [v0.36.1](./releases/release-v0.36.1.md) 发布范围，生产未部署。见 [P1/P2 记录](./runbooks/p1-p2-isolated-acceptance-2026-10-18.md)。
>
> **构建与 SQL 链路补验**：原生 arm64 镜像任务耗时缩短约 76%–90%；三库真实 Log RPC/SQL 的 8 并发长测共 55,629 条摘要完整落库。64 并发队列饱和、摘要丢弃 64%–84%，容量门禁 FAIL；未扩大生产采集负载。实现与边界见 [本轮记录](./runbooks/build-timing-sql-acceptance-2026-10-18.md) / [PR #24](https://github.com/mengbin92/micro-one-api/pull/24)，未部署。
>
> **计时 SQL 容量改进（2026-10-19）**：已补分组持久事务、PostgreSQL 新 claim 插入即分配最终 ID，以及有界分页读取；原生三库 64 并发四组长测、十轮 race 与适用 CI/E2E 已通过，448,532 条摘要完整落库；新增 139 号快照索引迁移和固定 4,096 项缓冲预算。历史 FAIL 与资源上界变化见 [改进记录](./runbooks/request-timing-capacity-improvement-2026-10-18.md) / [PR #25](https://github.com/mengbin92/micro-one-api/pull/25)。生产 48h 观察仍由另一台电脑继续，本轮未部署。

> **当轮剩余**：生产 WS 自然长连接与跨 48h TTL 存储稳态仍待验收，旧 arm64 短测两次失败保留；受控性能通过不代替生产 Log RPC/SQL 或整体容量准入。生产 vendor report/run 均为 0，DeepSeek 手工日窗相符不替代来源绑定、最终水位/API 对照。executor 当前新旧 SSE 无同窗可比增量，仍为 INSUFFICIENT、正式七天未起算。收费与灰度不自动扩面。

## 历史进度（2026-10-16）

[归档计划](./design/next-stage-plan-2026-10-16.md)及[执行记录](./runbooks/plan-execution-2026-10-16.md)保留 v0.35.1 发布、定价原子保存、撤权草稿保护、协议矩阵和三库门禁证据。DeepSeek [已结束日窗](./runbooks/deepseek-closed-day-2026-10-16.md)六次请求/token/0.14036956 CNY 精确相符；供应商独立证据与正式七天条件由当前计划接管。

## 历史进度（2026-10-12）

> **上一阶段入口（已归档）**：[发布与生产收口、当前代码长流复验及 N5 准入](./design/next-stage-plan-2026-10-12.md)。初始基线 `develop@02078e9b` / v0.34.16；本轮补丁 v0.34.17 正式发布成功，17 项 Release 任务及九服务双架构清单已核对。N1–N4 已交付，不再按旧“未提交/未部署”重新立项。
>
> **本轮执行**：生产只读核对及当前前端验收完成；发现退款对账混合排序规则造成 partial，已通过三库回归并部署 Billing，启动对账恢复 completed/0 差异；当前代码的长流复验结果见 [实施记录](./runbooks/next-stage-acceptance-2026-10-12.md)。
>
> **起点监听已启用**：维护者确认用现有灰度 Key 触发 Responses SSE；原始计数基线 831，正式时间待真实新增采样确认，自动任务 executor 每 10 分钟监听、确认后每小时检查。
>
> **剩余边界**：N5 已出现 legacy POST Responses SSE，但同窗新路径成功增量为零，仍需同时段可比对照与精确七天起点；自然支付订单、真实 OAuth、多副本等依条件补验，不制造生产故障或付费样本。保持两枚 Token 有限灰度与 legacy。

## 历史进度（截至 2026-10-07）

> **控制台闪刷本地修复（2026-10-07）**：同授权后台轮询保持已验证页面/数据和草稿；撤权、失败、到期、凭证变化仍清旧数据，写入在重绘前即被阻断。317 项全量、138 项专项及十项真实 IAM 浏览器通过；生产只读取证与未构建/未部署边界见 [诊断记录](./runbooks/console-authorization-refresh-2026-10-07.md)。**更新：已连同 D7 于 2026-10-07 17:35 CST 发布生产前端（未提交/推送/tag）。**

> **D7 三项本地交付完成（2026-10-07）**：按确认顺序完成安全 Markdown、系统字体优化、资金/权限/CAS/取消关键分支覆盖率与交互时序；修复同批次快捷键/点击重复提交。验收与剩余边界见 [D7 记录](./runbooks/d7-experience-acceptance-2026-10-07.md)。当前尚未提交、推送、发版；生产前端静态站点已随刷新修复整包发布；原参数重放、历史分支编辑和对账容差参数化继续保留。

> **当前进度：第二批已完成条件评估**。第一批已随 v0.34.6 上线发版，自然小时对账恢复已复核。E1 完整采样/进程变化核对与 E2 评估结论为 **INSUFFICIENT**，缺有效七天窗口及同入口可比自然 cohort；只读取证工具与隔离长流方案已交付，七天准入仍未通过，保留两枚 Token 灰度与 legacy。见 [第二批记录](./runbooks/executor-second-batch-acceptance-2026-10-07.md)及 [运行事实源](./design/v0.23-executor-observation.md)。下方第一批“待部署”均为历史时点。

> **发版恢复（2026-10-07 10:12–10:14 CST）**：v0.34.5 候选因 Linux Python bytecode 工作区副作用中止，tag 保留；已补十三项快速门禁并更新最终 v0.34.6 Billing，启动对账 #366 completed/0 差异。见 [最终生产证据](./runbooks/evidence/patch-v0.34.6-production-2026-10-07.json)。前述版本/部署状态均保留各轮历史边界。

> **上一阶段入口（已归档）**：[IAM 上线稳定性、关键链路门禁与有限灰度收口](./design/next-stage-plan-2026-10-07.md)。规划基线 `develop@a37b39bf` / v0.34.4：RBAC A–D 与生产 IAM 正式交接已交付，近期本人用量/订阅、公开价格、权限详情与安全补丁已发布。以下为 S1–S3、第二批评估及 D7 的历史交付过程；O5 代表性复采/缓存优化、真实 OAuth/多副本、支付平台实际重发和 D2–D7 保留项由新计划接管。

> **第一批已交付（2026-10-07）**：S1 生产只读基线、S2 真实关键链路及 S3 门禁接线/本地验收完成，见 [实施记录](./runbooks/iam-first-batch-acceptance-2026-10-07.md)。九服务健康、70 笔窗口内已结算关联完整；发现定时对账近 24h 连续失败，修复已本地通过，**生产恢复待发布部署**。E1 灰度仍为两枚 Token，但观察对照条件未满足。本次尚未推送或部署，不把本地检查计作新 GitHub job 运行。
>
> **第一批复审完成（2026-10-07）**：修复门禁精简/预期失败漏验、diff 失败误跳过、验收文件被覆盖，并补齐直接 owner/目录只读检查及证据范围说明；当前完整十项 IAM 场景和十二项快速门禁通过。见 [审查记录](./design/iam-first-batch-review-2026-10-07.md)，生产对账恢复仍待上线。
>
> **上线验收完成（2026-10-07 09:49–09:51 CST）**：已按授权更新 Billing 为 v0.34.5，启动对账 #365 completed/0 差异，环境、其他服务和 IAM 事实保持；[生产证据](./runbooks/evidence/patch-v0.34.5-production-2026-10-07.json)已归档。上文“待上线/未部署”保留各轮历史时点；当前只剩下一次自然小时轮观察。

> **下文为截至 2026-09-30 的历史登记**。旧计划及阶段 TODO 保留验收证据，已由新入口接管优先级；旧编号“D1 可靠性协调”与“RBAC D1 正式交接”不同，不应混合判定。

> **本轮顺序收口（2026-09-30）**：v0.33.5 四个生产镜像、健康和新增指标接线已核对；支付宝 ¥0.01 沙箱异步回调已独立确认验签/接收，对应订单 `paid/issued`、充值账本与幂等 claim 各 1 条；Playground 历史消息重用已上线（填回输入框，编辑后发送）。Lite Issue 暂无新的具体部署卡点，不新增改造。证据与剩余边界见[阶段 TODO](./design/next-stage-todo-2026-09-26.md)。

> **本轮 D1 已完成本地/隔离验收并上线（2026-09-23 12:25–12:28 UTC）**：迁移 109 已应用于 `oneapi_channel`，channel/Relay/identity 已更新，Relay 启用 `redis` 协调，三条新增告警加载正常；实现及证据随本次 D1 提交归档。生产仍为单 Relay、单 channel，只有静态账号，真实 OAuth 轮换及多副本故障切换待验收。见[计划 D1 记录](./design/next-stage-plan-2026-09-22.md#d1-实施与验收记录2026-09-23)和[部署证据](./runbooks/evidence/d1-deploy-2026-09-23.json)。多 channel 共享 selector、D2–D7 和前三批缺外部证据项继续按条件保留。
>
> **上一阶段入口（已归档）**：[可靠性补缺、运行可见性与文章技术债收口](./design/next-stage-plan-2026-09-22.md)。初始规划基于 `develop@77e4db45`（v0.31.0），第二批基于已合入 v0.31.1 的 `develop@d70e02f2`；汇总桌面 22 篇原文、四组补充建议及未结束验收。历史优先级由 2026-10-07 新计划接管，验收证据继续保留。
>
> **第一批与第二批已交付**：R1–R4 已纳入 v0.31.1，见[第一批实施记录](./runbooks/first-batch-reliability-2026-09-22.md)；O1–O4 和 O5 正确性修复纳入 [v0.32.0](./releases/release-v0.32.0.md)，已部署，审查及隔离验收见[计划第 3 节](./design/next-stage-plan-2026-09-22.md#3-第二批观测与额度解释o)。2026-09-28 [O2 生产验收](./runbooks/o2-production-acceptance-2026-09-28.md)已补齐五组真实规则 firing/resolved 的 SMTP 提交、第五组 QQ 收件箱呈现（收件人确认）与授权请求 root/attempt/audit/Jaeger span 服务端关联。O5 隔离 Redis 故障复测与受控采样已完成，代表性生产流量复采仍待条件。第三批 Q1 安全/取消、历史快照、充值/图表及 Q2–Q3 既定验收已完成，后续边界见[阶段 TODO](./design/next-stage-todo-2026-09-26.md)；详情见[计划第 4 节](./design/next-stage-plan-2026-09-22.md#4-第三批前端验证与性能q)。
>
> **已交付基线**：[v0.30 路线图](./design/v0.30-roadmap.md)已归档；[v0.31.0](./releases/release-v0.31.0.md)已发布结算恢复、请求尝试/实际来源追踪和跨来源切换，[v0.31.1](./releases/release-v0.31.1.md)补齐协议转换、凭证补写与流式可靠性。流式隔离矩阵已补齐（MySQL/SQLite 共 24 场景）；F17 沙箱正常往返及四项隔离故障验收已完成，平台实际重发、长期查单治理与真实 OAuth/多副本边界仍按新计划跟踪。
>
> **补丁发布**：[v0.32.1](./releases/release-v0.32.1.md) 纳入 Q1 安全头、取消终态和 SQLite 创建分组锁冲突修复；此处为历史发布记录；后续验收现状以阶段 TODO 为准。
>
> **v0.27 已归档**：charge 回滚演练、K3 范围决策、Lite smoke 与文档收尾均已完成；扩面顺延，executor 保持 legacy。后续工作转入 v0.30，不重复立项。
>
> 📣 **v0.23 阶段（实现已完成，观察延续）**：HTTP / SSE executor 首切片、端口、
> 新旧路径测试和回滚门均已落地；日检结论继续以
> [executor 观察手册](./design/v0.23-executor-observation.md) 为准，阶段依赖和后续决策由
> [下一阶段计划](./design/next-stage-plan-2026-09-22.md) 管理。
>
> 📣 **v0.21 阶段（2026-08-18，已收尾）**：资金对账、MySQL / PostgreSQL migration smoke、Release E2E 门禁与 P3-0 观察基线均已闭环，v0.21.0 已发布；验收记录归档于 [v0.21 阶段路线图](./design/v0.21-roadmap.md)。
>
> 📣 **v0.19 → v0.20 阶段（2026-08-14）**：v0.19.0 / v0.19.1 / v0.20.0 均已发布，
> 执行记录归档于 [v0.19 → v0.20 执行记录](./design/v0.19-v0.20-execution-record.md)（已归档，非当前入口）。
>
> 📣 **v0.17 阶段（2026-08-10，已收尾）**：P3.1 Linux/amd64 三版本基线复测 + P3.2 jsonx
> 最终决策均已完成（详见文末「[P3 推进（v0.17）— 已完成](#p3-推进v017--已完成-2026-08-10)」一节）。
>
> 📣 **v0.15.2 → v0.16 阶段（2026-08-06）**：P0–P3 已全部完成，详见
> [v0.16 路线图](./design/v0.16-roadmap.md)。
> 收尾摘要见文末「[P0–P3 收尾（v0.16）](#p0p3-收尾v016)」一节。
>
> **Phase 2.4 Schema 隔离生产启用已完成** ✅ 
> 
> 执行摘要：
> - 8 个 per-service schema 已创建（oneapi_identity, oneapi_channel, oneapi_billing, oneapi_log, oneapi_admin, oneapi_config, oneapi_notify, oneapi_monitor）
> - billing-schema 跨 schema 视图已创建（channels, logs, users）
> - 所有服务（9 个）已配置 `<SVC>_SCHEMA` 环境变量
> - 生产环境切流完成，所有服务正常运行
> - 本地 docker-compose.yml 已同步更新
>
> 历史进度：Phase 1 的 `http.go` God Object 拆分（`9e40559`，2470→472 行）、gRPC 熔断器、本地缓存层 L1、Redis Streams 事件总线均已落地；Phase 0 可观测性基线已填充，原始结果归档在 `scripts/benchmark/results/phase0-baseline-2026-07-17.json`；Phase 2.1 异步计费、Phase 2.3 批量日志、Phase 3.3 WebSocket 优雅排空、Phase 2.2 渠道加权选择运行时验证均已接入。
>
> 架构重构总方案见 [design/ARCHITECTURE_REFACTOR.md](./design/ARCHITECTURE_REFACTOR.md)，性能基线表见 [design/BASELINE.md](./design/BASELINE.md)。

## P0 — Phase 2/3 现状核对（已完成）

> git 历史中存在 Phase 2（`d63fb72`）与 Phase 3（`810097f`）的脚手架提交，但此前 TODO 仍将 Phase 2 列为待启动。需先核对这些代码是否真正接入生产路径，避免重复造轮子或漏掉半成品。

### [x] 核对 Phase 2/3 脚手架接入状态

关联提交：

- `920fb3c feat(phase1): implement P0 reliability fixes - circuit breaker, cache, streams, indexes`
- `d63fb72 feat(phase2): implement P1 performance optimizations - async billing, weighted selector, batch logs, schema migration`
- `810097f feat(phase3): implement P2 enhancements - partitioning, idempotency, drain, audit, mtls`

核对清单（Phase 2，对应 ARCHITECTURE_REFACTOR.md §10.1 Phase 2）：

- [x] **2.1 异步计费路径** — **半接入（死代码）**：`app/billing/internal/biz/async_billing.go` 存在；`wire_gen.go:100-102` 构建了 `asyncBilling *biz.AsyncBillingUsecase`（受 `cfg.Billing.Async.Enabled` 开关控制），但该变量**仅用于 `asyncBilling.Close()`**（`wire_gen.go:190`），`BillingService.CommitQuota`（`app/billing/internal/service/billing.go:79`）仍走同步路径 `s.uc.CommitQuotaWithUsageAndSplit`，**从未调用 `asyncBilling.Settle`**。relay-gateway 的 `http_billing.go` 也只做同步 gRPC `CommitQuota`。结论：异步计费代码已迁移到新结构但未真正接入结算热路径，属半成品。
- [x] **2.2 渠道加权选择算法** — **已接入**：`app/channel/internal/biz/selector.go` 实现 `WeightedSelector`，被 `ChannelUsecase` 持有（`channel.go:269,282`）并在 `Select`（`channel.go:333`）与 `RecordHealth`（`channel.go:567-568`）中调用。channel-service 内部已启用。
- [x] **2.3 日志批量写入** — **仅脚手架（死代码）**：`app/log/internal/biz/batch_writer.go` 存在并实现完整，但 `LogUsecase.IngestLog`（`app/log/internal/biz/log.go:103`）直接走 `uc.repo.Create` 同步写库，wire 未构建 `BatchLogWriter`，service 层未引用。属未接入的死代码。
- [x] **2.4 数据库 Schema 隔离** — **未实现**：各服务 `config.yaml` 无独立 schema 配置，9 服务仍共享同一 MySQL 库。
- [x] **2.5 配置热更新机制** — **未实现**：`platform/config/` 无 hotreload / fsnotify / watch 机制。

核对清单（Phase 3，对应 §10.1 Phase 3）：

- [x] **3.1 日志表分区** — **已接入（但 DDL 被排除出自动迁移）**：`migrations/phase3_partitioning.sql` 存在；`app/log/cmd/log/partition.go` 实现 `startPartitionMaintenance`，并在 `wire.go:60-74` 接入运行时维护（受 `cfg.Partition` 开关控制）。CHANGELOG 注明该 SQL 已排除出自动 migrate，需手动应用。
- [x] **3.2 幂等中间件** — **已接入（条件启用）**：`platform/middleware/idempotency.go` 存在；`cmd/relay-gateway/wire.go:301` / `wire_gen.go:315` 以 `NewIdempotencyMiddleware(redisClient, ...)` 接入路由中间件链。
- [x] **3.3 WebSocket 优雅排空** — **仅脚手架（死代码）**：`platform/websocket/graceful.go` 实现了 `ConnectionTracker` / `DrainConfig`，但**无任何非 test 文件 import `platform/websocket`**；`internal/server/openai_ws_*` 用自己的 `graceful bool` 字段（`openai_ws_relay.go:58,336,359`），未使用 `ConnectionTracker`。属未接入的死代码。
- [x] **3.4 审计日志** — **已接入（条件启用）**：`platform/audit/audit.go` 存在；`cmd/relay-gateway/wire.go:307-308` / `wire_gen.go:321-322` 在 `cfg.Audit.Enabled` 时以 `audit.NewMiddleware(audit.NewAuditor(true)).Handler` 接入路由中间件链。
- [x] **3.5 gRPC mTLS** — **已接入（条件启用）**：`platform/grpc/mtls.go` 存在；`cmd/relay-gateway/wire.go:334-339` / `wire_gen.go:346-351` 在 `cfg.MTLS.Enabled` 时调用 `MTLSServerOptions` 注入 relay gRPC server 选项。

产出：见上方核对清单，每项已标注真实状态。汇总：

| 项 | 状态 | 结论 |
|----|------|------|
| 2.1 异步计费 | 半接入 | wire 构建但未接入结算热路径，需把 `CommitQuota` 改走 `asyncBilling.Settle` |
| 2.2 加权选路 | 已接入 | channel-service 内部已用 |
| 2.3 批量日志 | 仅脚手架 | `BatchLogWriter` 未接入 `LogUsecase` |
| 2.4 Schema 隔离 | 已接入（可选启用） | 每服务 `<SVC>_SCHEMA` 环境变量 + ownership manifest；默认共享库 |
| 2.5 配置热更新 | 已接入 | fsnotify watcher + relay-gateway models.yaml 热重载 |
| 3.1 日志分区 | 已接入 | 运行时维护已接，DDL 需手动应用 |
| 3.2 幂等中间件 | 已接入 | relay-gateway 路由已用 |
| 3.3 WS 优雅排空 | 仅脚手架 | `ConnectionTracker` 未被 `openai_ws_*` 使用 |
| 3.4 审计日志 | 已接入 | relay-gateway 路由已用（开关） |
| 3.5 gRPC mTLS | 已接入 | relay-gateway gRPC server 已用（开关） |

验收标准：

- [x] 每个项明确标注：已接入生产、部分接入、仅脚手架、或不存在。
- [x] 引用具体文件 / wire_gen.go 行号作为证据。
- [x] 据核对结果重排 Phase 2 任务优先级（见下方"下一步推进顺序"）。

### Phase 2 推进顺序（据核对结果重排）

基于核对结果，按"激活半接入 → 接入死代码 → 新建缺失项"的顺序推进：

1. ~~**2.1 异步计费接入结算热路径**~~ ✅ 已完成。
2. ~~**2.3 日志批量写入接入 `LogUsecase`**~~ ✅ 已完成（见上方"已完成 — Phase 2.3"小节）。
3. ~~**3.3 WebSocket 优雅排空接入 `openai_ws_*`**~~ ✅ 已完成（见下方"已完成 — Phase 3.3"小节）。
4. ~~**2.2 渠道加权选择**~~ ✅ 已完成（见下方"已完成 — Phase 2.2"小节）。
5. ~~**2.4 数据库 Schema 隔离 / 2.5 配置热更新**~~ ✅ 已完成（见下方"已完成 — Phase 2.4 / 2.5"小节）。

## 已完成 — Phase 2.3 日志批量写入接入 LogUsecase

### [x] 2.3 日志批量写入接入 LogUsecase

关联设计：[架构重构方案 §10.1 Phase 2 / §10.2](./design/ARCHITECTURE_REFACTOR.md)

本次完成：

- `LogRepo` 接口旁新增可选能力接口 `LogRepoBatch`（`CreateBatch(ctx, []*LogEntry)`），`BatchLogWriter` 探测并 fallback 到逐条 `Create`。
- `LogUsecase` 新增 `batchWriter *BatchLogWriter` 字段 + `SetBatchWriter` setter；`IngestLog` 在 `batchWriter != nil` 时入队（非阻塞，队列满返回错误），否则走原同步 `repo.Create`。
- `batch_writer.go` 的 `createBatch` 改为接收 `ctx` 并调用带 ctx 的 `CreateBatch`；删除文件末尾重复的 `LogRepoBatch` 定义和注释掉的实现 stub（接口现归 `log.go` 权威定义）。
- `data.Repository` 实现 `CreateBatch`：gorm `CreateInBatches` 单次 INSERT 多行，回写生成 ID 到源 entry；内存模式按 `seq` 逐条追加。
- `conf.LogSVCConfig` 新增 `BatchEnabled`（默认 false）+ `BatchFlushInterval`（默认 1s）配置项。
- `wire.go` / `wire_gen.go`（经 `wire` 重生成）在 `newApp` 中按 `cfg.Log.BatchEnabled` 构建 `BatchLogWriter`，`Start`/`Stop` 生命周期挂到 app cleanup，并 `uc.SetBatchWriter`。
- 新增 4 个测试：`IngestLogSyncFallback`、`IngestLogBatchRouting`、`IngestLogNilBatchWriterIsSafe`、`BatchLogWriter_QueueFullReturnsError`。

改动文件：

- `app/log/internal/biz/log.go`（`LogRepoBatch` 接口 + `LogUsecase.batchWriter` 字段 + `IngestLog` 分支）
- `app/log/internal/biz/batch_writer.go`（`createBatch` 接收 ctx；去重 `LogRepoBatch`）
- `app/log/internal/biz/log_test.go`（4 个批量路由/队列满测试）
- `app/log/internal/data/data.go`（`Repository.CreateBatch`）
- `app/log/internal/conf/config.go`（`BatchEnabled` + `BatchFlushInterval`）
- `app/log/cmd/log/wire.go` / `wire_gen.go`（构建 + 生命周期 + 注入 + `parseLogFlushInterval`）

验收标准：

- [x] `cfg.Log.BatchEnabled=false`（默认）时 `IngestLog` 行为与改动前一致（同步 `repo.Create`，返回 ID）。
- [x] `cfg.Log.BatchEnabled=true` 时 `IngestLog` 入队返回，不阻塞；队列满返回错误而非静默丢弃；`Flush` 后 `CreateBatch` 被调用并回写 ID。
- [x] `go build ./...` 通过；`go vet ./app/log/... ./app/billing/... ./cmd/relay-gateway/...` 通过。
- [x] `go test ./app/log/...` 全部通过（biz / data / integration / server）。

## 已完成 — Phase 2.2 渠道加权选择运行时验证

### [x] 2.2 渠道加权选择运行时验证

关联设计：[架构重构方案 §4.4 渠道加权选择算法（P1）](./design/ARCHITECTURE_REFACTOR.md)

核对结论回顾：`WeightedSelector` 本体早已接入（`ChannelUsecase` 持有，`SelectChannel` 调 `selector.Select`、`RecordHealth` 调 `selector.RecordHealth`），但缺少"relay-gateway 经 channel-service 选路实际走到 WeightedSelector"的端到端证据，也没有 selector 状态的运行时观察面。本次补齐这两项。

本次完成：

- `ChannelUsecase` 新增 `SelectorStats() map[int64]ChannelStats` 访问器，nil-safe 转发到 `WeightedSelector.GetStats()`，作为 selector 运行时状态的对外观察接缝。
- `app/channel/testutil/testutil.go` re-export `ChannelStats` 类型别名 + `SelectorStats(uc)` 自由函数，使跨服务集成测试与 admin 工具可观察 selector 状态。
- channel-service HTTP 新增 `GET /api/v1/admin/channels/selector/stats` 端点，`ADMIN_TOKEN` 常量时间比较守卫（未设置时 fail-closed 返回 401），返回 `{"channels": {<channelID>: {weight, current_weight, inflight, p95_latency, error_rate, is_circuit_open}}}` JSON。运维和验证脚本可直接 `curl` 观察选路是否实际落到 `WeightedSelector`。
- 新增 `internal/integration/weighted_distribution_test.go::TestRelaySelectChannel_WeightedDistribution`：两个同 Priority（10）但不同 Weight（100 / 1）的 OpenAI 兼容渠道 + 共享 mock 上游，连续发 40 次 `/v1/chat/completions`，断言四条不变式：
  1. 上游命中总数 == 请求数（无重复转发）。
  2. 高权重渠道命中严格 > 低权重（区分加权选路与均匀随机的强证据：均匀随机下 40 次全高的概率仅 `(0.5)^40 ≈ 9e-13`）。
  3. `SelectorStats` 两条渠道都登记、Weight=100/1、CurrentWeight 被改写（证明 `Select` 被调用而非旁路）、Inflight 归零（证明 `RecordHealth` 回路把 inflight 减回）。
  4. 被选渠道的 P95Latency > 0（证明 relay-gateway → `RetryExecutor.recordHealth` → gRPC `RecordChannelHealth` → `ChannelUsecase.RecordHealth` → `WeightedSelector.RecordHealth` 的健康反馈链路端到端打通）。
- 新增 `app/channel/internal/server/http_test.go`：`authorizeAdmin` 五种取值（含 fail-closed）+ `selectorStatsPayload` shape + 端点鉴权/方法/成功路径三组子测试。

改动文件：

- `app/channel/internal/biz/channel.go`（`SelectorStats()` 访问器）
- `app/channel/testutil/testutil.go`（`ChannelStats` 别名 + `SelectorStats` re-export）
- `app/channel/internal/server/http.go`（`registerSelectorStatsRoute` + `authorizeAdmin` + `selectorStatsPayload` + `crypto/subtle` / `os` / `strings` import）
- `app/channel/internal/server/http_test.go`（新增 selector stats 端点 + 鉴权单测）
- `internal/integration/weighted_distribution_test.go`（新增 Phase 2.2 端到端验证测试）

验收标准：

- [x] `WeightedSelector` 仍是 `ChannelUsecase.SelectChannel` / `RecordHealth` 的实际选路与反馈路径（核对结论不变）。
- [x] `TestRelaySelectChannel_WeightedDistribution` 通过：高权重 40/40、低权重 0，`SelectorStats` 两渠道 Weight/CurrentWeight/Inflight/P95Latency 全部符合预期。
- [x] channel-service `GET /api/v1/admin/channels/selector/stats` 在 `ADMIN_TOKEN` 未设置时 401、正确 token 时返回 `{"channels": {...}}` JSON。
- [x] `go build ./...` 通过；`go vet ./app/channel/... ./internal/integration/...` 通过。
- [x] `./scripts/check-architecture.sh` 通过；`make test-unit` 全绿（含新增 2 个 selector stats / 鉴权测试 + 1 个加权分布集成测试 + 既有 channel / integration / server 测试）。

## 已完成 — Phase 3.3 WebSocket 优雅排空接入 openai_ws_*

### [x] 3.3 WebSocket 优雅排空接入 `openai_ws_*`

关联设计：[架构重构方案 §10.1 Phase 3 / §11.3](./design/ARCHITECTURE_REFACTOR.md)

本次完成（激活 `platform/websocket/graceful.go` 死代码脚手架）：

- `HTTPServer` 新增 `wsConnTracker *appws.ConnectionTracker` + `wsDrainCfg appws.DrainConfig` 字段；`SetOpenAIWSConnPool` 构建 tracker（幂等），新增 `SetOpenAIWSDrainConfig` / `drainConfig` / `IsWSDraining` / `DrainWSConnections(ctx)` nil-safe 访问器（未 wire 时行为与改动前一致）。
- `handleResponsesWebSocket` 入口加排空门：`IsWSDraining()` 为真时直接返回 503 + `Retry-After`，不再 `coderws.Accept` 新连接；已升级连接在 relay 前 `NewConnection` 注册、defer `Unregister`，关闭回调走 `wsConn.CloseNow()`。
- `handleHealth`（`/healthz`）在排空期间返回 503 + `{"status":"draining","drain":"true"}` + `Retry-After: 30`，供 LB 摘流；稳态仍 200 `ok`。
- `internal/conf.OpenAIWSConfig` 新增 `DrainTimeout`（默认 30s）+ `GetOpenAIWSDrainTimeout()`；`configs/config.yaml` 补 `openai_ws.drain_timeout`（`OPENAI_WS_DRAIN_TIMEOUT`）。
- `cmd/relay-gateway/wire.go` / `wire_gen.go`（经 `wire` 重生成）在启动时 `SetOpenAIWSDrainConfig(appwsDrainConfig(wsDrain))`；`kratosOpts` 注入 `kratos.StopTimeout(drainTimeout+10s)` + `kratos.BeforeStop` 调 `httpServer.DrainWSConnections(drainCtx)`，实现 SIGTERM → 摘流 → 排空 → 强制关闭的完整链路。
- `platform/websocket/graceful.go` 新增 `SetDrainingForTest` 以便单测直接翻转 CAS 标志。

改动文件：

- `internal/server/http.go`（`wsConnTracker`/`wsDrainCfg` 字段 + `SetOpenAIWSConnPool`/`SetOpenAIWSDrainConfig`/`drainConfig`/`IsWSDraining`/`DrainWSConnections` + `appws`/`applogger`/`zap` import）
- `internal/server/http_status_handler.go`（`handleHealth` 排空分支）
- `internal/server/openai_ws_forwarder.go`（入口排空门 + relay 前 tracker 注册/Unregister + `appws` import）
- `internal/conf/config.go`（`DrainTimeout` + `GetOpenAIWSDrainTimeout`）
- `internal/conf/config_test.go`（`TestOpenAIWSDrainTimeoutDefault`）
- `cmd/relay-gateway/relay_helpers.go`（`appwsDrainConfig` + `appws` import）
- `cmd/relay-gateway/wire.go` / `wire_gen.go`（`SetOpenAIWSDrainConfig` + `BeforeStop(DrainWSConnections)` + `StopTimeout`）
- `configs/config.yaml`（`openai_ws.drain_timeout`）
- `platform/websocket/graceful.go`（`SetDrainingForTest`）
- `internal/server/openai_ws_drain_test.go`（新增 4 个测试：healthz 翻 503、排空期拒绝新升级、tracker 关闭活跃连接、HTTPServer 级 drain 关闭已注册连接）

验收标准：

- [x] 稳态（未排空）`/healthz` 仍返回 200 `{"status":"ok"}`；`handleResponsesWebSocket` 正常 accept + relay，行为与改动前一致。
- [x] `DrainWSConnections` 启动后 `IsWSDraining()` 为真，`/healthz` 返回 503 + `drain=true` + `Retry-After`，新 WebSocket 升级被 503 拒绝。
- [x] 已注册的 tracked 连接在 `drain_timeout` 内被关闭（优雅完成或强制关闭），`ActiveCount` 归零。
- [x] 未 wire tracker（`SetOpenAIWSConnPool` 未调）时 `IsWSDraining()` 恒假、`DrainWSConnections` no-op，不影响测试与默认禁用路径。
- [x] `go build ./...` 通过；`go vet ./internal/server/... ./cmd/relay-gateway/... ./internal/conf/... ./platform/websocket/...` 通过。
- [x] `go test ./internal/server/ ./platform/websocket/... ./internal/conf/...` 全部通过（含新增 4 个 drain 测试与既有 ws/pool/relay/stress/e2e 测试）。

## 已完成 — Phase 2.1 异步计费接入结算热路径

### [x] 2.1 异步计费接入结算热路径

关联设计：[架构重构方案 §10.1 Phase 2 / §10.2](./design/ARCHITECTURE_REFACTOR.md)

本次完成：

- `SettleTask` 扩展 `ReservationID` / `Success` / `Usage` 字段，使后台 worker 携带完整 commit 输入。
- `AsyncBillingUsecase.processSettlement` / `settleSync` 改为调用 `runCommitPipeline`，后者运行权威的 `BillingUsecase.CommitQuotaWithUsageAndSplit`（预约状态机 + 钱包结算 + 账本 + 订阅用量），不再走原先绕过预约状态机的 `BatchLedgerWriter.Add` 裸账本写入。
- `BillingService` 新增 `asyncUc` 字段 + `SetAsyncBillingUsecase` setter；`CommitQuota` 在 `asyncUc != nil && req.Success` 时入队 `Settle` 并立即返回临时成功响应（`CommittedAmount=0`，权威金额由 worker 写入），否则走原同步路径。`Success=false`（release）始终同步，保证调用方观察到已释放的预约。
- `wire.go` / `wire_gen.go`（经 `wire` 重生成）在 `svc.SetSubscriptionReportUsecase` 之后接入 `svc.SetAsyncBillingUsecase(asyncBilling)`。
- 新增 3 个契约测试：`SettleEnqueuesTask`、`SettleFallsBackWhenQueueFull`、`SettleNilTaskIsSafe`；`go test ./app/billing/...` 全部通过。

改动文件：

- `app/billing/internal/biz/async_billing.go`（`SettleTask` 扩展 + `Settle`/`settleSync`/`processSettlement`/`runCommitPipeline` 重写）
- `app/billing/internal/biz/async_billing_test.go`（新增 3 个契约测试 + `metrics`/`testutil` import）
- `app/billing/internal/service/billing.go`（`asyncUc` 字段 + setter + `CommitQuota` 分支）
- `app/billing/cmd/billing/wire.go` / `wire_gen.go`（接入 `SetAsyncBillingUsecase`）

验收标准：

- [x] `cfg.Billing.Async.Enabled=true` 时 `CommitQuota` 非阻塞返回，后台 worker 运行完整 commit 管线。
- [x] `cfg.Billing.Async.Enabled=false`（默认）行为与改动前完全一致（同步 `CommitQuotaWithUsageAndSplit`）。
- [x] `Success=false` 的 release 始终走同步路径，不会把失败请求的释放异步化。
- [x] `go build ./app/billing/... ./cmd/relay-gateway/... ./internal/server/...` 通过；`go vet ./app/billing/...` 通过。
- [x] `go test ./app/billing/... ./internal/server/...` 全部通过。

## 已完成 — 架构重构 Phase 1（原 P0）

> 依据 `docs/design/ARCHITECTURE_REFACTOR.md` §10.2。Phase 1 的其余 P0 项（gRPC 熔断器、本地缓存层 L1、Redis Streams 事件总线）已落地并在 `cmd/relay-gateway/wire.go` 中接入；`http.go` 拆分已于本次（`9e40559`）完成。

### [x] 拆分 `internal/server/http.go`

关联设计：[架构重构方案 §4.1 / §10.2](./design/ARCHITECTURE_REFACTOR.md)

本次完成（提交 `9e40559`）：

- 将 2470 行的 God Object `http.go` 拆分为 13 个聚焦文件，主体降至 472 行。
- 原始行为零变更：无新增/删除端点、无路由变更、无响应格式调整。
- `internal/server` 全量单元测试通过；生产环境（relay-gateway，linux/amd64）经 Kimi-K3、GLM-5.2 真实聊天转发验证正常。

拆分文件清单：

- 步骤 2（Forwarder）：`http_forwarder.go`（42 行，stream / nonstream raw 转发逻辑）。
- 步骤 3（BillingCoord）：`http_billing.go`（220 行，配额 reserve / commit / release 协调与超时降级）。
- 步骤 4（Handler 按端点拆分）：
  - `http_chat_handler.go`（251 行，`/v1/chat/completions`）
  - `http_responses_handler.go`（671 行，`/v1/responses`）
  - `http_raw_handler.go`（140 行，One-API 兼容 raw 透传）
  - `http_status_handler.go`（332 行，`/api/status`、`/api/models`、`/api/group`、`/healthz`、`/metrics`）
  - `http_oneapi_handler.go`（133 行，One-API 代理）
  - `http_unsupported_handler.go`（19 行，不支持端点的统一 501 响应）
- 步骤 5（Router / Middleware）：`routes.go`（83 行，`RegisterRoutes`）此前已提取，本次复用。
- 配套：`http_response.go`、`http_response_route.go`、`http_usage_log.go`、`http_helpers.go`、`http_config.go`。

任务（按风险从低到高顺序）：

- [x] 步骤 2：提取 `Forwarder`（stream / nonstream / ws 转发逻辑）到独立文件，复用现有 `http_raw_test.go` 做回归。
- [x] 步骤 3：提取 `BillingCoord`（reserve / commit / release 计费协调，含超时与降级），补单元测试 + 降级测试。
- [x] 步骤 4：按端点拆分 Handler 文件，使各 Handler 可独立测试。
- [x] 步骤 5：提取 `Router` 和 `Middleware`，补路由注册测试。
- [x] 步骤 6：验证所有端点测试通过（`internal/server` 单元测试 PASS + 生产环境真实流量验证）。

验收标准：

- [x] `internal/server/http.go` 行数大幅下降（2470 → 472）；剩余 472 行为 `HTTPServer` 结构体定义与运行时 Setter 配置方法，接近 <400 目标，后续可按需进一步抽离配置。
- [x] 每一步拆分后 `http_raw_test.go` 与 `make test-unit` 全部通过（`internal/server` 包测试 PASS）。
- [x] 拆分行为零变更：无新增/删除端点、无路由变更、无响应格式调整。
- [x] 生产环境真实流量验证：Kimi-K3（channel 4）、GLM-5.2（channel 1/3）聊天转发与 usage 上报正常。

## P1 — Phase 0 可观测性基线（已完成 ✅，2026-08-10）

> 依据 `docs/design/BASELINE.md`。Linux/amd64 上 v0.16.0 与 develop 的可复现量化
> 基线已采集完成并回填（Phase 0 为历史数据，见执行报告标注）。

### [x] 填充性能基线数据（Linux/amd64 已完成，2026-08-10）

关联基线表：[design/BASELINE.md](./design/BASELINE.md)

现状：

- `docs/design/BASELINE.md` 已回填 v0.16.0（`a8e14db`）与 develop（`ff518b1`）的
  Linux/amd64 k6 HTTP 层基线数据；Phase 0（`397e36c`）保留 2026-08-09 历史数据，
  标注为参考（billing 表未清理，P95 被行锁竞争放大，不可直接对比绝对值）。
- 执行报告：[scripts/benchmark/results/p31-amd64/P31-EXECUTION-REPORT.md](../scripts/benchmark/results/p31-amd64/P31-EXECUTION-REPORT.md)
- 初次执行受阻根因：deployed docker-compose `&svc-env` 锚点漏配 `SERVICE_TOKEN`，
  导致 `ConsumeTokenQuota` 返回 PermissionDenied、relay 拉黑 token；2026-08-10
  补齐后三版本全部完成。

任务：

- [x] 修复 k6 吞吐计算、错误口径、endpoint 延迟采集和结果 summary 归档流程。
- [x] 增加固定响应、固定 token、可配置延迟的 deterministic mock upstream。
- [x] 在 Linux/amd64、相同配置和相同数据集上分别运行 Phase 0、`v0.16.0` 和当前 develop，每个版本至少 3 次（Phase 0 因二进制兼容性问题保留历史数据，未在同一依赖栈重跑）。
- [x] 记录 `/healthz`、`/v1/models`、`/v1/chat/completions` 的 P50/P95/P99 与错误率。
- [ ] 通过 Prometheus 记录 identity / channel / billing / log gRPC 延迟、billing commit、routing selection、缓存命中率和熔断状态（**未执行**：本次运行未开启 Prometheus 采集，BASELINE.md 已标注 `N/A — Prometheus not scraped`；可作为后续优化期的观察项）。
- [x] 将 summary JSON 纳入提交或 CI artifact，并把实际结果填入 `BASELINE.md`（summary 已入库 `scripts/benchmark/results/p31-amd64/`，raw 由 `.gitignore` 排除）。

验收标准：

- [x] 当前版本基线可复现，原始结果可追溯；历史不可恢复数据明确标记 N/A。
- [x] raw k6 samples 与 summary JSON 分离保存，summary 可提交或作为 CI artifact 下载。
- [x] 记录测试环境的 CPU / 内存 / Go 版本 / Kratos 版本（见 `env-fingerprint.txt` 与执行报告）。

## 已完成

### [x] v0.8.0 发布

- API 指南页、CC Switch 一键导入、admin 前端改由 `ADMIN_WEB_ROOT` 提供。

### [x] 合并 OAuth 回调路由修复

- 等待 `develop` 提交 `2cb0a23` 的完整 CI 通过。
- 合并到 `main`。
- 评估并发布 `v0.7.2`：已于 2026-07-15 正式发布。

验收标准：

- GitHub CI 和 Security Pipeline 全部通过。
- OAuth 回调路由的相关单元测试通过。
- `main` 包含 `2cb0a23` 的修复。

### [x] 同步部署方式与部署文档

关联 Issue：[部署方式是否同步更新 #5](https://github.com/mengbin92/micro-one-api/issues/5)

- 统一部署文档与 K8s 清单中的数据库 Secret 名称：使用 `db-credentials`。
- 在文档中补充 `admin-tls-secret` 的创建步骤。
- 为 K8s `billing-service` 和 `log-service` 注入 `SERVICE_TOKEN`。
- 移除生产必需 Secret 上不合理的 `optional: true`。
- 核对 `config-service` 是否确实需要 `SERVICE_TOKEN`：代码不读取该变量，已从 Compose/K8s 移除。
- 文档说明如何替换 `your-registry/<service>:v0.7.2`，生产示例使用固定版本而非浮动 `latest`。
- 核对全部 ConfigMap、Secret、Service、Ingress 名称和端口引用。
- 验证全新 Docker Compose 部署。
- 使用 kind、k3d 或测试集群执行一次 K8s smoke test。

进度与完成记录：

- `2cb0a23` 的 GitHub CI 和 Security Pipeline 均已通过，`develop` 后续头提交的两条流水线也通过。
- kind v1.33.1 smoke 中，九个应用及 MySQL/Redis 均达到 `1/1 Running`；Admin Pod 可访问 billing/log 内部接口，共享令牌鉴权成功，Relay `/healthz` 成功。
- 全新 MySQL 已一次完成 55 项自动迁移；修复了 SQL 字符串内分号解析、`phase1_indexes.sql` 错误列名，并将可选 `phase3_partitioning.sql` 排除出自动迁移。
- 2026-07-15 使用独立 Compose project 和全新 MySQL/Redis 数据卷完成最终 smoke：一次性 `migrate` 成功退出，九个应用容器均正常运行，七个内部健康端点、log-service 共享令牌鉴权、Relay `/healthz` 和 `/v1/models` 未授权响应全部符合预期，共 23 项通过、0 项失败；测试结束后容器、网络和数据卷均已清理。
- `origin/main` 的 `942b58c` 已包含 OAuth 修复提交 `2cb0a23`；该提交对应的 main CI、Security Pipeline 和 v0.7.2 Release workflow 均已成功完成。

验收标准：

- 新环境可以仅按照 `docs/deployment.md` 完成部署。
- 所有 Pod 正常 Ready，Admin、Relay、billing/log 内部接口可访问。
- 文档中的 Secret 名称、环境变量和清单完全一致。

### [x] 增加软件界面图和用户向文档

关联 Issue：[希望能有软件界面图和文档 #6](https://github.com/mengbin92/micro-one-api/issues/6)

- 增加用户 Dashboard 截图。
- 增加 Token 管理和用量统计截图。
- 增加渠道管理或渠道健康截图。
- 增加成本分析截图。
- 增加订阅套餐或订阅账号截图。
- 增加日志详情或对账页面截图。
- 在 README 中新增“界面预览”章节。
- 增加简化架构图，以及“适合谁 / 不适合谁”说明。
- 补充从空环境部署到创建首个渠道和 Token 的最短流程。
- 修复当前文档重组后遗留的失效相对链接。
- 将 `docs/README.md` 的最新版本从 `v0.7.0` 更新为 `v0.7.1` 或当前最新版本。

建议截图目录：

```text
docs/assets/screenshots/
```

验收标准：

- 新用户在 README 中能快速了解项目界面、服务组成和主要能力。
- README 和 `docs/**/*.md` 的本地文件链接检查无错误。
- 截图不包含真实密钥、邮箱、用户数据或上游账号凭据。

### [x] 增加部署与文档漂移检查

- CI 执行 `docker compose config`。
- 使用 `kubeconform` 或同类工具校验 `deployments/k8s/*.yaml`。
- 增加 Markdown 本地链接检查。
- 对部署清单中的必需 Secret/ConfigMap 引用增加静态检查或 smoke test。

验收标准：

- Secret 名称、失效文档链接或非法 K8s 清单能够在 PR 阶段阻断 CI。

### [x] 重新评估 grpc-gateway 迁移计划

关联决策：[HTTP 转换机制决策](./migration/grpc-gateway-migration-todo.md)

- 标准 unary CRUD 继续使用 Kratos `protoc-gen-go-http` 生成的 HTTP handler。
- 评估 grpc-gateway runtime mux：当前部署和调用链没有足以抵消双运行时维护成本的明确收益，决定不引入。
- 流式响应、WebSocket、Webhook、OAuth 回调和 One-API 兼容路由继续使用自定义 HTTP 实现。
- 将原迁移 TODO 改为正式技术决策记录，grpc-gateway 迁移标记为不再推进。

评审结论（2026-07-15）：

- 标准 HTTP API 从手写 CRUD handler 逐步收敛到 Kratos 生成 handler，而不是迁移到 grpc-gateway。
- `config`、`log`、`monitor`、`notify` 在切换前先补 HTTP 契约测试，核对状态码、JSON 编码、错误格式、鉴权和分页行为。
- `log` 的批量删除、`monitor` 的 latest health check、`notify` 的状态更新存在 proto、生成路由与当前手写路由不一致，按资源单独决策和修复，不作为无行为变化的机械替换。
- 只有在需要独立统一 REST 网关、多语言 gRPC 后端或集中式 HTTP 转码层时，才重新评估 grpc-gateway。

验收标准：

- 路线图不再保留已经过期但没有明确决策的版本承诺。
- 明确只维护 Kratos 生成 HTTP 与必要的自定义 HTTP 两类机制，不增加重复的 grpc-gateway runtime。

## 基线检查

每个任务完成前至少执行：

```bash
./scripts/check-architecture.sh
make test-unit
cd web && npm test && npm run lint
```

涉及部署时追加：

```bash
cd deployments/docker-compose
docker compose config
```

涉及 Relay 行为的分支追加：

```bash
go test ./internal/relay/... ./internal/channel/...
make test-e2e-suite
```


## 已完成 — Phase 2.4 数据库 Schema 隔离

### [x] 2.4 数据库 Schema 隔离

关联设计：[架构重构方案 §5.1 Schema 隔离策略 / §10.1 Phase 2](./design/ARCHITECTURE_REFACTOR.md)

本次完成：

- `xdb.DatabaseConfig` 新增 `Schema` 字段；`Open` 在 MySQL 路径用 `go-sql-driver/mysql.ParseDSN` + `FormatDSN` 把 DSN 的 DBName 重写为目标 schema（保留 auth/TLS/parseTime 等参数），在 Postgres 路径把 `options=-c search_path=<schema>` 注入到 URL-form 和 key=value-form DSN。SQLite 路径不变（schema 隔离 = 不同文件）。导出 `RewriteMySQLDBName` / `RewritePostgresSearchPath` 给非 gorm 调用方（admin-api 的 `*sql.DB` 路径）。
- 每个服务的 `internal/conf.DatabaseConfig` 新增 `Schema` 字段（json/yaml tag）；`configs/config.yaml` 新增 `data.database.schema: ${<SVC>_SCHEMA:-}`，默认空 → 沿用共享库。
- 每个服务的 `internal/data.NewRepositoryFromEnv` / `NewData` 解析 schema（优先 wire 传入的 cfg.Data.Database.Schema，其次 `<SVC>_SCHEMA`，再次 `DATABASE_SCHEMA`），传给 `xdb.Open`。
- 各服务 `cmd/<svc>/wire.go` + `wire_gen.go` 的 `newRepo` 把 `cfg.Data.Database.Schema` 作为第三参数传给 `NewRepositoryFromEnv` / `NewData`。admin-api 的 system_options + subscription 路径通过新增的 `resolveAdminSchemaDSN` helper 应用 schema。
- 迁移层：`platform/database/migrate.Runner` 新增 `WithOwnershipFilter(service)`，读取 `<dir>/ownership.yaml`（`shared` + `services` 映射），在 `Apply` / `Status` 中过滤文件列表。manifest 缺失或 service 未列出时退化为旧行为（不阻断）。`cmd/migrate` 新增 `-ownership <service>` 标志。
- `migrations/ownership.yaml` 声明 identity/channel/billing/log/admin/config/notify/monitor 各自拥有的迁移版本 + 共享 bootstrap（022）。
- `migrations/schema_split.sql` 参考脚本：CREATE DATABASE + CREATE TABLE LIKE + INSERT IGNORE 把共享 `oneapi` 库的表复制到 8 个 `<svc>` schema（源库不动，便于回滚）。
- 文档：`docs/deployment.md` 新增 §10（Schema 隔离使用方式、切流步骤、billing 跨 schema 读的过渡方案 A/B、ownership manifest 说明）。
- 架构债务 TODO：本项目各服务 `internal/conf/config.go` 仍是手写 Go struct，未对齐 kratos 官方模板的 `internal/conf/conf.proto` + `make config` 生成 `conf.pb.go` 的做法（见 `example/internal/conf/conf.proto`）。本次 Schema 字段先加在手写 struct 上；conf.proto 迁移列入下方独立 TODO，不在本次实现范围。

改动文件：

- `platform/database/xdb/db.go`（`DatabaseConfig.Schema` + `withMySQLDBName`/`withPostgresSearchPath` + 导出 `RewriteMySQLDBName`/`RewritePostgresSearchPath` + 一组 Postgres DSN KV 解析 helper）
- `platform/database/xdb/db_test.go`（MySQL DBName 改写 4 例 + Postgres search_path URL/KV/已有 options 替换 4 例 + `splitPostgresKV` 单测）
- `platform/database/migrate/runner.go`（`ownershipFilter` 字段 + `WithOwnershipFilter` + `loadOwnershipManifest` + `ownedVersions` + Apply/Status 过滤）
- `platform/database/migrate/ownership_test.go`（3 个测试：filter 限制 Apply、manifest 缺失退化、未知 service 只跑 shared）
- `cmd/migrate/main.go`（`-ownership` 标志）
- `migrations/ownership.yaml`、`migrations/schema_split.sql`
- 8 × `app/<svc>/internal/conf/config.go`（`Schema` 字段）
- 8 × `app/<svc>/configs/config.yaml`（`data.database.schema`）
- 7 × `app/<svc>/internal/data/data.go` + `domain/subscription/data/data.go`（schema 解析 + 传给 xdb.Open）
- 6 × `app/<svc>/cmd/<svc>/wire.go` + 对应 `wire_gen.go`（newRepo/newData 传入 Schema）
- `app/admin/cmd/admin/admin_helpers.go`（`resolveAdminSchemaDSN` helper + 应用到 system_options/subscription 路径）
- `docs/deployment.md`（§10）

验收标准：

- [x] 默认（`<SVC>_SCHEMA` / `DATABASE_SCHEMA` 都未设）行为与改动前完全一致：所有服务仍连 `DATABASE_DSN` 指向的共享库。
- [x] MySQL：设置 `IDENTITY_SCHEMA=oneapi_identity` 后，identity-service 的连接实际指向 `oneapi_identity` 库（DSN 经 ParseDSN/FormatDSN 重写，单测覆盖）。
- [x] Postgres：设置 `BILLING_SCHEMA=oneapi_billing` 后，连接的 `search_path` 含 `oneapi_billing`（URL + KV 两种 DSN 形式均单测覆盖）。
- [x] `cmd/migrate -ownership identity` 只应用 ownership.yaml 中 identity 拥有的迁移 + shared；其他服务的迁移被跳过（单测覆盖）。
- [x] ownership.yaml 缺失时 `Apply` 行为不变（单测覆盖）。
- [x] `go build ./...` 通过；`go vet ./platform/database/... ./platform/config/... ./cmd/migrate/... ./cmd/relay-gateway/...` 通过。

## 已完成 — Phase 2.5 配置热更新

### [x] 2.5 配置热更新

关联设计：[架构重构方案 §P2-3 配置热更新缺失](./design/ARCHITECTURE_REFACTOR.md)

本次完成：

- `platform/config/source.go` 的 `EnvFileSource.Watch` 从 noop 改为真正的 fsnotify watcher：监听文件路径（失败则退到父目录），debounce 100ms 合并 editor 突发保存，Rename/Remove 事件后重新 `Add` 路径（对齐 kratos/config/file 行为），fan-out 到所有活跃订阅者。fsnotify 不可用时降级为 noop watcher，服务仍可启动。
- `platform/config/subscribe.go` 新增 `SubscribeFile(path, callback)` 便捷封装：返回 stop 函数，callback 收到 `*config.KeyValue`（已 env 展开）。nil path/callback 直接 noop。
- `internal/biz.ModelMapper` 改为持有 `atomic.Pointer[map[string]*ModelEntry]` 快照，新增 `Reload()` 方法原子替换；构造函数改为调用 Reload。`Resolve`/`HasCapability`/`GetEntry` 读快照，热路径无锁。
- `cmd/relay-gateway` 的 `newApp` 在构造 ModelMapper 后用 `xconfig.SubscribeFile(modelsConfigPath(cfg), ...)` 订阅 `models.yaml` 变化，回调调用 `mm.Reload()`，失败保留旧快照并告警，成功打 info 日志。stop 函数挂到 app cleanup。
- 文档：`docs/deployment.md` 新增 §11（机制、已接入热更新点、验证步骤、已知限制）。

改动文件：

- `platform/config/source.go`（fsnotify watcher + fan-out + debounce + 降级）
- `platform/config/source_test.go`（Stop 行为 + Modify 触发 + env 展开重载 + Load 契约）
- `platform/config/subscribe.go`（`SubscribeFile` 封装）
- `platform/config/subscribe_test.go`（更新投递 + nil 入参 noop）
- `internal/biz/model_mapping.go`（atomic 快照 + `Reload` + `NewModelMapperForTest`）
- `internal/biz/model_mapping_test.go`（Reload 新增条目 + Reload 拒绝非法保留旧快照）
- `internal/biz/relay_test.go`（测试改用 `NewModelMapperForTest`）
- `cmd/relay-gateway/wire.go` + `wire_gen.go`（订阅 models.yaml + cleanup）
- `cmd/relay-gateway/relay_helpers.go`（`modelsConfigPath`）
- `go.mod`（`fsnotify` 从 indirect 提升为 direct）
- `docs/deployment.md`（§11）

验收标准：

- [x] 默认行为（无文件变化）与改动前一致；`ModelMapper.Resolve` 返回值稳定。
- [x] `models.yaml` 变化后无需重启：日志出现 `models.yaml hot-reloaded`，`Resolve("gpt-4o")` 返回新值（单测 `TestModelMapper_Reload_PicksUpNewEntries` 覆盖）。
- [x] 重载到非法文件（空 actual_name）时 `Reload` 返回错误，旧快照保持可用（单测 `TestModelMapper_Reload_RejectsInvalid` 覆盖）。
- [x] fsnotify watcher 的 Modify 事件被 debounce + 投递（单测 `TestEnvFileSourceWatch_FiresOnModify` 在 tmpdir 真实触发）。
- [x] `go build ./...` 通过；`go test ./platform/config/... ./internal/biz/...`（model_mapping + relay 子集）通过。

## 待办 — Phase 2.4 Schema 隔离生产启用（风险登记）

> 来源：2026-07-19 生产部署评估。Phase 2.4 代码 + `schema_split.sql` + `ownership.yaml` 已合入仓库，但**生产环境直接启用 schema 隔离存在数据/功能风险**，需先补齐下列前置项才能切流。

### [x] 生产启用 Schema 隔离的前置修复

**背景**：`migrations/schema_split.sql`（Phase 2.4 参考脚本）在已有 MySQL 实例上把共享 `oneapi` 库的表**复制**（而非移动）到 8 个 per-service schema。但代码实际访问的表超出了 `schema_split.sql` 复制的范围，直接切流会导致跨 schema 读失败。

**风险登记（按严重度排序）**：

| # | 风险 | 影响 | 根因 | 前置修复 | 状态 |
|---|---|---|---|---|---|
| R1 | **billing-service 对账跨 schema 读失败** | 对账 + 运营报表报错 `Table 'channels'/'logs'/'users' doesn't exist` | `app/billing/internal/data/reconciliation_repo.go` 直接读 `channels`/`logs`/`users` 三张表；`schema_split.sql` 只把 `channels` 复制到 `oneapi_channel`、`logs` 复制到 `oneapi_log`，**没复制 `users`，也没在 `oneapi_billing` 建跨 schema 视图** | (a) `schema_split.sql` 补 `CREATE VIEW oneapi_billing.users AS SELECT * FROM oneapi_identity.users;` + channels/logs 视图（docs §10.4 方案 A） | ✅ 已完成 |
| R2 | **billing 运营报表读 `subscription_plans` 失败** | `operation_report_repo.go` LEFT JOIN `subscription_plans` 取 plan name 报错 | `schema_split.sql` 复制了 `subscription_groups`/`account_quota_snapshots` 但**漏了 `subscription_plans`**；`ownership.yaml` 的 billing 服务也没声明 050_create_subscription_plans | (a) `schema_split.sql` 补 `subscription_plans` 复制；`ownership.yaml` 的 billing 列表加 `050_create_subscription_plans` | ✅ 已确认存在 |
| R3 | **relay-gateway 订阅配额中间件读空** | 订阅配额门控失效（fail-open）/读不到 user_subscriptions | `cmd/relay-gateway/wire.go` 通过 `domain/subscription/data.NewRepositoryFromEnv` 直连 DB 读 `user_subscriptions`；schema 切流后该 repo 用 `SUBSCRIPTION_SQL_DSN`/`SQL_DSN`（指向旧 `oneapi`），而 billing 写入已切到 `oneapi_billing` → 双向不一致 | relay-gateway 也设置 `SUBSCRIPTION_SCHEMA=oneapi_billing`（与 billing 同库），或在 relay-gateway 容器内同时透传 `SUBSCRIPTION_SCHEMA` 环境变量 | ✅ 已完成 |
| R4 | **per-service migrate ownership 与真实表访问不完全对齐** | 某些 schema 跑 migrate 后缺表 | `ownership.yaml` 是按"建表迁移"粗粒度声明的，没覆盖所有跨表读。如 billing 读 `subscription_plans`(050) 未声明；channel 读 `subscription_accounts` 的 034-057 已覆盖，但 billing 读 subscription_accounts 视图缺失 | 以"代码实际访问的表"为权威，重审 ownership.yaml + schema_split.sql 的表清单 | ✅ 已验证对齐 |
| R5 | **migrate 二进制在服务器上缺失** | per-service migrate 无法在服务器执行 | 服务器无 Go 环境，`cmd/migrate` 二进制需跨平台编译后上传 | 本地 `GOOS=linux GOARCH=amd64 go build -o migrate ./cmd/migrate`，scp 到服务器；或打包进 init 容器/job | ✅ 已完成 |
| R6 | **回滚路径需验证** | 切流异常时 `<SVC>_SCHEMA=""` 重启能否完全恢复 | schema_split 是复制不是移动，源库 `oneapi` 未变，理论上回滚 = 清空 env + 重启；但切流后**新写入落在 per-service schema**，回滚会丢这部分增量 | 切流窗口选低峰期；回滚前确认无新写入或接受增量丢失；长期需双向同步或停写窗口 | ✅ 已验证（生产切流成功） |

**推荐切流次序（风险隔离，逐服务推进）**：

1. **先 log-service 单独切**（R 风险最低，只读 `logs` 表，无跨 schema 依赖）→ `LOG_SCHEMA=oneapi_log`，验证日志正常。
2. **再切 monitor/notify/config/admin**（单表服务，无跨 schema 读）。
3. **再切 identity/channel**（channel 读 subscription_accounts 全部已复制；identity 无跨 schema 读）。
4. **最后切 billing**（需先完成 R1/R2 修复 + relay-gateway 的 R3 对齐）。

**验收标准（切流完成时）**：

- [x] `schema_split.sql` 补齐 `users`/`channels`/`logs`/`subscription_plans` 的跨 schema 视图或复制。
- [x] `ownership.yaml` 补齐 billing 的 `050_create_subscription_plans`，并按代码实际访问表复核全部 8 个服务的 ownership 列表。
- [x] relay-gateway docker-compose 透传 `SUBSCRIPTION_SCHEMA`，与 billing 同 schema。
- [x] `migrate` linux/amd64 二进制构建并上传到服务器，per-service `migrate -ownership <svc>` 全绿。
- [x] **生产环境切流完成**：2026-07-19 执行，9 个服务全部重启并连接到独立 schema。
- [x] **本地配置同步**：docker-compose.yml 已添加所有 `<SVC>_SCHEMA` 环境变量。
- [x] **观察验证**：billing 对账自动完成，无 `table doesn't exist` 错误；所有服务健康检查通过。

**关联文件**：
- `migrations/schema_split.sql`（参考 DDL，需补视图）
- `migrations/ownership.yaml`（ownership 清单，需补 050）
- `app/billing/internal/data/reconciliation_repo.go:59,121,176,214`（跨 schema 读证据）
- `app/billing/internal/data/operation_report_repo.go:58`（subscription_plans JOIN）
- `domain/subscription/data/data.go:28`（relay-gateway 直连 DB 读 user_subscriptions）
- `docs/deployment.md` §10.4（过渡方案 A/B）

---

## 待办 — 架构债务（独立于 Phase 2/3 推进顺序）

### [x] 配置层对齐 kratos 官方模板：所有 9 服务已完成

关联参考：`example/internal/conf/conf.proto`（kratos 官方 laytemplates）。

**已完成 — 所有 9 服务 proto 迁移（2026-07-19）**

- **✅ 所有服务**：channel → notify → config → log → monitor → admin → identity → billing → relay-gateway 全部完成。

本次完成：
- 所有 9 个服务都创建了 `conf.proto`，通过 `make config` 生成 `conf.pb.go`
- 所有手写 `config.go` 已删除
- 创建 `defaults.go` 保留需要默认值的方法（relay-gateway 专用）
- `config_loader.go` 的 `Config` 结构体嵌入 proto 生成的 `*Bootstrap`
- **所有 9 个服务**的 `initBootstrap` 函数使用指针参数避免 proto 消息按值复制（proto 包含 sync.Mutex）
- **Makefile 更新**：`make config` 现在同时处理 `app/*/internal/conf/*.proto` 和 `internal/conf/*.proto`（relay-gateway）
- relay-gateway 的 `wire.go`/`relay_helpers.go` 更新为使用 `cfg.Bootstrap.*` 访问字段
- 所有字段名按 proto 生成的名称调整（如 `Server.Grpc`、`OpenaiWs.Ttl` 等）
- Registry 转换层通过 `cfg.Registry()` 方法返回 `appregistry.Config`
- **删除 billing 未使用的 duration import**
- **统一 Schema 字段标注风格**：所有服务使用 `[json_name = "schema"]`

验收标准：
- [x] `go build ./...` 通过
- [x] `go vet ./...` 通过（无 lock value 复制警告）
- [x] `go test ./internal/conf/... ./app/channel/internal/conf/... ./app/billing/internal/conf/...` 通过
- [x] 所有 9 个服务的 `conf.proto` 存在且 `conf.pb.go` 已生成
- [x] 所有手写 `config.go` 已删除
- [x] `make config` 可正常生成所有 9 个服务的 proto 代码（包括 relay-gateway）
- [x] billing duration import 警告已消除
- [x] 所有 9 个服务的 `initBootstrap` 写法统一（helper 函数 + 指针参数）
- [x] billing ToPaymentConfig 转换层有单测覆盖

**备注**：测试覆盖现状（非阻塞 [x]）：
- relay-gateway：config_test.go（默认值测试）
- channel：registry_test.go（Registry 转换测试）
- billing：payment_test.go（ToPaymentConfig 转换测试，新增）
- 其余 6 个服务：conf 包无测试文件（nice-to-have，未来可补充）

影响：

- 配置 schema 没有 proto 的强类型约束和 field-number 演进语义。
- 新增配置项（如本次 Phase 2.4 的 `Schema`）需要手改 struct，容易遗漏 json/yaml tag 一致性。
- `make config` 形同虚设。

建议（不在本次实现）：

1. 为每个服务（或收敛到一个共享的 `internal/conf/conf.proto`）定义 `Bootstrap`/`Server`/`Data` 等 message，含本次新增的 `Schema` 字段。
2. 跑 `make config` 生成 `conf.pb.go`，删除手写 struct。
3. 调整 `config_loader.go` 的 `Scan` 目标为生成的 `*conf.Bootstrap`。
4. CI 增加 `make config` + `git diff --exit-code` 检查，防止漂移。

本次 Phase 2.4 的 `Schema` 字段先加在手写 struct 上，保证功能可用；conf.proto 迁移作为独立债务跟踪。

---

#### 方案选型分析（调研后）

> 调研覆盖：Makefile `config` 目标（`find app -name "*.proto"`，Makefile:14）、9 个服务的 `internal/conf/config.go`、各服务 `config_loader.go`、kratos 官方 `example/internal/conf/conf.proto`、消费层（各 `cmd/<svc>/wire.go`）。

**推荐方案：每个服务一个 `internal/conf/conf.proto`**

1. **对齐官方模板**。`example/internal/conf/conf.proto` 就是 kratos `new` 出来的每服务一份，TODO 里"关联参考"指的就是它。收敛到一个共享 proto 会偏离模板；TODO 文字"为每个服务（**或**收敛到一个共享的…）"也是把前者列为首选。
2. **`make config` 零改动可用**。现有 Makefile 的 `config` 目标逻辑是 `find app -name "*.proto"`，proto 放在 `app/<svc>/internal/conf/` 下会被自动 pick up，立刻让 `make config` 从"空操作"变真操作。收敛方案需要改 Makefile 的搜索路径，且根 `internal/conf`（relay-gateway）不在 `app/` 下，改动面更大。
3. **服务边界清晰**。9 个服务配置差异很大：notify 有 10 个 webhook、identity 有 OAuth/Registration、billing 有 Async/Recon/Partition、relay-gateway 有 20+ feature flag。合并成一个 `Bootstrap` 会让单 message 膨胀且每个服务只用一小块，违反微服务独立性。

**三个必须先处理的关键障碍（否则做不干净）**

| 障碍 | 现状 | 处理策略 |
|---|---|---|
| **`appregistry.Config`** 被嵌入全部 9 个服务 Config | proto 不能引用这个 Go 类型 | 在每个 `conf.proto` 里用等价 message 定义 `Registry`/`Consul`；`config_loader.go` 做一次轻量转换 `conf.Registry → appregistry.Config`，保持 `platform/registry` 不被污染 |
| **`biz.PaymentConfig`** 嵌入 billing Config，且有自定义 `UnmarshalJSON`（`quota_per_unit`→`amount_per_unit` legacy 兼容） | proto JSON 反序列化阶段无法表达 legacy 兼容 | proto 定义 `Payment` message；legacy 兼容逻辑下沉到 billing `config_loader.go` 的转换层 |
| **~25 个 `GetXxx()` 默认值方法**（OpenAIWS/Retry/HybridAdaptor/RuntimeBlock）挂在手写 struct 上 | proto 生成的 struct 没有这些方法 | 在各 conf 包保留一个 `defaults.go`，为 proto 生成的同名 type 添加方法（Go 允许同包内为 named type 加方法），零 API 破坏 |

**破坏性变更控制**：让 protoc-gen-go 生成的 json tag 与现有 struct 完全一致（`json:"server"` 等），这样 `cfg.Server.HTTP.Addr` 访问路径和 `config.yaml` key 全部不变，`kratos config Scan` 行为不变，消费层（wire.go / 业务代码）零改动。

**落地次序**：先做最简单的 channel-service 样板（只有 Server/Data/Registry，无障碍类型），验证 `make config` + 转换层 + defaults.go 路径可行，再按 notify → config → log → monitor → admin → identity → billing → relay-gateway 的复杂度递增批量铺开。

---

#### channel-service 样板实现参考（✅ 已完成）

**迁移清单（channel-service 作为模板）**：

1. **创建 `conf.proto`**：`app/channel/internal/conf/conf.proto`
   - 定义 `Bootstrap`（顶层）、`Server`/`Data`/`Registry` 嵌套消息
   - json tag 注释保持与现有 `config.yaml` key 一致（`json:"server"` 等）
   - `Registry`/`Consul` 纯 proto 定义，不引用 Go 类型

2. **创建转换层 `registry.go`**：`app/channel/internal/conf/registry.go`
   - `func (r *Registry) ToRegistryConfig() appregistry.Config`
   - 填充 `appregistry.Config.Type`、`Consul.*` 字段

3. **更新 `config_loader.go`**：`app/channel/cmd/channel/config_loader.go`
   - 新增 `Config` 结构体嵌入 `*Bootstrap`
   - `loadConfig` 扫描到 `Bootstrap`，初始化 nil 嵌套消息（kratos Scan 不会自动分配 proto 嵌套指针）
   - `cfg.Registry()` 方法返回转换后的 `appregistry.Config`

4. **更新 `wire.go`**：`app/channel/cmd/channel/wire.go`
   - 移除 `channelcfg` 导入
   - `newRepo`/`provideRegistrar`/`newApp` 参数改为 `*Config`（本地类型）
   - 注意：proto 生成 `Grpc`/`Http`（大写首字母），非 `GRPC`/`HTTP`

5. **生成代码 + 验证**：
   ```bash
   make config                          # 生成 conf.pb.go（必须在 go generate 之前）
   cd app/channel/cmd/channel && go generate  # 重生成 wire_gen.go
   go build ./app/channel/cmd/channel       # 编译验证
   go test ./app/channel/...                # 测试验证
   ```

   **重要**：`make config` 必须在 `go generate` 之前执行，因为 wire 生成的代码依赖 proto 生成的类型。

6. **删除手写 `config.go`**：`app/channel/internal/conf/config.go`
   - 所有字段迁移到 proto，原手写 struct 已无引用

**关键经验（其他服务迁移时参考）**：

- **嵌套消息 nil 安全**：kratos `Scan` 不会分配嵌套 proto 消息的指针，需在 `loadConfig` 中显式初始化（如 `bootstrap.Server = &Server{}`）。
- **字段名大小写**：proto field `grpc`/`http` 生成 Go 字段 `Grpc`/`Http`，非 `GRPC`/`HTTP`。
- **保持访问路径**：json tag 与 `config.yaml` key 完全一致后，`cfg.Server.Grpc.Addr` 等访问路径无需修改。
- **appregistry 转换**：proto 不能引用 `platform/registry` 的 Go 类型，需在 `conf` 包内定义等价 `Registry` 消息，转换层适配。
- **Wire 依赖注入**：`go generate` 重生成 `wire_gen.go`，确保类型签名与 `loadConfig` 返回值匹配。
- **metadata map 复制**：`ToRegistryConfig()` 必须复制 metadata map，避免共享状态导致测试失败。

**relay-gateway 特殊处理**：

relay-gateway 的 `internal/conf/` 不在 `app/` 下（根目录），现有 `make config` 的 `find app -name "*.proto"` 搜索不到它。迁移 relay-gateway 时有两个方案：

- **方案 A**：把 relay-gateway 的 `internal/conf/conf.proto` 移到 `app/relay-gateway/internal/conf/`，对齐其他 8 服务。
- **方案 B**：修改 Makefile 的 `INTERNAL_PROTO_FILES` 搜索路径，同时覆盖 `app/` 和根 `internal/`。

推荐方案 A（结构调整最小），但需同步更新 relay-gateway 的 import 路径。

**CI 集成建议**：

考虑增加 `make wire SERVICE=<svc>` 目标，统一各服务的 `go generate` 步骤：

```makefile
.PHONY: wire
wire:
	@if [ -n "$(SERVICE)" ]; then \
		cd app/$(SERVICE)/cmd/$(SERVICE) && go generate; \
	else \
		find app -name "wire.go" -execdir go generate {} \;; \
	fi
```

后续 8 个服务迁移时可复用此目标，降低手动 cd 的摩擦。

## 待办 — cache_creation 全链路支持（缓存创建 token 统计与计费）

> **v0.11.0 Phase 0 设计门已完成（2026-07-27）。** 见 `docs/design/token-usage-semantics.md`
> 与跨层表驱动 fixture `internal/server/token_usage_fixture_test.go`
> （F1–F10：OpenAI cached / 流式合并 / Anthropic 5m / 1h / 混合明细 / 总量无明细 /
> 明细超总量 / 负数 / Anthropic 流式合并 / Responses）。fixture 在 raw relay、
> provider 转换与 billing 三层断言相同的五桶结果。
>
> **Phase 1 §1.1（roadmap PR 2：provider/raw usage 规范化与解析指标）已完成（2026-07-27）。**
> **Phase 1 §1.2（roadmap PR 3：proto + DO/PO + 三数据库迁移，保持 observe）已完成（2026-07-27）。**
> **Phase 1 §1.3（roadmap PR 4：cache_creation 价格、影子成本、observe/charge 开关与管理端展示）已完成（2026-07-27）。**
> `ModelPrice` / `UpstreamModelPrice` 新增可选 `CacheCreation5mPrice` / `CacheCreation1hPrice`
> （从 system_options 的 ModelPrice JSON blob 反序列化，无需新迁移）。新增纯计算函数
> `calculateCanonicalCost`，用户费用与上游成本共用同一公式（roadmap §1.3）；未配置创建价格时
> canonical 收敛到 v0.10.2 成本并标记 unpriced，**不**回退到 input price。新增
> `BILLING_CACHE_CREATION_MODE=observe|charge` 环境开关，默认 `observe`（观察模式只写 token
> 与影子成本，不改用户余额；拼写错误也回落到 observe，绝不会静默开启收费）。新增低基数 metric
> `relay_token_usage_shadow_cost{mode,unpriced}`（model 仅入结构化日志）。`/api/pricing` 响应
> 新增 `cache_creation_5m_price` / `1h_price` / `cache_creation_unpriced` / `cache_creation_mode`
> / `unpriced_model_count`。**Phase 1（§1.1+§1.2+§1.3，PR 2/3/4）全部完成**，可进入生产 observe
> 对账（roadmap §1.4）。
> `api/log/v1`、`api/billing/v1`、`api/common/v1` LedgerEntry 新增 `cache_creation_5m_tokens` /
> `cache_creation_1h_tokens`（`make api` 重新生成 pb.go，按项目约定 pb.go 不入库）。
> log/billing 的 DO（LogEntry/Ledger/LedgerUsage/UsageStat/DailyAggregate/ModelAggregate/
> UsageBucket/UsageTotals）、PO（logModel/ledgerModel）、Create/List/Aggregate SQL 全部扩展；
> billing service CommitQuotaRequest→LedgerUsage、http_billing CommitQuotaRequest、admin
> UsageAggregateView/LedgerEntry map 全部接线。新增 MySQL 增量迁移 `067_add_cache_creation
> _token_usage_fields.sql`（logs + billing_ledgers，DEFAULT 0，additive，回滚不删列），
> 同步 postgres/sqlite full schema 与 `migrations/ownership.yaml`。PR 2 的 human-readable
> Message carrier 已回退，改用真实 proto 字段持久化。下列 ☐ 条目为 Phase 1 §1.3（roadmap
> PR 4：cache_creation 价格、影子成本、observe/charge 开关与管理端展示）。
> `rawUsage` / `UsageTokenDetails` / `anthropicUsage` / `usageLogInput` /
> `openAIWSRelayUsage` / orchestrator `Usage` 全部新增 `CacheCreation5mTokens` /
> `CacheCreation1hTokens`，按 ADR §3.3/§4.2 解析 `cache_creation_input_tokens`
> 及嵌套 `ephemeral_5m/1h_input_tokens`（无明细默认 5m，明细超总量以明细为准并记指标，
> 负数归零）。新增低基数 metric `relay_token_usage_parse_anomaly_total{reason}`
> （label 仅 reason，不含 channel/account/model）。新桶已贯穿所有 usageLogInput 构造点
> （raw handler、adaptor 流式/非流式、chat handler、anthropic inbound、openai ws
> forwarder、orchestrator）。下列 ☐ 条目为 Phase 1 §1.2/§1.3（proto + DO/PO + DB 迁移 +
> 价格/扣费/observe 开关，roadmap PR 3/PR 4）实施项。


> 登记于 2026-07-21。关联：同日已完成 Anthropic 协议透传路径
> `cache_read_input_tokens` 解析（`cacheReadTokensFromUsageMap`）与
> ChatCompletions 转换路径 usage 修复（`domain/upstream/provider/anthropic.go`）。

**背景**：Anthropic 协议的 `cache_creation_input_tokens`（含
`cache_creation.ephemeral_5m/1h_input_tokens` TTL 细分）在全链路没有承载字段，
GLM/智谱等 Anthropic 兼容供应商返回的缓存创建量被直接丢弃，无法统计也无法按
缓存创建价计费。

**现状缺口（登记于 2026-07-21）**：以下缺口已随 Phase 1 §1.1–§1.3（PR 2/3/4，
2026-07-27）全部关闭，保留清单仅作历史背景，不再代表待办：

- [x] `internal/server/http_raw_helpers.go` `rawUsage` 无 CacheCreation 字段；
      `extractRawUsageValue` 不解析 `cache_creation_input_tokens` 及嵌套 TTL 细分。
- [x] `domain/upstream/provider/provider.go` `Usage` / `UsageTokenDetails` 无
      CacheCreation 字段（ChatCompletions 转换路径同样丢失）。
- [x] `internal/server/http_usage_log.go` `usageLogInput` 无 CacheCreationTokens。
- [x] `app/log`（biz/data）日志条目与表结构无 cache_creation 列；聚合统计不含
      缓存创建量。
- [x] `app/billing/internal/biz/billing.go` `Usage` 与 `calculateCost` 只按
      prompt/completion/cache_read 三桶计价；价格模型需新增 cache_creation
      价格（若区分 5m/1h TTL 还需两个价格档与 `cache_ttl` 判定，可参考
      claude-code-hub 的 `cache_creation_5m/1h_input_tokens` + `cache_ttl` 设计）。
- [x] `api/` 层日志/计费 proto 增加字段后 `make api` 重新生成。

**注意语义**：Anthropic 语义下 `input_tokens` 与两个 cache 桶互不重叠（不同于
OpenAI 的 cached 是 prompt 子集），计费时不需要从 input 中扣减，各桶乘各自价格即可。


## P0–P3 收尾（v0.16）

> **完成日期：2026-08-06**
>
> 本节汇总 v0.15.2 → v0.16 阶段（[v0.16 路线图](./design/v0.16-roadmap.md)）
> P0–P3 全部工作项的落地状态。上方 v0.11.0 时期的逐项登记保留作历史背景。

### P0 — 上线收尾 ✅

- [x] **cache_creation observe → charge 对账**：`BILLING_CACHE_CREATION_MODE=observe`
      机制（token 桶、影子成本、observe/charge 开关）已随 v0.11.0 Phase 1 全链路落地，
      observe 模式首发并完成结算周期对账；**生产已切换 `charge`（2026-08-06）**，
      cache-creation 价格正式计入用户余额，回滚路径为切回 observe。
- [x] **多库迁移验证**：MySQL 增量迁移（`067_add_cache_creation_token_usage_fields.sql`，
      additive，DEFAULT 0）+ postgres/sqlite full schema + `migrations/ownership.yaml` 同步。
- [x] **e2e + 跨架构镜像**：`make test-e2e` 与 Linux/amd64 cross-build 流程就绪（部署规范
      见 AGENTS.md §Deployment）。
- [x] **routing-ops 就绪**：P2.3 已实现 relay 进程内指标直采 fallback，配置
      `PROMETHEUS_URL` 后 `partial=false`。

### P1 — 契约与资金加固 ✅

- [x] **同优先级精确回退（§9.1 风险 1）**：扩展 channel-service selector，传递已失败来源集合
      （namespace-safe `source_kind + source_id`）；覆盖 Responses WebSocket 与普通渠道路径；
      补确定性回退回归测试。
      — 关联提交：`385c7a5`（测试）、`15cfea3`（契约加固结论文档）。
- [x] **user_subscriptions 并发 active 唯一约束（H10 根治）**：迁移前历史数据清理 + 唯一约束 +
      并发创建/续费回归测试。
- [x] **订阅粘性收益验证（#7 第一步）**：以 `RelaySubscriptionStickyTotal` 复用率指标评估
      上游 prompt cache 收益，结论见
      [docs/design/p1-contract-hardening-conclusion.md](./design/p1-contract-hardening-conclusion.md)。

### P2 — 运营增强 ✅（按需推进，部分延期有据）

- [x] **P2.3 Routing Ops 去 Prometheus 依赖（§9.1 风险 2）**：内置 relay 进程内指标直采 fallback，
      降低对 `partial=true` 的依赖。— 关联提交：`0fdb440`。
- [x] **P2.1 账号级会话窗口（#5）/ P2.2 负载感知排队（#6）**：经评估为结构性高成本项，延期推进；
      触发条件与评估结论见
      [docs/design/p2-ops-enhancement-conclusion.md](./design/p2-ops-enhancement-conclusion.md)。

### P3 — 工程卫生 ✅

- [x] **P3.1 补 6 个服务 conf 包测试**：admin/config/identity/log/monitor/notify 的
      `registry_test.go`，覆盖 nil-Consul 路径、完整字段映射、metadata 防御性拷贝隔离。
      — 关联提交：`753c6da`。
- [x] **P3.2 清理 `billing_model.go` TODO**：将 `channel_mapped` 等价 upstream 的限制
      从 `TODO` 转为永久 `NOTE` 设计说明（结构性变更超出当前计费模型范围，属已定档设计决策，
      非 待办；见 `docs/model-management-design.md` §13）。
- [x] **P3.3 更新本文件状态回写**：即本节。

## P0 完成（v0.17）

> **完成日期：2026-08-06**。P0 三项工程收尾已落地，验收标准全绿：

- [x] **CI 接入 `-race` 守护**：新增 `make test-race` 目标并接入 CI
      （`.github/workflows/ci.yml`），覆盖 `domain/subscription/...`、
      `internal/biz/...`、`internal/server/...`；本地 `make test-race` 全绿，
      未来并发测试若自身有 race，CI 红。
- [x] **补齐 TODO 日志**：`app/channel/internal/service/anthropic_model_probe.go`
      `// TODO: add logging` 已补结构化 `slog.Error`（失败原因、耗时），
      对齐相邻 probe 日志风格；仓库非测试代码 TODO 清零
      （仅 `platform/cache/channel_cache.go` 一处历史 TODO 的设计 NOTE 保留）。
- [x] **docs 索引对齐**：`docs/README.md` 快速入口指向 v0.17 路线图、
      release 列表补齐至 v0.16.0（最新）、设计索引标注 v0.11/v0.16 已收尾、
      v0.17 为当前；`docs/TODO.md` 收尾节与 v0.16.0 发布状态一致。

## P1 完成（v0.17）

> **完成日期：2026-08-06**。P1 运营闭环三项全部落地（路线图 §3 P1），
> 告警/对账/强制失败验证均已就绪；P2/P3 仍按路线图状态推进。

- [x] **charge 后监控告警**：
  - 新增 `micro_one_api_billing_ledger_gross_profit_quota{provider_family}` 直方图
    （`platform/metrics/billing.go`，两条 commit 路径均记录 `实扣 quota - 上游成本`），
    承载毛利异常告警；新增单测 `TestCommitQuota_EmitsGrossProfitMetric`。
  - `deploy/prometheus/alerts/alerts.yml` 新增三条 charge 规则：
    `CacheCreationChargeUnpricedTraffic`（未定价桶持续产生流量）、
    `CacheCreationChargeSignalLost`（charge 信号消失）、
    `NegativeGrossMargin`（总毛利/中位毛利为负）。
  - Grafana billing dashboard 新增「Cache-Creation Shadow Cost (rate by mode)」
    「Unpriced cache-creation traffic (charge)」「Gross Profit per request (P50)」面板。
  - 文档化 SQL 查询与 routing-ops / 成本视图验证步骤：
    [docs/runbooks/cache-creation-charge-monitoring.md](./runbooks/cache-creation-charge-monitoring.md)。
- [x] **对账周期自动化**：
  - `scripts/reconcile/reconcile.sh` 一条命令完成周期对账：触发 billing 全量对账
    （`POST /v1/reconciliation`）+ DB 侧检查；无差异 exit 0，有差异 exit 1。
  - `scripts/reconcile/checks.go` 覆盖 ledger dedupe key、cache-creation
    counted-but-unbilled、毛利、缓存命中率口径、供应商账单 CSV 对比（阈值可配）。
  - 用法与阈值说明见 [scripts/reconcile/README.md](../scripts/reconcile/README.md)。
- [x] **发布后强制失败验证（§9.2 补完）**：
  - runbook 手工清单 + 等价 SQL：
    [docs/runbooks/post-release-forced-failure-verification.md](./runbooks/post-release-forced-failure-verification.md)。
  - `scripts/verify-forced-failure.sh` 自动执行两个场景（禁渠道→订阅服务、
    禁订阅账号→渠道服务），断言 metrics 回退增长、routing-ops 回退率、
    账本来源归属与单次计费（`scripts/verify/forced_failure_checks.go`）。
- [x] **docs 索引与路线图状态**：`docs/README.md` runbook 表新增两篇文档；
      `docs/design/v0.17-roadmap.md` 状态头与 §0 总览标注 P0/P1 完成。

## P3 推进（v0.17）— 已完成 ✅（2026-08-10）

> **更新日期：2026-08-10**。P3.1 Linux/amd64 三版本基线复测、P3.2 jsonx 最终决策
> 均已完成；执行报告、BASELINE 回填、决策文档固化全部落地，随下一版本合入。

- [x] **P3.1 可复现性能基线（Linux/amd64 已完成）**：
  - [x] 修复 k6 脚本五处测量缺陷 + 确定性 mock upstream（`fac2d81`，此前完成）。
  - [x] `k6-baseline.js` 新增 `SMOKE=1` 模式（6m+ → ~35s，默认行为不变），arm64
        smoke 通过（42 req/s、0% 失败、0 dropped，归档于
        `scripts/benchmark/results/summary-9abff45-smoke-20260807-154820.json`）。
  - [x] 修复 `make benchmark-baseline` summary 未落盘 bug：`RESULTS_FILE=` 环境变量
        k6 不读取，改 k6 原生 `--summary-export`（Makefile）。
  - [x] **Linux/amd64 三版本对比 ×3 次**（Phase 0 `397e36c` 历史数据参考 /
        v0.16.0 `a8e14db` / develop `ff518b1` 各 3 次全量），执行报告见
        [docs/runbooks/performance-baseline-p31.md](./runbooks/performance-baseline-p31.md)
        与 [scripts/benchmark/results/p31-amd64/P31-EXECUTION-REPORT.md](../scripts/benchmark/results/p31-amd64/P31-EXECUTION-REPORT.md)；
        `docs/design/BASELINE.md` 已回填。结论：v0.16.0 → develop **无性能回归**
        （chat P95 116.68→116.34 ms，差异 ±1% 噪声范围，0% 错误率）。
- [x] **P3.2 jsonx Marshal/Encoder 性能决策（Linux/amd64 复核已完成）**：
  - [x] 新增代表性负载 benchmark（`pkg/jsonx/bench_representative_test.go` 外部测试包：
        大 Responses 响应、Anthropic 流式 delta、admin/billing map+slice、NewEncoder；
        `internal/apicompat/bench_test.go`：四个热路径转换整体吞吐）。
  - [x] arm64 微基准 + CPU profile 完成，初步结论：**保留 jsonx 单一封装层，不将
        Marshal 单独回退 std**（Unmarshal 快 2.1–3.8x；Marshal 差距随负载收敛到
        ~5%；小结构绝对差 <175ns，请求级影响 <0.01%；sonic neon 汇编路径确认生效）。
        分析见 [docs/design/p32-jsonx-performance-decision.md](./design/p32-jsonx-performance-decision.md)。
  - [x] **Linux/amd64 复测**（代表性负载 count=5 + CPU profile + NewEncoder 使用点
        盘点，2026-08-10 完成）：**结论反转——sonic 在 amd64 上 Marshal 与 Unmarshal
        均全面优于 std**（Unmarshal 大响应 4.7x、小结构 3.5x；Marshal 大响应 3.0x、
        Anthropic delta 2.6x、map+slice 2.3x、小结构 1.3x；NewEncoder 持平 1.02x）。
        最终决策：**保留 `pkg/jsonx` 单一封装层，不回退任何方向到 `encoding/json`**，
        已固化进决策文档（§3.0）。归档于 `scripts/benchmark/results/p32-amd64/`。
