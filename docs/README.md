# 文档索引

本目录按职能分类组织，方便快速定位。新增文档时请放入对应子目录。

```
docs/
├── README.md            ← 本索引
├── TODO.md              ← 当前计划入口与历史完成记录
├── deployment.md        ← 部署运维文档（最高频查阅，保留在根目录）
├── community-promotion-blog.md  ← 社区宣传博客
├── logo-design.md       ← Logo 设计说明
├── assets/              ← 图片资源（logo、社区配图和界面截图）
├── releases/            ← 版本发布公告
├── runbooks/            ← 运维操作手册（SOP）
├── design/              ← 架构设计、技术方案、复盘与路线图
└── migration/           ← Kratos 大仓 / grpc-gateway / log / buf / v3 升级方案
```

## 快速入口

| 我想... | 看这里 |
|---------|--------|
| 个人单机，创建首个渠道和 Token | [quickstart-lite.md](./quickstart-lite.md) |
| 部署 / 升级服务 | [deployment.md](./deployment.md) |
| 查看未实现、待验收与未立项清单 | [当前路线图](./design/next-stage-plan-2026-11-08.md) · [项目 TODO](./TODO.md) |
| 查看最新版本及生产验收要求 | [v0.49.3](./releases/release-v0.49.3.md) · [Passkey 验收记录](./runbooks/c1-passkey-acceptance-2026-11-12.md) |
| 接入原生 Gemini 文本/函数调用及核对部署状态 | [B2 契约](./design/b2-native-gemini-contract-2026-10-30.md) · [B2 验收](./runbooks/b2-native-gemini-acceptance-2026-10-30.md) |
| 查看告警修复、生产容量基线与 executor 同窗复核 | [runbooks/post-v0.36.0-acceptance-2026-10-18.md](./runbooks/post-v0.36.0-acceptance-2026-10-18.md) |
| 查看原生镜像提速与真实 Log RPC/SQL 容量边界 | [构建与 SQL 链路验收](./runbooks/build-timing-sql-acceptance-2026-10-18.md) |
| 查看计时 SQL 分组写入优化与三库复验 | [容量定位与改进](./runbooks/request-timing-capacity-improvement-2026-10-18.md) |
| English introduction and first Relay request | [README.en.md](../README.en.md) · [Lite Quickstart](./quickstart-lite.en.md) |
| 查看 10 月 16 日发布、定价原子保存和条件验收结果 | [runbooks/plan-execution-2026-10-16.md](./runbooks/plan-execution-2026-10-16.md) |
| 复核 DeepSeek 已结束日窗的官方费用与手工调用 | [runbooks/deepseek-closed-day-2026-10-16.md](./runbooks/deepseek-closed-day-2026-10-16.md) |
| 复核 executor 有限灰度与第二批条件结论 | [观察手册](./design/v0.23-executor-observation.md) · [第二批记录](./runbooks/executor-second-batch-acceptance-2026-10-07.md) |
| 查看分时闲时付费结果及独立人民币费用证据 | [runbooks/n1-off-peak-paid-2026-11-08.md](./runbooks/n1-off-peak-paid-2026-11-08.md) |
| 查看 N2 异机备份、生产归档隔离恢复与日调度观察 | [runbooks/n2-offsite-recovery-2026-11-09.md](./runbooks/n2-offsite-recovery-2026-11-09.md) |
| 查看 N1 当前价格、兜底边界及七天账本核账 | [runbooks/n1-pricing-readonly-2026-11-08.md](./runbooks/n1-pricing-readonly-2026-11-08.md) |
| 查看 N1 兜底治理、档位/长上下文及最终实扣证据 | [runbooks/n1-pricing-closure-2026-11-14.md](./runbooks/n1-pricing-closure-2026-11-14.md) |
| 查看 Playground 安全 Markdown、字体与关键分支验收 | [D7 本地验收记录](./runbooks/d7-experience-acceptance-2026-10-07.md) |
| 排查控制台周期性闪刷和数据等待 | [权限轮询诊断与本地修复](./runbooks/console-authorization-refresh-2026-10-07.md) |
| 查看产品界面预览 | [根 README 界面预览](../README.md#界面预览) |
| 查看某版本发布内容 | [releases/](./releases/) |
| 排查订阅系统生产故障 | [runbooks/subscription-production-runbook.md](./runbooks/subscription-production-runbook.md) |
| charge 后监控告警与 SQL 口径 | [runbooks/cache-creation-charge-monitoring.md](./runbooks/cache-creation-charge-monitoring.md) |
| 发布后强制失败验证（§9.2） | [runbooks/post-release-forced-failure-verification.md](./runbooks/post-release-forced-failure-verification.md) |
| 确认关键测试能发现故意制造的回归 | [runbooks/test-health-self-check.md](./runbooks/test-health-self-check.md) |
| 理解当前架构、服务边界与设计取舍 | [当前架构设计](./design/current-architecture.md) |
| 了解大模型如何计费 | [design/llm-billing-explained.md](./design/llm-billing-explained.md) |
| 理解路由分组、价格倍率与订阅额度策略 | [design/group-concepts-and-implementation.md](./design/group-concepts-and-implementation.md) |
| 清点分组数据、检查模型与来源授权 | [design/group-audit-and-routing-authorization.md](./design/group-audit-and-routing-authorization.md) |
| 了解订阅系统历史交付 | [design/subscription-follow-up-roadmap.md](./design/subscription-follow-up-roadmap.md) |
| 查看 IAM 权限管理设计与正式交接 | [实施记录](./design/rbac-permission-management-implementation-plan.md) · [D1 生产交接](./design/rbac/d-iam-production-deployment.md) |
| 查看 Kratos 大仓 / buf / v3 升级迁移方案 | [migration/](./migration/) |

> **路线图入口治理**：「当前执行路线图」只有一个事实源——本表明确指向且头部标注「当前执行入口」的计划。未定发布版本时使用 `design/next-stage-plan-YYYY-MM-DD.md`，已定版本时使用 `design/vX.Y-roadmap.md`。新阶段立项时：新建计划 → 旧路线图标为「已归档」并指回新入口 → 同步本表、`design/` 表格与 [TODO.md](./TODO.md) 顶部。三处不一致即视为文档漂移。

**最新发布** v0.49.3 修复 React Router 与 Windows 开发工具依赖的安全问题。 [v0.49.3 发布说明](./releases/release-v0.49.3.md)

**生产记录** 12 月 1 日已应用 Identity 153 并切换 v0.49.2 的 Identity、Relay 与 Web。 [v0.49.2 部署验证](./releases/release-v0.49.2.md#验证)

v0.48.0 的语音公网握手和令牌页资源已核对，真实语音账本、Log ACK 与 Kimi 授权待验。 [v0.48.0 发布说明](./releases/release-v0.48.0.md#验证)

## 当前工作状态（2026-12-01 核对，生产证据日期见各项记录）

| 状态 / 优先级 | 当前范围 |
| --- | --- |
| ⚠️ 已实现，待验收 / P1 | C1 Passkey 桌面注册已获生产审计确认，首次桌面登录受阻，v0.49.2 修复已上线，待新注册凭据的桌面及移动端真机复验。C2 生产尚无 Rerank 模型及价目。v0.46.3 待真实业务验收，A1 Turnstile 待启用条件。 |
| ⚠️ 已实现，待验收 / P2 | 上游 usage 原窗口跨三个版本，待新的完整 48 小时证据、性能与收件验收。Executor 复核缺同窗对照，七天未起算。微信 Native、原生 Gemini、订阅账号和供应商账单取证见路线图的外部条件。 |
| ⚠️ 已实现，待验收 / P2 | Realtime VAD、独立转写和 TTS 已部署，真实音频及账本待验。运营探针留证待核对生产 ACK。Kimi 设备码绑定待注册客户端及真实授权。 |
| ❌ 未实现 / P3（范围外） | PostgreSQL/SQLite 后台备份、Redis Cluster/副本、在线备份、生产覆盖恢复及 PITR。 |
| ⏸️ 未立项 / P2–P3 候选 | 建议先评估 P2 候选 C3/C4 原生上游和订阅平台。P3 候选 C5–C9 涵盖排队、持续返佣、图片编辑与异步任务、视频/音乐和插件计价。立项时确认优先级与排期。[候选范围](./design/next-stage-plan-2026-10-26.md) |

N1 跨时段计价、N2 异机恢复演练、N3 MFA 和 N4 公告与本人模型已有验收记录。维护者于 11 月 20 日停用生产异地备份。实时语音单轮已有生产账本证据，短期固定组 Key 可在令牌列表查看限制。 [N1 跨时段证据](./runbooks/n1-pricing-closure-2026-11-14.md) · [当前路线图](./design/next-stage-plan-2026-11-08.md) · [短期 Key](./runbooks/routing-groups-runbook.md#56-签发短期固定组-key)

**以下为前阶段历史记录**，其中“待验证/已开启/当前”等表述仅对应各条登记时间。最新状态见上方发布记录与当前工作状态。

**历史实施（2026-10-21）**：N1 最大输入/恢复与 SQL 语句预算、N2 供应商核验只读详情已完成验收并于 2026-10-20 [部署生产](./runbooks/p1-production-deployment-2026-10-20.md)。v0.36.3 完整 Release、分支 CI 与安全检查全部通过；当时 N3/N4 已完成生产只读条件核对，等待真实来源/账期与已审候选/reviewer/预算。见 [归档计划](./design/next-stage-plan-2026-10-20.md)、[实施记录](./runbooks/p1-memory-vendor-evidence-2026-10-20.md)和 [发布及剩余材料记录](./runbooks/post-v0.36.3-followups-2026-10-21.md)。

**N3 后续授权与实测（2026-10-21）**：选定 DeepSeek 渠道 11、两天核验周期，来源和当前 Key 掩码已确认，10/19–20 官方/本地无推理；两次授权短调用成功，18 token 合计费率估价 0.000048 CNY，与官方当前日 CSV 精确相符。10/21–22 窗口结束后再核对完整报告、内部测试与 owner 覆盖；见 [执行与证据](./runbooks/deepseek-channel11-two-day-2026-10-21.md)。

**独立生产验收（2026-10-20）**：原固定 48h 窗口结论 FAIL，自动任务 PAUSED；截止后新 Jaeger、TTL 与生产 WS 仍按独立证据办理，不因新研发计划重开或追认原窗口。见 [最终记录](./runbooks/post-v0.36.0-acceptance-2026-10-18.md)。

**上一阶段实施（2026-10-18）**：导出告警标签修复、规则测试和生产 request-timing 组追加/热加载完成，双语 README/Quickstart 已交付；后续 WS/Lite、构建与 SQL 改进已纳入 v0.36.1/v0.36.2。历史失败及验收边界保留在 [归档计划](./design/next-stage-plan-2026-10-18.md)与 [执行记录](./runbooks/post-v0.36.0-acceptance-2026-10-18.md)。

**SQL 隔离容量改进（2026-10-19）**：三库真实 Log RPC/SQL 的 64 并发四组长测、十轮 race 与适用 CI/E2E 通过，448,532 条摘要完整落库；139 号迁移补充快照索引，固定缓冲吸收短时存储停顿。见 [改进记录](./runbooks/request-timing-capacity-improvement-2026-10-18.md)。已纳入 v0.36.2，不替代生产容量或最大输入内存验收。

**上一阶段实施（2026-10-16）**：审查修复、定价原子保存及撤权草稿保护已发布上线；协议矩阵、现存误暂停核对及实库验收完成。已补齐 [DeepSeek 手工日窗合计核验](./runbooks/deepseek-closed-day-2026-10-16.md)，其他独立证据条件保留；见 [归档计划](./design/next-stage-plan-2026-10-16.md)和 [记录](./runbooks/plan-execution-2026-10-16.md)。

**上一阶段实施（2026-10-12）**：生产退款对账 partial 已修复并部署 Billing，三库及前端门禁通过，600 对长流/24 项故障复验 PASS；N5 缺同时段可比对照和确认起点。历史结果见 [实施记录](./runbooks/next-stage-acceptance-2026-10-12.md)，生产事实仍以 [观察手册](./design/v0.23-executor-observation.md)为准，本轮没有重新核验其运行状态。

**以下为 2026-10-07 的历史过程**；未提交/未发版/待部署表述仅对应当轮时点，当前状态以上方及发布记录为准。

**当前第二批状态（2026-10-07）**：第一批已上线发版，v0.34.6 CI 的固定契约/十三项快速门禁已实际成功，自然小时对账恢复已复核。E1 与 E2 条件评估完成，结论 **INSUFFICIENT**，正式七天起点和可比自然 cohort 仍不成立；只读取证工具及隔离长流方案已交付，线上同步运维资料，保留有限灰度与 legacy。见 [第二批记录](./runbooks/executor-second-batch-acceptance-2026-10-07.md)，运行事实仍以 [观察手册](./design/v0.23-executor-observation.md) 为唯一来源。下方规划/第一批记录保留当轮历史边界。

本轮核对（2026-10-07）：`develop@a37b39bf` 与 main 的 CI/安全流水线、v0.34.4 Release 已通过，开放 Code Scanning 告警为零。生产交接现状来自 [2026-10-05 记录](./design/rbac/d-iam-production-deployment.md)，本轮未重验生产。新计划按 S1 只读运行基线 → S2 关键链路覆盖 → S3 IAM 专项持续门禁推进；E1 核对 10 月 1 日重新开启的两枚 Token executor 灰度及有效七天起点，运行事实仍由 [观察手册](./design/v0.23-executor-observation.md) 管理。

**D7 三项本地交付（2026-10-07）**：已按确认顺序完成安全 Markdown、系统字体优化、关键分支覆盖率与交互时序，含重复提交修复；工作区尚未提交、推送、发版或部署。见 [D7 记录](./runbooks/d7-experience-acceptance-2026-10-07.md)。

历史可靠性阶段：R1–R4、O1–O4、O5 正确性及 Q1–Q3 既定实施/隔离验收已完成。O5 代表性流量复采与缓存优化延续 2026-09-28 的暂缓决定；真实 OAuth/多副本、支付平台重发、供应商侧取消、D2–D6 及 D7 剩余扩展按 [当时计划（已归档）](./design/next-stage-plan-2026-10-08.md) 条件恢复，原证据保留在 [历史阶段清单](./design/next-stage-todo-2026-09-26.md)。

第一批实施（2026-10-07）：S1 只读基线、S2 关键链路与 S3 门禁接线/本地验收完成，见 [验收记录](./runbooks/iam-first-batch-acceptance-2026-10-07.md)。生产定时对账断点已复现并本地修复，尚待发布部署；executor 对照条件未满足。上段未重验生产仅指规划整理时点。

第一批复审：[五项问题/差异已修复](./design/iam-first-batch-review-2026-10-07.md)，当前十项完整真实 IAM 浏览器及十二项快速门禁通过；验收文件与 SQL 证据范围已纠正，生产状态未改动。

上线更新（2026-10-07）：已更新 Billing 为 v0.34.5，启动轮 #365 completed/0 差异；[生产证据](./runbooks/evidence/patch-v0.34.5-production-2026-10-07.json)保留备份、回滚及 IAM/环境/实例一致性。此前“待部署/生产未改动”为实施和复审时点的历史记录。

---

## 目录详解

### releases/ — 版本发布公告

每个 tag 对应一份 `release-vX.Y.Z.md`，CI 在打 tag 时会校验并自动发布到 GitHub Release。

- [v0.2.1](./releases/release-v0.2.1.md) · [v0.2.2](./releases/release-v0.2.2.md) · [v0.2.3](./releases/release-v0.2.3.md) · [v0.2.4](./releases/release-v0.2.4.md) · [v0.2.5](./releases/release-v0.2.5.md) · [v0.2.6](./releases/release-v0.2.6.md) · [v0.2.7](./releases/release-v0.2.7.md) · [v0.2.8](./releases/release-v0.2.8.md) · [v0.2.9](./releases/release-v0.2.9.md)
- [v0.3.0](./releases/release-v0.3.0.md) · [v0.3.1](./releases/release-v0.3.1.md)
- [v0.4.0](./releases/release-v0.4.0.md) · [v0.4.0 / v0.5.0 联合公告](./releases/release-v0.4.0-v0.5.0.md) · [v0.5.0](./releases/release-v0.5.0.md)
- [v0.6.0](./releases/release-v0.6.0.md) · [v0.6.1](./releases/release-v0.6.1.md)
- [v0.7.0](./releases/release-v0.7.0.md) · [v0.7.1](./releases/release-v0.7.1.md) · [v0.7.2](./releases/release-v0.7.2.md) · [v0.8.0](./releases/release-v0.8.0.md)
- [v0.9.0](./releases/release-v0.9.0.md) · [v0.9.1](./releases/release-v0.9.1.md) · [v0.9.2](./releases/release-v0.9.2.md) · [v0.9.3](./releases/release-v0.9.3.md)
- [v0.10.0](./releases/release-v0.10.0.md) · [v0.10.1](./releases/release-v0.10.1.md) · [v0.10.2](./releases/release-v0.10.2.md)
- [v0.11.0](./releases/release-v0.11.0.md) · [v0.12.0](./releases/release-v0.12.0.md) · [v0.13.0](./releases/release-v0.13.0.md) · [v0.13.1](./releases/release-v0.13.1.md) · [v0.13.2](./releases/release-v0.13.2.md) · [v0.13.3](./releases/release-v0.13.3.md)
- [v0.14.0](./releases/release-v0.14.0.md) · [v0.15.0](./releases/release-v0.15.0.md) · [v0.15.1](./releases/release-v0.15.1.md) · [v0.15.2](./releases/release-v0.15.2.md) · [v0.15.3](./releases/release-v0.15.3.md) · [v0.16.0](./releases/release-v0.16.0.md)
- [v0.17.0](./releases/release-v0.17.0.md) · [v0.17.1](./releases/release-v0.17.1.md)
- [v0.18.0](./releases/release-v0.18.0.md) · [v0.18.1](./releases/release-v0.18.1.md) · [v0.18.2](./releases/release-v0.18.2.md) · [v0.18.3](./releases/release-v0.18.3.md) · [v0.18.4](./releases/release-v0.18.4.md)
- [v0.19.0](./releases/release-v0.19.0.md) · [v0.19.1](./releases/release-v0.19.1.md)
- [v0.20.0](./releases/release-v0.20.0.md) · [v0.20.1](./releases/release-v0.20.1.md) · [v0.20.2](./releases/release-v0.20.2.md) · [v0.20.3](./releases/release-v0.20.3.md) · [v0.20.4](./releases/release-v0.20.4.md) · [v0.20.5](./releases/release-v0.20.5.md)
- [v0.21.0](./releases/release-v0.21.0.md) · [v0.22.0](./releases/release-v0.22.0.md)
- [v0.23.0](./releases/release-v0.23.0.md) · [v0.23.1](./releases/release-v0.23.1.md) · [v0.23.2](./releases/release-v0.23.2.md) · [v0.23.3](./releases/release-v0.23.3.md)
- [v0.24.0](./releases/release-v0.24.0.md) · [v0.25.0](./releases/release-v0.25.0.md) · [v0.26.0](./releases/release-v0.26.0.md) · [v0.26.1](./releases/release-v0.26.1.md) · [v0.26.2](./releases/release-v0.26.2.md) · [v0.26.3](./releases/release-v0.26.3.md) · [v0.26.4](./releases/release-v0.26.4.md) · [v0.26.5](./releases/release-v0.26.5.md) · [v0.26.6](./releases/release-v0.26.6.md)
- [v0.27.0](./releases/release-v0.27.0.md) · [v0.28.0](./releases/release-v0.28.0.md) · [v0.28.1](./releases/release-v0.28.1.md) · [v0.29.0](./releases/release-v0.29.0.md)
- [v0.30.0](./releases/release-v0.30.0.md) · [v0.30.1](./releases/release-v0.30.1.md) · [v0.31.0](./releases/release-v0.31.0.md) · [v0.31.1](./releases/release-v0.31.1.md)
- [v0.32.0](./releases/release-v0.32.0.md) · [v0.32.1](./releases/release-v0.32.1.md) · [v0.32.2](./releases/release-v0.32.2.md)
- [v0.33.0](./releases/release-v0.33.0.md) · [v0.33.1](./releases/release-v0.33.1.md) · [v0.33.2](./releases/release-v0.33.2.md) · [v0.33.3](./releases/release-v0.33.3.md) · [v0.33.4](./releases/release-v0.33.4.md) · [v0.33.5](./releases/release-v0.33.5.md) · [v0.33.6](./releases/release-v0.33.6.md)
- [v0.34.0](./releases/release-v0.34.0.md) · [v0.34.1](./releases/release-v0.34.1.md) · [v0.34.2](./releases/release-v0.34.2.md) · [v0.34.3](./releases/release-v0.34.3.md) · [v0.34.4](./releases/release-v0.34.4.md) · [v0.34.5 中止候选](./releases/release-v0.34.5.md) · [v0.34.6](./releases/release-v0.34.6.md) · [v0.34.7](./releases/release-v0.34.7.md) · [v0.34.8 中止候选](./releases/release-v0.34.8.md) · [v0.34.9](./releases/release-v0.34.9.md) · [v0.34.10](./releases/release-v0.34.10.md) · [v0.34.11](./releases/release-v0.34.11.md) · [v0.34.12 中止候选](./releases/release-v0.34.12.md) · [v0.34.13 中止候选](./releases/release-v0.34.13.md) · [v0.34.14 中止候选](./releases/release-v0.34.14.md) · [v0.34.15](./releases/release-v0.34.15.md) · [v0.34.16](./releases/release-v0.34.16.md) · [v0.34.17](./releases/release-v0.34.17.md) · [v0.34.18](./releases/release-v0.34.18.md) · [v0.35.0](./releases/release-v0.35.0.md) · [v0.35.1](./releases/release-v0.35.1.md) · [v0.35.2](./releases/release-v0.35.2.md) · [v0.36.0](./releases/release-v0.36.0.md) · [v0.36.1](./releases/release-v0.36.1.md) · [v0.36.2](./releases/release-v0.36.2.md) · [v0.36.3](./releases/release-v0.36.3.md) · [v0.36.4](./releases/release-v0.36.4.md) · [v0.36.5](./releases/release-v0.36.5.md) · [v0.36.6](./releases/release-v0.36.6.md)

- [v0.37.0](./releases/release-v0.37.0.md) · [v0.37.1](./releases/release-v0.37.1.md) · [v0.38.0](./releases/release-v0.38.0.md) · [v0.38.1](./releases/release-v0.38.1.md) · [v0.39.0](./releases/release-v0.39.0.md) · [v0.39.1](./releases/release-v0.39.1.md) · [v0.39.2](./releases/release-v0.39.2.md) · [v0.39.3](./releases/release-v0.39.3.md) · [v0.40.0](./releases/release-v0.40.0.md) · [v0.41.0](./releases/release-v0.41.0.md) · [v0.42.0](./releases/release-v0.42.0.md) · [v0.43.0](./releases/release-v0.43.0.md) · [v0.43.1](./releases/release-v0.43.1.md) · [v0.44.0](./releases/release-v0.44.0.md) · [v0.44.1](./releases/release-v0.44.1.md)
- [v0.45.0](./releases/release-v0.45.0.md) · [v0.45.1](./releases/release-v0.45.1.md) · [v0.45.2](./releases/release-v0.45.2.md) · [v0.45.3](./releases/release-v0.45.3.md) · [v0.45.4](./releases/release-v0.45.4.md) · [v0.45.5](./releases/release-v0.45.5.md)
- [v0.46.0](./releases/release-v0.46.0.md) · [v0.46.1](./releases/release-v0.46.1.md) · [v0.46.2](./releases/release-v0.46.2.md) · [v0.46.3](./releases/release-v0.46.3.md) · [v0.47.0](./releases/release-v0.47.0.md) · [v0.48.0](./releases/release-v0.48.0.md) · [v0.48.1](./releases/release-v0.48.1.md)
- [v0.49.0](./releases/release-v0.49.0.md) · [v0.49.1](./releases/release-v0.49.1.md) · [v0.49.2](./releases/release-v0.49.2.md) · [v0.49.3](./releases/release-v0.49.3.md)（最新）

### runbooks/ — 运维操作手册

面向生产操作的标准流程（SOP），涵盖订阅系统的发布、配置、排障与压测。

| 文档 | 用途 |
|------|------|
| [a1-self-service-acceptance-2026-10-27.md](./runbooks/a1-self-service-acceptance-2026-10-27.md) | A1 注册/邮件验证/密码恢复实现、SMTP 配置、跨实例/三库验收与外部保留项 |
| [b2-native-gemini-acceptance-2026-10-30.md](./runbooks/b2-native-gemini-acceptance-2026-10-30.md) | B2 原生 Gemini 三库资金验收、生产 Relay 部署、回滚及真实来源保留项 |
| [subscription-production-runbook.md](./runbooks/subscription-production-runbook.md) | 订阅系统生产发布、回滚与排障总入口 |
| [post-v0.36.0-acceptance-2026-10-18.md](./runbooks/post-v0.36.0-acceptance-2026-10-18.md) | 告警修复/生产热加载、计时容量基线、executor 同窗及双语入口验收 |
| [plan-execution-2026-10-16.md](./runbooks/plan-execution-2026-10-16.md) | v0.35.1 交付、定价原子保存上线、三库与协议验收及条件保留 |
| [d7-experience-acceptance-2026-10-07.md](./runbooks/d7-experience-acceptance-2026-10-07.md) | 安全 Markdown、字体、资金/权限/取消分支及交互时序的本地验收 |
| [routing-groups-runbook.md](./runbooks/routing-groups-runbook.md) | 路由分组 / 订阅合约 / 结算模式的迁移核对、开关启用、验证与回退 |
| [subscription-account-setup-guide.md](./runbooks/subscription-account-setup-guide.md) | 上游订阅号配置与导入实操 |
| [subscription-account-ops-runbook.md](./runbooks/subscription-account-ops-runbook.md) | 订阅账号治理（阶段 1） |
| [subscription-account-quota-governance-runbook.md](./runbooks/subscription-account-quota-governance-runbook.md) | 订阅账号额度治理 |
| [subscription-oauth-binding-runbook.md](./runbooks/subscription-oauth-binding-runbook.md) | 订阅账号 OAuth 绑定 |
| [subscription-plan-runbook.md](./runbooks/subscription-plan-runbook.md) | 订阅套餐配置与购买发放 |
| [subscription-redis-multi-replica-runbook.md](./runbooks/subscription-redis-multi-replica-runbook.md) | 订阅 Redis 多副本部署 |
| [relay-stress-runbook.md](./runbooks/relay-stress-runbook.md) | Relay 稳定性压测 |
| [cache-creation-charge-monitoring.md](./runbooks/cache-creation-charge-monitoring.md) | cache-creation charge 后监控告警与文档化 SQL 查询 |
| [post-release-forced-failure-verification.md](./runbooks/post-release-forced-failure-verification.md) | 发布后强制失败验证（v0.11.0 §9.2 补完） |

### design/ — 架构设计与技术方案

架构蓝图、专题设计、阶段复盘、后续路线图。设计类文档偏"为什么这么设计"，runbook 偏"怎么操作"。

| 文档 | 主题 |
|------|------|
| [current-architecture.md](./design/current-architecture.md) | 当前拓扑、服务与数据归属、核心请求链路及架构取舍 |
| [ARCHITECTURE_REFACTOR.md](./design/ARCHITECTURE_REFACTOR.md) | 历史架构诊断与重构方案 |
| [v0.11.0-roadmap.md](./design/v0.11.0-roadmap.md) | v0.11 路线图：计费准确性、模型治理与路由运营闭环（已收尾） |
| [v0.16-roadmap.md](./design/v0.16-roadmap.md) | v0.16 路线图：上线收尾、契约加固、运营增强与工程卫生（已收尾） |
| [v0.17-roadmap.md](./design/v0.17-roadmap.md) | v0.17 路线图：工程收尾、运营闭环与按需增强（已收尾） |
| [v0.19-v0.20-execution-record.md](./design/v0.19-v0.20-execution-record.md) | v0.19 → v0.20 执行记录：兼容性契约、迁移治理、CI 分层与发布收口（已归档） |
| [v0.21-roadmap.md](./design/v0.21-roadmap.md) | v0.21 路线图：事件驱动对账、质量门禁补齐与触发式观察（已归档） |
| [v0.22-roadmap.md](./design/v0.22-roadmap.md) | v0.22 路线图：安全配置、契约治理与小范围可靠性修复（已归档） |
| [v0.22-relay-execution-boundary-adr.md](./design/v0.22-relay-execution-boundary-adr.md) | v0.22 Relay executor / adaptor 执行边界 ADR |
| [v0.23-roadmap.md](./design/v0.23-roadmap.md) | v0.23 路线图：上线观察与 Relay executor 首切片（已归档） |
| [v0.23-executor-observation.md](./design/v0.23-executor-observation.md) | executor 新旧路径 7 天生产观察与回滚事实源 |
| [v0.24-web-release-readiness.md](./design/v0.24-web-release-readiness.md) | v0.24 双语 Web、中国法律协议与发布隔离准备清单 |
| [next-stage-plan-2026-11-08.md](./design/next-stage-plan-2026-11-08.md) | 当前执行路线图，按优先级记录待验收、未实现与未立项事项 |
| [next-stage-plan-2026-10-26.md](./design/next-stage-plan-2026-10-26.md) | 已归档：用户自助、安全认证与计价补齐；保留 A/B 工程交付及历史证据 |
| [next-stage-plan-2026-10-20.md](./design/next-stage-plan-2026-10-20.md) | 已归档：计时内存预算与供应商证据可读性；保留 N3/N4 历史证据 |
| [next-stage-plan-2026-10-18.md](./design/next-stage-plan-2026-10-18.md) | 已归档：v0.36.0 运行验收、证据收口与双语入口；保留独立生产结论 |
| [next-stage-plan-2026-10-16.md](./design/next-stage-plan-2026-10-16.md) | 已归档：审查修复交付、定价原子保存与真实证据验收 |
| [next-stage-plan-2026-10-12.md](./design/next-stage-plan-2026-10-12.md) | 已归档：发布与生产收口、当前代码长流复验及 N5 准入 |
| [next-stage-plan-2026-10-08.md](./design/next-stage-plan-2026-10-08.md) | 已归档：用户购买闭环、本地门禁/部署一致性与 executor 长流及七天验收 |
| [next-stage-plan-2026-10-07.md](./design/next-stage-plan-2026-10-07.md) | 已归档：IAM 第一批、executor 条件评估与 D7 交付；后续由 10 月 8 日计划接管 |
| [rbac-permission-management-implementation-plan.md](./design/rbac-permission-management-implementation-plan.md) | RBAC A–D 实施与交接记录，已纳入 v0.34.0；后续补丁见发布说明 |
| [next-stage-plan-2026-09-22.md](./design/next-stage-plan-2026-09-22.md) | 已归档：R/O/Q 可靠性与观测交付；外部证据和条件项由新计划接管 |
| [v0.30-roadmap.md](./design/v0.30-roadmap.md) | 已归档：分组 v2 配置、真实链路验收与稳定性收口 |
| [v0.27-roadmap.md](./design/v0.27-roadmap.md) | 已归档：发布完整性、双灰度闭环与轻量产品化 |
| [web-playground-implementation-plan.md](./design/web-playground-implementation-plan.md) | 已交付首版的原设计：交互、密钥安全、SSE、Relay CORS；历史消息重用已随 v0.33.6 上线 |
| [architecture-review-remediation-report-2026-08-25.md](./design/architecture-review-remediation-report-2026-08-25.md) | 系统架构审查复核、修复方案与执行状态（2026-08-25） |
| [systematic-code-review-remediation-2026-08-25.md](./design/systematic-code-review-remediation-2026-08-25.md) | 系统性代码审查方案复核、优化与修复状态（2026-08-25） |
| [ARCHITECTURE_REFACTOR.md](./design/ARCHITECTURE_REFACTOR.md) | 整体架构重构方案 |
| [BASELINE.md](./design/BASELINE.md) | 性能基线 |
| [hybrid-relay-adaptor-apicompat-plan.md](./design/hybrid-relay-adaptor-apicompat-plan.md) | 混合中转网关技术方案 |
| [subscription-upgrade-plan.md](./design/subscription-upgrade-plan.md) | 订阅系统增强方案 |
| [subscription-priority-deduction-design.md](./design/subscription-priority-deduction-design.md) | 订阅优先扣减模型改造 |
| [subscription-renewal-semantics.md](./design/subscription-renewal-semantics.md) | 订阅续费语义 |
| [subscription-refund-reversal-semantics.md](./design/subscription-refund-reversal-semantics.md) | 订阅退款 / 冲正账务语义 |
| [subscription-usage-api.md](./design/subscription-usage-api.md) | 订阅套餐用量查询接口 |
| [subscription-follow-up-roadmap.md](./design/subscription-follow-up-roadmap.md) | 已归档：订阅系统历史规划与交付记录 |
| [subscription-follow-up-code-review.md](./design/subscription-follow-up-code-review.md) | 订阅系统后续规划 Code Review |
| [subscription-account-quota-follow-up.md](./design/subscription-account-quota-follow-up.md) | 上游账号额度后续工作 |
| [usage-billing-reconciliation-plan.md](./design/usage-billing-reconciliation-plan.md) | 用量统计 / 对账复盘 |
| [token-usage-billing-semantics-remediation-2026-08-31.md](./design/token-usage-billing-semantics-remediation-2026-08-31.md) | Token usage 协议语义、计费规范桶与历史审计修复方案 |
| [quota-removal-follow-up.md](./design/quota-removal-follow-up.md) | Quota 移除后续工作 |
| [sub2api-borrowable-ideas.md](./design/sub2api-borrowable-ideas.md) | sub2api 可借鉴内容清单 |
| [issue-4-sqlite-solution.md](./design/issue-4-sqlite-solution.md) | Issue #4 SQLite/Postgres 轻量化部署 |

### migration/ — 迁移方案

Kratos 大仓结构、grpc-gateway、log-service 降级、buf 工具链迁移、Kratos v3 升级等迁移类文档。

| 文档 | 主题 |
|------|------|
| [kratos-monorepo-migration-implementation-plan.md](./migration/kratos-monorepo-migration-implementation-plan.md) | Kratos 大仓迁移实施方案（落地用） |
| [kratos-monorepo-migration-plan-final.md](./migration/kratos-monorepo-migration-plan-final.md) | Kratos 大仓迁移方案（最终版） |
| [kratos-monorepo-migration-plan-v3-corrected.md](./migration/kratos-monorepo-migration-plan-v3-corrected.md) | Kratos 大仓迁移方案（v3 修正版） |
| [log-service-to-platform-logging.md](./migration/log-service-to-platform-logging.md) | log-service 降级为 platform/logging 组件 |
| [grpc-gateway-migration-todo.md](./migration/grpc-gateway-migration-todo.md) | grpc-gateway 迁移 TODO |
| [buf-migration-and-kratos-v3-upgrade-plan.md](./migration/buf-migration-and-kratos-v3-upgrade-plan.md) | buf 工具链迁移 + Kratos v3 升级综合方案（含两个未知项确认结论） |

发布恢复（2026-10-07）：v0.34.5 候选因 Linux bytecode 工作区检查失败中止；原 tag 保留。修复后正式版本为 v0.34.6，最终 Billing 镜像已更新，对账 #366 completed/0 差异，见 [最终证据](./runbooks/evidence/patch-v0.34.6-production-2026-10-07.json)。
