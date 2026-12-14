# Changelog

All notable changes to `micro-one-api` are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project follows [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.50.1] - 2026-12-14

PATCH 修复结算一致性、会话准入、预扣租约和充值重试。升级应用前依次执行 Billing 迁移 156、157。 [发布记录](docs/releases/release-v0.50.1.md)

### Fixed

- 统一同步与异步结算的载荷校验，恢复已删除 Key 的成功回执，保留永久拒绝的回写记录供核对。
- 会话标识在预扣前校验，预扣失效会取消执行，WebSocket 终态保留独立报告的总量和缓存字段。
- 修正多笔订阅冻结和累计分摊误差，未决充值重试按报价整数分复用幂等键。

### Security

- 升级 `golang.org/x/net` 至 v0.64.0，并将 CI 和 Docker 构建工具链更新至 Go 1.27.5，修复 CVE-2026-97044 和 CVE-2026-97047。

## [0.50.0] - 2026-12-14

MINOR 修复 WebSocket 计费、预扣期限、结算任务互斥和额度回写。新增充值报价版本校验，升级需先执行 Billing 迁移 154 和 155。 [发布记录](docs/releases/release-v0.50.0.md)

### Added

- 普通预扣续租、最终结算后的持久额度回写，以及充值报价接口与版本验证。

### Fixed

- 修复 WebSocket 跨轮次终态归属、无用量失败扣费和用户 RPM 漏计。
- 修复结算与释放竞态、worker 认领覆盖、订阅分摊精度、会话计费和跨窗口迟到事件。
- 修复概览统计口径和渠道初始化探测漏页。
- Web 的 `minimatch` 锁定于 `11.0.10`，干净安装统一使用官方仓库的下载地址并保留完整性哈希。

### Changed

- Redis 适配器移入数据层，移除废弃的账本批写和客户端充值倍率。

## [0.49.3] - 2026-12-01

PATCH 修复 Web 路由依赖和 Windows 开发工具依赖中的安全问题。使用宿主机静态目录的部署可单独更新 Web。 [发布记录](docs/releases/release-v0.49.3.md)

### Fixed

- React Router 从 `8.3.0` 升级到 `8.5.1`，修复服务端渲染拒绝服务、反序列化原型污染和 HTML 刷新跳转属性的跨站脚本问题。
- ESLint 的开发依赖 `cross-spawn` 从 `7.0.6` 升级到 `7.1.2`，修复 Windows 调用批处理文件时的命令注入问题。

## [0.49.2] - 2026-12-01

PATCH 修复可备份 Passkey 登录和 Web 错误提示，并更新 Relay 的 WebSocket 握手指纹。升级前须应用 Identity 迁移 153。 [发布记录](docs/releases/release-v0.49.2.md)

### Fixed

- Identity 持久化注册和成功断言的认证器标志，Web 区分通行密钥验证失败与动态验证码错误。旧版注册的可备份凭据需重新注册。
- Relay 对 Responses WebSocket 连接池的握手指纹使用每个池独立的 HMAC 密钥。

## [0.49.1] - 2026-11-21

PATCH 修复 Billing 已完成扣费却因回读失败而返回失败回执的问题。沿用现有接口和数据库结构。 [发布记录](docs/releases/release-v0.49.1.md)

### Fixed

- 同步首次结算直接返回扣费事务内的实际订阅和钱包分摊。提交失败时返回错误。同一预留重放可恢复已提交的结算结果。预留状态暂不可读，或回执分摊与已结算总额不符时，返回可重试错误。
- 异步结算和队列已满时的同步兜底按实际提交总额上报额度，减少对分摊流水的额外读取。

## [0.49.0] - 2026-11-21

MINOR 扩展兑换码列表及导出的可选查询字段，修复计费与订阅并发、凭据泄露、WebSocket 重发和管理写入授权。沿用现有数据库结构。详见 [发布记录](docs/releases/release-v0.49.0.md)。

### Added

- 兑换码列表按关键字、有效状态、排序字段和方向在服务端筛选，返回分页前总数。CSV 沿用当前筛选，导出全部授权匹配结果。

### Fixed

- Billing 在同一事务内校验券面额、领取记录、库存并入账。历史多次码的剩余份额可由其他用户领取，账单与导出隐藏历史券码。余额重设按请求键判重，旧订阅并发续期逐笔累计，补偿退款校验下游业务结果。
- 支付查单必须通过平台公钥或证书验签，创建订单按整数分格式化金额。修复混合结算回执的负数拆分、对账列表总数及长流水去重键的 MySQL 列宽问题。
- 渠道失效事件只发送 ID 和状态。Identity 在额度模式变更后按原回执处理重放。令牌到期秒即失效，内存模式隐藏完整 Key。
- Responses WebSocket 复用出站防护客户端，仅在首次上游写入之前允许切换来源。会话绑定遵循 Redis 的到期与删除，空闲连接按时回收。
- 公告和备份控制写入复核当时的 IAM 权限，Config 拒绝无效修订号，运营 worker 按每项任务的实际开始时间认领。Web 修复金额舍入、CSV 文本防护、列表页码及 SSE 分隔符跨缓冲区时的大小判断。

### Changed

- Compose E2E 使用独立项目与测试配置。发布流水线校验版本标签、显式检出对应标签并预检发布说明，Docker 构建上下文排除本地凭据和运行产物。
- `golang.org/x/crypto` 更新至 `v0.59.0`，移除对应 Trivy 豁免，保留现有 Go 版本。

## [0.48.1] - 2026-11-21

PATCH 修复公告保存成功却因已过期而不可见的问题。无新增数据库迁移。详见 [发布记录](docs/releases/release-v0.48.1.md)。

### Fixed

- Admin 拒绝发布已过期的公告，管理页保留表单并提示延后或清空下架时间。
- 修复留空发布时间的旧草稿无法保存发布，以及浏览器时钟偏差误拦有效发布的问题。

## [0.48.0] - 2026-11-20

MINOR 新增实时语音扩展、Kimi 设备码绑定和运营探针 usage 留证，并补齐令牌页的限制展示。无新增数据库迁移。详见 [发布记录](docs/releases/release-v0.48.0.md)。

### Added

- Realtime 支持 Relay VAD 和独立输入转写。TTS WebSocket 接收多帧文本，按实际计费字符结算。
- 管理台支持通过已注册的 Kimi 设备码客户端绑定订阅账号。
- 逐轮记录 Realtime 终态，将健康探针、canary 与内部测试纳入独立用量留证。

### Fixed

- 令牌列表显示到期时间、剩余和已用 Token 额度及模型白名单，并区分过期、耗尽与禁用。
- 实时语音拒绝无法关联的用量终态，并在下游断线后短时等待上游终态。

## [0.47.0] - 2026-11-20

MINOR 新增短期固定组 API Key，修复 MySQL 订阅窗口对账、上游 usage 留证、Relay 5xx 告警及长邮件投递。无新增数据库迁移。详见 [发布记录](docs/releases/release-v0.47.0.md)。

### Added

- 固定路由组支持签发短期 API Key，可设置到期时间、有限 Token 配额和模型白名单。新入口沿用本人会话与二次验证，限制随 Key 一次写入。

### Fixed

- MySQL 冻结订阅费用对账按实际列排序规则生成 JOIN，新装库与升级库均使用冻结明细主键查找。
- Relay 的独立 Chat usage 留证校验并合并指定来源的等价字段，覆盖 JSON/SSE 和缓存分桶，保留原始报文与财务结算规则。
- Prometheus 与 Grafana 按方法、路由和实例计算 Relay 5xx 比例。Notify 对长告警邮件正文使用折行的 MIME Base64 编码。

## [0.46.3] - 2026-11-19

PATCH 修复订阅与用量结算、语音网关、管理台和后台任务。无新增数据库迁移。详见 [发布记录](docs/releases/release-v0.46.3.md)。

### Fixed

- 分页统一在放宽整数位宽后计算偏移。内存模式的用户、令牌、配置、日志等列表按稳定顺序分页，删除令牌或配置后新增记录使用新 ID。渠道健康更新返回独立副本，调用方修改返回值时不会改写存储。
- 管理台二次验证后的写入重试保留原请求正文。单项路由组倍率修改在事务中读取并更新最新倍率表。操作审计在同一数据库快照读取总数和分页数据，并在查询窗口到达上限时提示缩小筛选。
- 订阅到期与续期按事务内的当前状态执行。订阅窗口对账读取冻结的实际扣费，跨策略的历史窗口在证据不足时标记为部分可核对。异步结算 worker 停机时取消恢复查询。
- 通知 worker 每轮回收过期的处理记录，并在发送前逐条认领。Redis Streams 消费者组丢失后自动重建，并清理已过期的新 Relay 临时组。上游健康探针拒绝无效模型列表。
- WebSocket 停机跟踪覆盖握手后等待首帧的连接。StepAudio 流式识别只按完整终态帧结算，并记录预留和请求尝试标识。
- 异步日志批次持有自己的记录副本，避免后台写入与请求响应共享可变状态。存量库迁移基线登记在一个事务中完成，发布脚本在失败退出时也清理临时镜像包。

## [0.46.2] - 2026-11-19

PATCH 修复实时语音上游的 WebSocket 双向连接。详见 [发布记录](docs/releases/release-v0.46.2.md)。

### Fixed

- Realtime 使用保留双向读写能力的上游客户端，维持现有连接超时、地址限制和结算规则。

## [0.46.1] - 2026-11-19

PATCH 修复管理台创建固定路由组 Key 时丢失安全验证原因的问题。详见 [发布记录](docs/releases/release-v0.46.1.md)。

### Fixed

- 分组接口保留 Identity 返回的安全验证原因，使管理台能弹出验证框并在验证成功后重试创建。

## [0.46.0] - 2026-11-19

MINOR 增加语音合成、流式语音识别和实时语音对话，并按对应接口的实际用量结算。详见 [发布记录](docs/releases/release-v0.46.0.md)。

### Added

- 语音合成按字符、流式识别按 PCM 音频时长计费，预扣时冻结单价、汇率和分组倍率。
- 实时语音支持 WebSocket 单轮对话，每轮重新校验路由资格并按终态 token 用量结算。
- 语音对话支持 Chat Completions 原生音频输入数组。

## [0.45.5] - 2026-11-18

PATCH 修复管理台用户分组授权写入缺少 IAM 版本的问题。详见 [发布记录](docs/releases/release-v0.45.5.md)。

### Fixed

- 用户分组管理通过目标用户的回读结果提交路由访问、用户和授权策略版本。

## [0.45.4] - 2026-11-18

PATCH 修复 Relay Gateway 指定渠道代理入口的路由授权，详见 [发布记录](docs/releases/release-v0.45.4.md)。

### Fixed

- 指定渠道代理在读取渠道凭据和预留额度前校验 API Key 模型权限、路由组和目标渠道映射，仅转发可按模型授权的 POST 推理请求。

## [0.45.3] - 2026-11-18

PATCH 修复管理后台连续操作复用旧资源版本以及写入版本取错资源的问题。仅更新 Web 前端，沿用现有 API 和数据库契约。详见 [发布记录](docs/releases/release-v0.45.3.md)。

### Fixed

- 管理渠道的测试、余额刷新、启停、编辑和删除共用列表刷新流程。前一次写入结束后，列表回读期间暂停后续行操作。渠道及其它管理资源遇到 409 时刷新对应列表和详情，由操作者确认后再次提交。
- 管理写入按请求路径选取属主版本。用户启停携带用户及授权策略版本，订阅账号创建使用上游账号标识但不推断版本，用户订阅使用权益版本，模型别名和映射使用模型版本。编辑草稿保留打开时的版本，路由组覆盖在确认本次保存推进版本后可继续保存其它行。

## [0.45.2] - 2026-11-18

PATCH：修复管理侧手动分配订阅报「版本值无效，请重新加载数据」、请求无法发出的缺陷——订阅合同内嵌策略的哈希版本被误当作 CAS 版本。订阅写操作改为只读取 `entitlement_revision`，分配接口不再注入 CAS；其它端点校验不变，无 Go 服务、API 契约或数据库迁移改动。详见 [发布记录](docs/releases/release-v0.45.2.md)。

### Fixed

- 订阅分配不再从缓存推断 CAS；撤销、延期和重置配额仅从订阅行读取权益版本，忽略 ID 碰撞的嵌套合同策略。补齐 IAM 写入拦截器页面回归，排障见[订阅生产 Runbook](docs/runbooks/subscription-production-runbook.md#611-管理订阅报版本值无效或缺少写入版本)。

## [0.45.1] - 2026-11-17

PATCH：修复管理侧订阅操作的前端缺陷——连续管理写复用陈旧 policy CAS 版本导致 409 冲突，订阅分配需手工计算到期时间、套餐编辑器盲选额度策略。订阅额度策略归位「用户与产品」，隐藏已失效的平台字段。仅 Web 前端变更，无 Go 服务、API 契约或数据库迁移改动。详见 [发布记录](docs/releases/release-v0.45.1.md)。

### Fixed

- 管理写成功与 409 冲突后重新校验授权快照，不再复用陈旧 policy 版本；重校验不中止在途请求。
- 分配订阅按额度策略期限自动填充到期时间；套餐编辑器按名称选择策略并显示额度上限，保留可见列表之外的既有绑定。
- 订阅额度策略从「资源与路由」移到「用户与产品」，隐藏不参与计费/配额/路由决策的 platform 选择器。

## [0.45.0] - 2026-11-17

MINOR：新增独立上游 usage 留证、可靠 outbox、受限 Log 查询与异常告警；观察不改变收费。新增 Log 152，先迁移/消费者后 producer，新开关默认关闭。详见 [发布记录](docs/releases/release-v0.45.0.md)。

### Added

- 原始 usage 事件、按来源灰度、HTTP/WS/gRPC 留证、严格幂等与重启恢复，专用 Log 表与摘要/详情查询。
- 首次事件、缺指标、多实例及队列告警，部署目录权限预检，三库迁移与回归。

### Fixed

- 观察范围继承、WS 身份和终态、详情权限、游标、清理、UTF-8 容量、坏行隔离与 PostgreSQL 整数标志兼容。


## [0.44.1] - 2026-11-16

v0.44.1 是 **PATCH 修复版本**：补齐结算恢复的服务身份授权，修正迁移 151 的旧路由回填/重放与并发建模边界，并修复跨 owner 操作审计的漏读、共享库重复计数和用户名超时。新增内部 RPC 仅补全已有审计读取链路，无新增用户功能、迁移编号或前端变更；已经登记 151 的环境不重跑迁移。详见 [release-v0.44.1.md](docs/releases/release-v0.44.1.md)。

### Fixed

- **结算恢复服务身份契约（code review 2026-11-15 P1）**：billing `ListRequestAttempts` 的 registry policy 授予 `relay` system capability。此前 relay 的 commit 补偿恢复在真实 gRPC 拦截器上被 `PermissionDenied` 拒绝，已扣款请求只能退回保守 `commit_error` 路径；现 relay 专用身份可沿 transport → biz → data 链读取权威结算状态（含 `actual_cost`），恢复路径完整生效。v0.44.0 的「仅部署 relay-gateway」升级说明已更正为 relay 与 billing 需同 commit（或含本修复的 commit）一起部署。
- **迁移 151 回填复活已删路由（code review P2）**：三方言的 mapping 回填均按父资源当前清单校验旧投影——渠道 ability 的模型须仍在该渠道 `models` CSV，订阅 ability 的模型须仍在账号 `models` CSV、且 group 须仍在账号 `group` CSV；三方言只归一 CSV token 边界空白，保留合法内部空格；SQLite 逐 token 拆分后按字面比较，`_`、`%` 不再被当作通配符；分组保持大小写语义。切换窗口内删除的模型/分组不再被旧投影插回；手工 mapping 不受影响，运行时仍不强制 mapping ⊆ 父资源 `Models`。
- **迁移 151 MySQL 重放安全（code review P2）**：MySQL 上所有读取两张旧表的回填段（catalog 两段 + mapping 两段）增加 `information_schema` + `PREPARE` 源表存在性守卫。DROP 已提交但版本登记失败的运行可安全重放（守卫段变为 no-op），不再卡在 `abilities doesn't exist`；PostgreSQL/SQLite DDL 随 runner 事务回滚，天然可重放。
- **订阅账号并发创建模型 25P02（code review P2）**：`ensureModelRegistryRowTx` 由「捕获唯一键冲突后在同一事务重查」改为「`OnConflict DoNothing` 插入 + 读取获胜行」；并发创建同一新模型的两个事务均成功复用同一 registry 行，PostgreSQL 不再整笔回滚，MySQL REPEATABLE READ 下冲突路径改用加锁读避免首读快照 miss；以返回的非零模型 ID 判断插入结果，避免生产默认 `clientFoundRows=true` 把冲突 no-op 误判为新插入并返回 ID 0。
- **操作审计台漏读其它 owner 数据库（code review P2）**：channel/billing/config/log/monitor/notify 新增受 registry 保护的只读 `ListWriteAudits` RPC（仅 admin system identity，usecase 内二次校验 capability，调用前剥离 operator 凭证），admin 侧聚合本地与各 owner 的 `resource_write_audits`，按实际审计库身份去重并统一按 `occurred_at/event_id` 排序分页，避免共享数据库重复计数；仅读取各源所需前缀，超出全局前 5000 条窗口返回 400 并提示缩小筛选；任一 owner 读取失败或返回不完整批次均明确报错，不再静默当作无操作。开发 memory 模式缺少审计存储时返回不可用错误，避免 nil DB panic。
- **审计页用户名补充串行超时（code review P2）**：整页共享一个 2s context 预算，预算耗尽立即停止 enrichment 并返回已有数据（数字 ID 降级），不再为每个 actor 新建 2s deadline；去重、权限拒绝提前终止、数字 ID 降级保留。

### Added

- 回归测试：真实拦截器的 relay 恢复能力用例（xgrpc + billing biz）、MySQL/PostgreSQL/SQLite 三方言迁移 151 窗口删除与 MySQL DROP 后重放集成测试、双库并发模型创建测试（barrier 确定性复现 25P02 与 RR 快照 miss）、跨 owner 审计聚合（排序/total/错误传播）、writeauditclient 元数据剥离与 owner 全链路真实拦截器集成测试、审计页共享预算测试；RBAC 清单补齐新增 RPC 与源文件事实；验证结果见[本轮修复记录](docs/runbooks/code-review-fixes-v0.42-v0.44-2026-11-15.md)。

## [0.44.0] - 2026-11-15

v0.44.0 是 v0.43.1 之后的 **MINOR 功能版本**：relay-gateway 的 orchestrator 执行路径新增全量切换开关 `relay_orchestrator.full_rollout`（默认关闭、fail-closed），并补齐 commit 结算失败后的有界重试与按 reservation 状态的幂等恢复；默认行为零变化，无新增迁移、无 API 与计费契约变更。详见 [release-v0.44.0.md](docs/releases/release-v0.44.0.md)。

### Added

- `relay_orchestrator.full_rollout`（`RELAY_ORCHESTRATOR_FULL_ROLLOUT`，默认 `false`）：staging 端点（Chat Completions / Responses POST / Messages POST）全量进入 orchestrator 的路由开关，仅在 `enabled=true` 时生效并忽略 token allowlist；回滚为改回 `false`。补齐全量切换的机制缺口，不改变灰度默认行为。commit 结算 RPC 失败增加有界重试与按 reservation 状态的幂等恢复（billing 已提交时继续成功路径、未确认时保留 `commit_error` 可见性）。

### Fixed

- 非流式 orchestrator 终态补上流式同款的 `final_attempt_semantics_missing` 异常计数：verified 且携带 cache 桶但无语义声明的 envelope 在结算进入 billing ambiguous 保守路径前必然被记录，非流式流量获得与流式一致的隔离信号覆盖。
- commit 补偿恢复的防御性加固：billing 在调用方缺少 `billing.account.cost.read` 时会隐藏 `actual_cost` 并置 `cost_fields_visible=false`，此时不再以 0 金额合成成功响应（避免订阅账户与会话窗口记账静默漏记），改回 `commit_error` 保守路径并输出带诊断状态的告警；状态查询改为有界翻页，覆盖 billing 按 `attempt_number ASC` 排序时落在首页之后的 reservation；一次结算只记一个 quota outcome（`commit_recovered` 与 `commit_success` 互斥）。
- 只读观察脚本补采 `RELAY_ORCHESTRATOR_FULL_ROLLOUT`，部署文档补齐「gate 只选路、鉴权仍在 executor 内完成」与回滚边界说明。

## [0.43.1] - 2026-11-15

v0.43.1 是 v0.43.0 之后的 **PATCH 安全修复版本**：OpenTelemetry Go 依赖族升到 v1.47.0，修复 `GHSA-q7gw-24fr-5p69` 的两条 medium Dependabot 告警（#79 `otel/sdk`、#80 `otel/trace`）；同时补齐 v0.43.0 发版时遗漏的 README 发布信息同步。无新增迁移、无 API 与计费契约变更，详见 [release-v0.43.1.md](docs/releases/release-v0.43.1.md)。

### Changed

- `go.opentelemetry.io/otel`、`metric`、`sdk`、`trace`、`exporters/otlp/otlptrace/otlptracehttp` 及间接依赖整族 v1.46.0 → v1.47.0；`genproto/googleapis/api` 与 `rpc` 随 exporter 升级，`go.sum` 无旧版本残留。
- `README.md` / `README.en.md` / `docs/README.md` 同步最新发布到 v0.43.1，补入 v0.43.0 发布条目与 registry mapping 单一路由来源说明。

### Fixed

- 修复 `AttributeValueLengthLimit` 被合法 U+FFFD rune 属性值绕过的依赖漏洞；GitHub 依赖图重扫后两条告警自动关闭（`fixed: 30 / open: 0`）。

## [0.43.0] - 2026-11-14

v0.43.0 是 v0.42.0 之后的 **MINOR 功能版本（含破坏性变更）**：模型注册表映射成为唯一路由候选来源，legacy `abilities` / `subscription_account_abilities` 投影与 `restrict_models` catch-all 开关退役。迁移 151 先回填存量路由再删除旧表与列，三方言一致且 MySQL DDL 可幂等重放。判 MINOR 而非 PATCH 是因为删除表/列并改变未注册模型的路由结果。线上按「备份 → 预加 config 列 → 部署同源镜像（含 worker）→ 执行 151 → 验证」的无停机顺序更新，详见 [release-v0.43.0.md](docs/releases/release-v0.43.0.md)。

### Added

- 迁移 151（MySQL / PostgreSQL / SQLite）：回填 legacy 路由到 registry mapping、补齐 `model_subscription_mapping.config` 与 `routing_group_id`、删除 legacy 表与 `channels.restrict_models` 列；父表 JOIN 过滤孤儿行，MySQL DDL 用 `information_schema` + `PREPARE` 守卫保证失败后可重放。
- 订阅账号自动映射写入新增 `channel.model_mapping.*` 逐条 IAM 检查与写审计，越权时整个账号事务回滚；`TestSubscriptionAutoMappingRequiresMappingPermission` 覆盖授权、回滚与审计（含反向验证）。
- `TestRetireLegacyAbilitiesMigrationSQLite` 覆盖迁移 151 的 SQLite 路径与孤儿行过滤。

### Changed

- `ChannelRepo` 改为 `ListChannelCandidates` / `ListSubscriptionCandidates`，只从 registry mapping 读取（DB 与内存一致）；`Ability` / `SubscriptionAccountAbility` 重命名为 `RoutingCandidate` / `SubscriptionRoutingCandidate`。
- `SelectChannel`、`SelectChannelExcluding`、`CanRoute`、`HasRoutingCandidates` 移除 unrestricted fallback；未注册模型返回 `ErrChannelNotFound`。
- 自动映射同步：记录所有既有键避免与回填/手工行撞唯一键；`enabled` 固定 true（可用性由来源 status 决定）；create / update 分支投影 `routing_group_id`；内存模式补齐优先级与上游模型名更新。
- `api/*/v1/*.proto` 的 `restrict_models` 请求字段标记 deprecated 且被忽略；响应字段保留 wire 兼容并固定为 `true`，避免老客户端误读为允许兜底。
- `scripts/test-e2e-flow.sh` bootstrap 改查 `model_channel_mapping`；RBAC 矩阵、设计文档与 N1 闭环文档措辞同步。
- 渠道侧逐行 `slices.Contains` 改为 map 查找，避免更新大批量映射时的 O(n²) 扫描。

### Fixed

- 修复两个全量并行时因 CPU 竞争失败的用例：计时边界测试改用绝对里程碑比较（原跨基准时长差会吸收中间件延迟）；跨副本 sticky 压测在并发前先 bind，避免 40 个 goroutine 同时竞争空 store 而全部 rebind。

### Removed

- `abilities`、`subscription_account_abilities` 表，`channels.restrict_models` 列，catch-all 路由分支，以及所有 legacy 双读/双写与 group-audit 的 abilities 库存投影。

## [0.42.0] - 2026-11-12

v0.42.0 是 v0.41.0 之后的 **MINOR 功能版本**：管理后台新增只读「操作审计」页与 `GET /api/v1/admin/operation-audits` 端点，读取 shared `resource_write_audits` 表，支持按操作人、操作码前缀、资源 ID、结果与时间范围筛选；操作人默认显示用户名，解析失败时回退数字 ID。新增 Admin 150 三方言迁移（两个读取索引），不改动计费契约与既有 API。部署时 admin-api 与 identity-service 必须同源，详见 [release-v0.42.0.md](docs/releases/release-v0.42.0.md)。

### Added

- 只读业务操作审计端点 `GET /api/v1/admin/operation-audits`：固定执行点 `admin.business_audits`（`iam.audit.read`，global），支持操作人、操作码前缀、资源 ID、结果与毫秒时间范围筛选，默认 20 条、上限 100，响应 `Cache-Control: no-store`。
- Web 操作审计页（`/admin/operation-audits`）：懒加载、`iam.audit.read` 门控、筛选/分页/详情弹窗、整分钟结束时间、权限受限与错误重试状态。
- 操作人用户名：按唯一 actor 去重调用 identity `GetUser`，2s 超时；权限不足、账号已删除或 identity 不可用时回退 `#<id>`，用户名不入库。
- Admin 150 迁移（三方言）：`resource_write_audits_time (occurred_at, event_id)` 与 `resource_write_audits_operation_time (operation, occurred_at, event_id)`。

### Changed

- RBAC entry matrix 随新增端点与执行点刷新（`docs/design/rbac/entry-matrix.csv`）。

### Fixed

- 审计读取在存储不可用时返回 503 而非 500，并把分页/筛选校验前置到触库之前。
- 前端时间筛选的结束时间按整分钟包含，避免遗漏所选分钟内的记录。

## [0.41.0] - 2026-11-12

v0.41.0 是 v0.40.0 之后的 **MINOR 功能版本**：落地下一阶段计划备选功能包 C1/C2——安全中心与登录页新增通行密钥（WebAuthn passkey）无密码登录与全生命周期管理（诱饵 ceremony 防账号枚举、签名计数克隆检测、step-up 门控注册），中继网关新增 `/v1/rerank` 路由并复用 embeddings 计费管线。新增 Identity 149 迁移（三方言），不改动计费契约与现有价格；passkey 为暗开关功能，需显式配置 RP ID/ORIGIN 启用。本版本于 2026-11-12 以**同一版本号重新发布**（覆盖原 tag），纳入下列 Fixed 项与发布文档校正。详见 [release-v0.41.0.md](docs/releases/release-v0.41.0.md)。

### Added

- Passkey 无密码登录与注册：identity 新增登录/注册 begin+complete、列表、删除六个安全端点，凭据绑定 IAM 写事务与审计；同时绑定 TOTP 的账号 passkey 登录后仍需第二因子；注册/删除始终要求新鲜 step-up 证明，并受全局暗开关（RP 配置 + MFA 加密密钥）门控。
- 公开登录 begin 端点对未知/禁用/无通行密钥账号返回确定性伪 allowed credential 的诱饵 ceremony，形状与真实响应一致，complete 阶段必然失败，阻断账号枚举。
- Web 登录页新增通行密钥登录（MFA 待决会话防死锁、可退回密码登录），安全中心新增通行密钥管理（删除确认、认证器取消映射可读提示、会话变化重试保护）。
- `/v1/rerank` 中继路由（8 MiB JSON 请求体预算，与 embeddings 等文本端点一致），复用 embeddings 计费计量与 attempt 日志。

### Changed

- Identity security 信封解码预算 4096 → 24576（容纳 base64url 认证器数据）。
- RBAC entry matrix 随 passkey 处理器刷新（`rbac-matrix-refresh.py` 重新生成）。

### Fixed

- 修复 `app/identity/internal/data/challenge.go` 的 import 顺序，恢复 CI `Backend / Check Go formatting` 门禁（此前两次 develop CI run 在首步失败，后续 Backend 步骤全部未执行）。
- 修复公开 passkey 登录诱饵 ceremony 在 complete 阶段的可区分响应：user 0 会话改为在 IAM 查询与断言解析前返回 `ErrMFAInvalid`，保持账号枚举防护的响应形状一致；补 biz 回归与 24576 字节解码预算边界测试。
- 校正本版文档事实：`/v1/rerank` 为 8 MiB 预算（非 4 MiB）、表名为 `identity_passkey`（非 `identity_passkeys`）、`passkey_enabled` 为全局暗开关回显（非账号级开关）；同步 README.md 与 README.en.md。
- 修复 Release E2E gate 的 Playwright 登录用例：登录页新增「使用通行密钥登录」按钮后，非精确按钮定位同时匹配两个按钮导致 strict mode 违规，改为 `exact: true`；本地定向复跑 chrome / mobile-chrome 2/2 通过。

## [0.40.0] - 2026-11-11

v0.40.0 是 v0.39.3 之后的 **MINOR 功能版本**：安全中心新增 MFA 二维码扫码绑定，GitHub OAuth 全链路生产化（Compose 四变量透传修复、回调超时根因修复、真实绑定回读通过），个人资料页新增第三方账号绑定状态回显。无数据库迁移，不改动计费契约与价格。详见 [release-v0.40.0.md](docs/releases/release-v0.40.0.md)。

### Added

- 安全中心 MFA 设置支持二维码扫码绑定：本地生成、白底黑码、随设置状态清理，保留手动密钥入口；组件、类型、ESLint 与桌面/移动 Playwright 用例通过。
- `/api/user/self` 新增 `oauth_providers` 字段，覆盖 identities 表与 OAuth 登录 legacy 列两种绑定形态，禁用 provider 的存量绑定仍回显，查询失败返回 503。
- 个人资料页"第三方账号"按绑定态显示"已绑定"，并消费 `?oauth_bind=success` 弹成功提示、清 URL（保留 history.state 与 hash）。

### Fixed

- 修复 OAuth 回调在外部交换耗尽请求预算后绑定必失败的问题：交换收敛 25s 独立预算，绑定/登录/注册奖励改用脱离请求生命周期的 5s 写 context，两处回调入口同改；隔离回归红→绿，生产 12:22 真实 GitHub 绑定落库且审计 success。
- 修复管理化备份在 MySQL 上完成日槽后空闲轮询持续误报 409/attention：在已有策略行锁内识别已记录时槽，不再依赖 no-op upsert 的 affected-rows；已成功、失败和不确定任务不重放，下一槽仍正常领取。三库回归及生产验证见 [N2 记录](docs/runbooks/n2-offsite-recovery-2026-11-09.md)。
- 修复三套 Compose 与对应环境示例不透传 GitHub OAuth 四变量导致宿主配置永远无法生效的问题，部署门禁新增渲染断言（完整 kustomize 门禁仍需补齐）。

## [0.39.3] - 2026-11-05

v0.39.3 是 v0.39.2 之后的 **PATCH 修复版本**：修复配置毛利告警把全零窗口误报为负毛利、又把净负差额漏报的问题，并恢复后台未定价监控的采集链路（专用服务身份计数 RPC、失败保留上次计数、求值失败告警）。无新增公开 API、数据库迁移或运行配置项，不改动线上售价、采购估价与历史账本；修复已于 2026-11-03 部署生产。详见 [release-v0.39.3.md](docs/releases/release-v0.39.3.md)。

### Fixed

- 修正配置毛利告警：用非负盈利/亏损计数器计算净差额，精确区分负请求与零请求，并在落账成功后每请求记录一次，避免直方图插值误报、负值重置误算与失败提交污染。
- 修复后台未定价监控的 IAM 调用链：后台使用专用计数 RPC，人工列表保留独立权限校验；价格读取失败保留上次结果，并补充求值失败及过期告警。验证与部署边界见 [修复记录](docs/runbooks/billing-monitoring-recovery-2026-11-03.md)。

## [0.39.2] - 2026-11-02

v0.39.2 是 v0.39.1 之后的 **PATCH 修复版本**：模型管理页新增或编辑价格后直接发布正式 `ModelPrice`，消除必须到管理价格页再次保存的问题，并刷新模型、管理及公开价格缓存；保留其他模型、缓存创建价格及独立维护的售价，异常部分成功明确提示重试。无新增公开 API 或迁移，生产 admin-api 与宿主机 Web 已成对更新并验收。详见 [release-v0.39.2.md](docs/releases/release-v0.39.2.md)。

### Fixed

- Admin 按单模型事务合并正式价格，转换金额单位，验证价格写权限并沿用 revision/审计；保护独立售价、受限价格及显式零价，避免并发全图覆盖与旧倍率回退。
- 模型保存及异常回读刷新公开价格、模型详情和管理配置缓存；修正中英文操作说明，发布失败不误报完整成功。

## [0.39.1] - 2026-11-02

v0.39.1 是 v0.39.0 之后的 **PATCH 修复版本**：补齐备份 worker 对已运行 profile writer 的停写与恢复覆盖，拒绝运行拓扑缺失，并修正 MySQL 策略锁定读的权限模板；同时将已上线的私有 MinIO 配置、构建来源和运维证据纳入版本管理。无新增公开 API 或数据库迁移，定时备份仍关闭，生产全量备份及隔离恢复验收保留。详见 [release-v0.39.1.md](docs/releases/release-v0.39.1.md)。

### Fixed

- 备份盘点展开全部 Compose profile，将 `channel-account-ops-worker` 纳入 writer、镜像及中断恢复集合；运行服务缺失于模型时，在存储操作和停写之前拒绝快照。
- 147 手工权限模板补充策略表 UPDATE，满足 MySQL `SELECT ... FOR UPDATE` 的锁定读要求；补齐两个备份管理 GET 接口的不可用错误 JSON 回归。

### Added

- 私有 MinIO 的固定源码交叉构建配方、loopback 独立 Compose、持久化卷、限定对象前缀的 worker 账号初始化及凭据占位模板；归档生产部署证据与恢复边界，修正 mc 提交哈希元数据的密钥扫描误报。

## [0.39.0] - 2026-11-02

v0.39.0 是 v0.38.1 之后的 **MINOR 功能版本**：发布 B4 用户运营包——用户控制台"模型与公告"（本人可用模型聚合路由状态、定向/定时/到期公告与版本化已读）与管理员"公告管理"，新增 4 个公开端点与 Admin 148 迁移（四张公告表，三方言）及运行账号最小授权；另含备份扫描 findings、`minimatch` 与 `follow-redirects` 安全修复。B4 已于 2026-11-02 生产部署，真实管理员/用户旅程浏览器补验保留。详见 [release-v0.39.0.md](docs/releases/release-v0.39.0.md)。

### Added

- B4 用户运营可见性：本人可用模型和聚合路由状态、全体/默认路由组/指定用户公告、北京时间定时发布与下架、版本化已读和公告管理页；新增 Admin 148 三库迁移及运行账号权限模板，用户投影不披露渠道和定向对象。工程与生产验收见 [B4 记录](docs/runbooks/b4-user-operations-acceptance-2026-11-02.md)。
- 管理侧公告写入使用 revision 条件更新，内容、定向索引与审计同事务保存；用户已读按公告+用户+版本唯一。

### Fixed

- 共享模型列表透传注册表及路由组存储故障；本人模型投影在身份与路由权限验证后使用固定服务能力，避免普通用户被误要求持有管理权限。
- 关闭备份扫描 findings 与 `minimatch` 咨询（测试与依赖面）；升级 `follow-redirects`（Dependabot 安全修复）。

## [0.38.1] - 2026-11-01

v0.38.1 是 v0.38.0 之后的 **PATCH 修复版本**：修复线上已配置忙闲时价格但用户侧 `/pricing` 页不展示的问题——公开价格接口未投影 ServiceTierPricing 客户售价、页面丢弃分时变体，并连带修复公共价格请求的取消信号与配置保存后的缓存失效；同时修复共享部署脚本不同步 Compose `micro-one-api.source.digest` 标签导致的容器来源摘要偏差。无新增迁移与计费契约变更；admin-api 镜像与宿主机 Web dist 须成对更新。详见 [release-v0.38.1.md](docs/releases/release-v0.38.1.md)。

### Fixed

- 用户价格接口与页面展示忙闲时与长上下文售价：biz 按字段白名单从配置 owner 投影客户售价（排除采购与内部来源），Admin 公开接口经模型目录过滤后输出 `service_tier_prices`/`time_pricing`，Web 按忙闲时段与上下文条件列价并区分零价与未配置；公共价格请求改用自身取消信号，档位保存后使公共缓存失效。
- 共享部署脚本重写所选服务 `image:` 时同步 Compose 来源标签，拒绝重复标签，校验生效镜像与来源对，并断言运行容器来源标签与构建输入一致；消除"镜像一致、容器摘要偏差"的部署元数据问题。

## [0.38.0] - 2026-11-01

v0.38.0 是 v0.37.1 之后的 **MINOR 功能版本**：发布下一阶段排期 B 阶段三个工作包——B1 冻结上下文档与忙闲时段计价、B2 原生 Gemini `v1beta` 入站、B3 托管 MySQL/Redis 备份控制面，并附带 SMTP 头注入与响应包装器 Unwrap 等安全扫描修复。新增 Billing 146、Admin 147 两个三库迁移与公开契约，不能按补丁判 PATCH。三个工作包已于 2026-10-30 各自完成生产部署（计价与备份控制面默认关闭），真实阈值/价格、私有 S3、host worker 与付费验收保留。详见 [release-v0.38.0.md](docs/releases/release-v0.38.0.md)。

### Added

- B1 冻结上下文档与忙闲时段计价：准入时冻结时段带，按已核验输入选择整请求五桶价格，账本与快照保留不可变证据；DeepSeek 有界 JSON/SSE、缓存别名校验、转发限额完整性、owner DTO、三库迁移 Billing 146 与计价管理 UI。计价默认关闭，生产关闭态已部署，真实阈值/价格/付费验收保留。
- B2 原生 Gemini `v1beta` 文本与函数调用入站：generateContent / streamGenerateContent、JSON/SSE、Token 鉴权/路由/模型映射、缓存与思考 token 的 canonical 计量及幂等结算；媒体、隐藏状态、服务端工具和未支持入口显式拒绝。2026-10-30 已部署 Relay 并完成生产拒绝分支验收，真实来源/SDK/付费验收保留，详见 [B2 验收](docs/runbooks/b2-native-gemini-acceptance-2026-10-30.md)。
- B3 托管 MySQL/Redis 备份控制面：策略、任务回执、append-only 审计与 worker 状态经 admin HTTP/RPC 暴露，受全局 IAM `admin.backups` 与 A2 step-up 保护（迁移 147，三库镜像）；私有 host worker 以 host+MySQL 双锁、age 公钥加密、私有 S3 条件不覆盖写入与外部恢复索引执行备份/恢复，admin-api 不接触制品凭据。生产关闭态已部署，真实私有 S3、host worker 与 RPO/RTO 验收保留。

### Fixed

- 关闭 code-scanning 8 项告警：identity mail sender 加固防 SMTP 头注入，admin 资产 gzip/immutable 包装器与幂等 writer 暴露 `http.ResponseController.Unwrap()`；`challenge.go` 的 SHA-256 澄清为 Redis key 寻址（误报）。

## [0.37.1] - 2026-10-29

v0.37.1 是 v0.37.0 之后的 **PATCH 修复版本**：修复 OCR 登记的三项存量安全与健壮性问题，包括 SSRF 旁路静默、非流式错误缓冲过大和 Chat SSE 终止策略不一致。无新增 API、配置、依赖或迁移；生产升级先补 v0.37.0 已有的 Log 145，收费、强制认证与证据监控等开关保持现场状态。升级顺序和验收边界详见 [release-v0.37.1.md](docs/releases/release-v0.37.1.md)。

### Fixed

- 将 `PROVIDER_DISABLE_SSRF_CHECK=true` 的安全告警统一到共享 provider 边界，每进程只记录一次 Warn，覆盖构造、URL 校验、连接和重定向；日志尚未就绪时不消耗告警机会，删除 Relay main 重复提示。
- 八条非流式路径共用响应读取限额：typed Chat 仅 HTTP 200、raw HTTP 2xx 按原成功契约保留 128MB 上限，其余错误响应最多缓冲 1MB；保留上游 HTTP 状态及 Retry-After，raw 201 大响应仍完整返回。
- Chat SSE 按“内容交付 → commit → DONE → usage log”收尾；上游错误、解析拒绝和缺少完成标记统一释放预扣并发送脱敏错误事件，不发 DONE。commit 失败或结果不确定时不重试、不释放 reservation，避免重复收费或错误退款；客户端取消及写失败不再追加错误响应。

## [0.37.0] - 2026-10-29

v0.37.0 是 v0.36.6 之后的 **MINOR 功能版本**：发布 A1 注册/邮件恢复、A2 TOTP/恢复码与首批 step-up、A3 有限服务档位计价、A4 微信 Native 余额充值，以及第一轮完整复核的 12 项修复。新增三库迁移 143–145；强制认证、档位计价与微信默认关闭，A3 尚未完整生产上线，真实因子/上游供应商收费/商户付款保留待验。升级与不可回滚限制详见 [release-v0.37.0.md](docs/releases/release-v0.37.0.md)。

### Added

- A1 完整注册、邮箱验证与密码恢复：Identity 公开策略、BFF 代理、中英文页面、Turnstile、共享 Redis challenge 和真实 SMTP 投递；支持 TTL、限次、重发替换及单次消费。
- A2 TOTP 安全中心、一次展示的恢复码、密码/OAuth 统一 MFA challenge 与五分钟会话证明；首批敏感 owner/BFF 入口执行 step-up，认证秘密加密、恢复码不可逆存储。新增 Identity 143 迁移；强制策略默认关闭，已启用 MFA 的账号始终执行第二因子登录。
- A3 服务档位计价 MVP：单来源/模型的 default/priority/flex 五桶售价与可选采购估价、预扣上界、冻结配置及 PricingSnapshot v2；HTTP JSON/SSE 分别保留请求与实际档位，缺失/未知/冲突按冻结最高价策略结算。新增 Billing 144、Log 145 迁移，默认关闭，executor/WS/其他未支持入口明确拒绝。
- A4 微信 Native 单商户 CNY 余额充值：配置驱动支付渠道、下单/查单/正式回调、平台公钥验签和解密、本地二维码及原单幂等恢复；通知与查单在同一事务单次发放钱包和账本。默认关闭，不支持微信订阅购买、平台原路退款或多商户。

### Fixed

- 恢复请求在账号查询和 SMTP 前统一有界异步接受，避免公开响应暴露邮箱存在性；新邮箱绑定在 owner 写锁下检查占用，注册/邀请奖励使用稳定幂等键，密码重置撤销旧会话；本轮恢复 worker 增加脱敏 panic 隔离。
- 修复 A2 活跃 challenge、Secret 重绑重放水位、BFF 安全 reason、OAuth 失败恢复及 Compose MFA 变量注入；新表运行权限修复有独立部署记录，HTTP/gRPC 登录均区分依赖故障与凭据错误。
- legacy 管理员改邮箱在写锁内重新核对会话与 step-up，防止等待锁期间证明到期或撤销后仍能写入。
- 档位准入错误统一返回 400，不再误报余额不足、重试或计入来源健康；Chat JSON/SSE 保留 null usage/档位原始证据，无效用量不收费，未知档位不能被后续低价恢复。
- 档位 reservation 无 trace 重放仍核对来源；系统配置拒绝大小写、尾空格及非 ASCII 别名绕过采购权限、JSON 和 revision 校验。
- 密码重置迟到响应不清新会话；安全中心和全局验证弹窗按会话/生命周期清理恢复码及已输入因子；订单详情绑定授权代次与当前选择，支付查询纳入 protected cache 和取消信号。
- 补齐既有 gosec 门禁问题、OAuth render 状态、证据检查误报与满载机器 Web 测试等待，保持原生产收费和监控开关。

## [0.36.6] - 2026-10-26

v0.36.6 是 v0.36.5 之后的 **PATCH 修复版本**：补齐上游供应商账单漏导与扫描停滞检测、绑定不可变报告/run 的有期限复核例外，保留历史 legacy 关联补证，并更新前端开发测试依赖。无新增迁移或公开 API 变更；生产已按维护者决定关闭证据扫描并撤下两条对应告警，本次发布继续保持停用。详见 [release-v0.36.6.md](docs/releases/release-v0.36.6.md)。

### Fixed

- 上游供应商报告监控使用独立、可过期的账号账期清单检测漏导，覆盖清单失效、指标缺失和扫描停滞；修复 Alertmanager 到通知服务的文件凭据认证。
- 历史证据复核例外精确绑定 report/run、复核人与依据并限制期限；保留原 pending/overdue 与未知金额，新 run、到期、差异及其他目标继续独立告警。
- 前端开发测试依赖 Vitest 与 coverage-v8 升级至 5.0.3，同步修复 `@vitest/mocker` 的未认证 mock 代码注入及 Windows 路径遍历漏洞（GHSA-qxg6-89mg-rqv8、GHSA-xp26-3454-mjgp）。
- 更新 jsdom 间接依赖 `undici` 至 7.30.1、ESLint 间接依赖 `zod` 至 4.6.7，修复额外发现的拒绝服务与完整性校验漏洞；不改变生产运行依赖。

### Changed

- 恢复并私有留存 201 条历史消费/timing/reservation/ledger 关联，通过既有 IAM owner 追加 sequence=2 并保留审计；主核验仍为 pending，不补造历史 execution 或冻结成本。
- 记录生产证据监控停用与数据不变性验收；普通部署不得自动恢复扫描和两条对应规则，重新启用须另行核实采购清单及例外期限。

## [0.36.5] - 2026-10-24

v0.36.5 是 v0.36.4 之后的 **PATCH 修复版本**：Identity 142 按维护者授权向现有 builtin root 持久发布三项上游契约写权限，修正 IAM 存储验收清单，并独立记录渠道 11 DeepSeek Flash 的生产部署与有界试点。v0.36.4 已发布 tag 保持不变；142 及后续现场结果归入本版；渠道 11 的 JSON/SSE 两次验证通过并进入 1% 灰度，新增付费目标已撤销。详见 [release-v0.36.5.md](docs/releases/release-v0.36.5.md)。

### Fixed

- Identity 142 为冻结的现有 builtin root 增量发布 `channel.upstream_contract.create/publish/quarantine`，保留既有 deny/窄授权、禁用/归档治理、用户分配及会话，固定 receipt 审计与重放无变更。
- IAM 存储测试精确纳入 142 已发布的三项操作，保留其他操作逐项检查，修复完整 `make verify` 的旧期望失败。
- 更正 v0.36.4 发布说明的初稿状态和迁移归属，记录其成功 Release workflow 与本地完整验证；不把 142 或后续生产试点归给旧 tag。

### Added

- 渠道 11 精确 scope、不可变候选及正式 IAM owner 生产交付记录；在四次/0.10 CNY 上限内完成两次 JSON/SSE 验证和 1% 灰度，撤去付费目标，钱包及用户账本核对无变化。

## [0.36.4] - 2026-10-24

v0.36.4 是 v0.36.3 之后的 **PATCH 修复版本**：上游参数契约在转换前严格检查类型，修复首次灰度基线，补齐独立 DeepSeek 契约证明与到期探测；同时收录供应商报告导入、历史费用证据、安全依赖与 CI 修复。新增 Identity 140 与 Billing 141；本地完整验证与 Release workflow 已成功。Identity 142 和实际生产契约试点另随 v0.36.5 留证，详见 [release-v0.36.4.md](docs/releases/release-v0.36.4.md)。

### Fixed

- 上游 `rename/default` 规则必须声明显式类型，转换前校验消费路径；类型漂移返回契约 revision、rule ID、字段路径与预期/实际类型，保留 null、零值和未知普通 JSON。
- 首次契约灰度在没有 previous revision 时为未选中请求保留既有基线，事故 quarantine 继续阻断对应协议。
- 供应商报告导入使用有界事件批次与 Billing 141 intent 索引；Identity 140 增量发布经批准的导入权限，前端补齐预览、重复提交保护和不确定结果回读。
- 内存验收工具通过 `os.Root` 读取固定 cgroup 目录并限制报告写入目录，拒绝越界符号链接；补齐报告写入边界回归，消除 G304/G703 告警。
- 更新 `follow-redirects` 至 1.16.1，修复跨域重定向凭据泄漏 CVE-2026-111755 / CVE-2026-111756；Vite 保持 8.1 分支并更新至 8.1.6，修复开发服务器 launch-editor 参数处理漏洞。
- 同步 CI 迁移期望与经审查的历史资产校验记录。

### Added

- DeepSeek Flash / Chat 安装独立契约 proof parser/usage pair，owner 重新验证原生 usage；固定精确来源、模型、协议与官方/fixture 摘要，原生结算 parser 和用户收费门禁保持。
- 探测目标增加可选 `expires_at`，Monitor/Relay 在准入前检查；渠道 11 试点计划明确最多四次推理、到期早于 UTC 日切换及 0.10 CNY 预算，真实结果独立记录。
- 供应商历史费用使用精确十进制回放、显式归档来源与独立终结证据，以不可变后继版本保存，正式覆盖和未知状态保持。

## [0.36.3] - 2026-10-21

v0.36.3 是 v0.36.2 之后的 **PATCH 修复版本**：限制最大合法计时摘要的 SQL 语句内存，补齐供应商费用核验页证据详情与撤权清理，同步 Jaeger 768 MiB 配置。无新增迁移或 API 变更；本批代码已于 2026-10-20 部署生产，本次发版不重复部署，长期验收独立保留。详见 [release-v0.36.3.md](docs/releases/release-v0.36.3.md)。

### Added

- 供应商费用核验页展示完整性、水位、来源映射、差异归因和更正证据；金额保持原始精度，授权变化时清除已选详情。

### Fixed

- 最大合法计时摘要按 4 MiB JSON 预算拆分 SQL INSERT，保留同组事务、去重和超时边界；关联引用合并为三库安全批次，补齐最大输入内存、回滚和 RPC 重放验收。
- Jaeger Compose 内存上限同步维护者已调整的 768 MiB，后续重建保留该预算。

## [0.36.2] - 2026-10-19

v0.36.2 是 v0.36.1 之后的 **PATCH 修复版本**：改进计时摘要 SQL 分组写入与积累数据查询，修复授权范围分页和并发清理后的游标，恢复 Q3 独立服务身份配置，并启用双架构原生构建。新增 Log 139 索引迁移，无 API 破坏性变更；生产观察保持原窗口。详见 [release-v0.36.2.md](docs/releases/release-v0.36.2.md)。

### Fixed

- Q3 基准环境补齐各服务独立身份及接收方信任表，修复当前 Relay 无法取得执行 claim 系统能力导致的首请求 503；新增真实环境生成和 Compose 信任表回归；按既有发版约定将默认基线更新为最近发布的 v0.36.1，保留原 v0.33.1 跨版本性能失败报告与原阈值；基准 outbox 改用独立命名卷，修复容器私有绑定目录阻止临时 worktree 清理的问题。
- 计时摘要分页在调用者可见范围内建立快照水位，并在整页被并发清理后继续推进游标，保留搜索条件和撤权限制。
- 发布镜像在更新标签前拒绝不完整或错误的双架构组合；精确保留 Routing 验收构建所需测试源码；gRPC span 测试等待实际服务端结束事件。

### Changed

- Log 将并发计时摘要合并为最多 128 条的持久事务，PostgreSQL 在 claim 插入时分配最终 ID；Relay 固定 256 个 exporter worker、4096 项队列，保留有界背压、期限、重试和失败计数。
- 计时列表先取覆盖索引分页键，再按完整可见性条件加载摘要；新增 MySQL/PostgreSQL/SQLite 的 139 迁移与 Log 所有权登记，建立两个快照索引。
- CI 与 Release 使用 amd64/arm64 原生 runner、按服务和架构隔离缓存；构建上下文排除文档及普通 Go 测试。

### Added

- 真实服务身份 Log RPC/SQL 链路的原生三库容量、故障恢复、丢失确认、背压与短时存储暂停验收及原始证据。

## [0.36.1] - 2026-10-18

v0.36.1 是 v0.36.0 之后的 **PATCH 修复版本**：修复普通 WS 第 33 轮误断开、Lite 缺独立服务身份导致首请求 503 与计时导出告警漏报；补齐原生长时性能、多轮 WS 和 Lite 空卷恢复证据，完善双语入口。无新增迁移或 API 破坏性变更；生产 48 小时观察保持原窗口，不随发布重启。详见 [release-v0.36.1.md](docs/releases/release-v0.36.1.md)。

### Fixed

- 修复请求计时摘要导出告警的 result 标签：覆盖 full、closed、failed、invalid、turn_capacity；新增触发/恢复/成功与无流量规则测试，并纳入 CI。
- 修复普通 Responses WebSocket 连接在第 33 轮被持久化历史上限误切断：按预留实际交付能力启用限制，保留持久化模式保护，新增多轮 socket/gRPC 计时与结算回归。
- 修复极速上游在 WS 写调用返回前完成响应时，已结算成功的摘要仍误标 rejected；发送状态在全部准入检查通过后、实际写入前建立，并保留写失败与准入拒绝语义。
- 修复 Lite 空环境首请求因缺少独立服务身份而返回 503：双语指南与 smoke 复用既有身份生成和校验工具，补齐 outbound token 与接收方信任表，保留执行准入授权要求。

### Changed

- 精简中文 README 的历史升级内容，新增英文 README 与完整英文 SQLite Lite Quickstart；本地链接检查覆盖全部根 README。
- 更新 v0.36.0 后续计划与生产基线，记录计时告警组热加载、容量待验收边界和 executor 同窗证据不足，保留供应商与灰度门禁。
- 计时性能验收改用 64 并发、四组成对交替顺序与每模式 30 秒测量，分开稳态与排空开销，并核对 OTLP 接收数量；Lite smoke 增加 SQLite/Redis 停机备份与独立空卷恢复检查。

## [0.36.0] - 2026-10-17

v0.36.0 是 v0.35.2 之后的 **MINOR 功能版本**：按 llm-request-timing-observability-plan 上线端到端请求计时观测——Relay 跨 HTTP/SSE/WebSocket/gRPC 记录阶段耗时与业务终态，Log 存储摘要并从 Jaeger 投影瀑布，账单关联模型调用观测并展示实时结算状态，管理端提供瀑布与失败检索；含评审修复一轮。新增迁移 137/138，proto 仅新增，运行时更新 Relay、Log、Billing、Admin 与独立前端。详见 [release-v0.36.0.md](docs/releases/release-v0.36.0.md)。

### Added

- Relay 请求计时生产端：HTTP/SSE/WS/gRPC 统一观测，记录解析、路由、上游、首内容、输出终态与处理结束阶段，区分 success/rejected/failed/cancelled/incomplete；WS 连接阶段（握手、首帧、连接池、拨号）与 L1 缓存命中入链；`RELAY_REQUEST_TIMING_ENABLED` 开关默认关闭。
- Log 计时摘要存储（`logs` 观测列与 `request_trace_attempt_refs` 表，迁移 137）与 owner 查询 RPC（`ListRequestTraces`/`GetRequestTrace`），Jaeger v3 瀑布投影带里程碑交叉完整性校验、预算截断原因与 WS prelude 豁免。
- Billing `ResolveLedgerRequest`/`GetSettlementStatus` RPC 与结算任务遥测信封列（迁移 138）；Admin `GET /api/log/{ledger}/trace`、`GET /api/log/request-traces/{observation}` 聚合账单关联观测，四个 RPC 登记 serviceidentity 仅 admin 用户调用方。
- 管理端日志页请求追踪瀑布、失败请求检索、关联观测分页选择；Grafana 四组计时面板与 Prometheus request-timing 告警组。

### Fixed

- 评审修复：stream 请求被 JSON 拒绝时协议误标 sse（按实际响应判定）；终态 outcome 塌缩（保留 failed/incomplete/cancelled）；WS 重试重复观测与沿用首轮业务根；L1 缓存属性挂错父跨度；Jaeger 缺里程碑误判完整；trace 分页游标未透传且上界重算；`invalid` outbox 误报 `reserved`；结算 worker panic 跨度误标成功；前端取消/未完整展示、返回观测列表与分页边界。
- 发布门禁修复：订单页两区段合并请求只隔离传输失败，畸形载荷的解析异常会清空全部订单行；现按区段隔离解析（Release E2E 门禁拦截，红转绿）。
- 工程：gosec G704 误报按既有惯例加 `#nosec`；RBAC entry-matrix 源摘要随修复刷新。

## [0.35.2] - 2026-10-16

v0.35.2 是 v0.35.1 之后的 **PATCH 修复版本**：三项模型价格采用 owner 原子事务与逐项 CAS，冻结草稿版本，阻止失败后继续写入并清理撤权草稿。补齐传输矩阵、三库并发回归和 DeepSeek 手工试点已结束日窗证据；无新增迁移、proto 或依赖，运行时更新 Admin 与独立前端。详见 [release-v0.35.2.md](docs/releases/release-v0.35.2.md)。

### Fixed

- 三项模型价格改为单次 owner 事务保存，校验完整价格 map、授权和各自 CAS；拒绝旧版本、首次创建竞争及部分写入，legacy 批量也不再逐项降级。
- 价格草稿冻结读取时的版本号；写入或回读失败后禁写，显式刷新后才能继续，409 不自动重试。
- 价格草稿绑定授权版本，撤销读取权限后清除旧草稿显示；新增 HTTP/SSE/WebSocket 十二项冻结契约和终态证据回归。

### Added

- HTTP/SSE/WebSocket 十二项冻结契约与终态证据回归，SQLite/MySQL/Postgres 定价并发、首次创建及事务回滚验证。
- 计划执行与部署记录、DeepSeek 官方导出脱敏证据及离线校验：六次手工调用与已结束日窗合计 0.14036956 CNY，差额为零；生产来源绑定、最终水位/API 双轨和正式七天灰度仍待验收。

## [0.35.1] - 2026-10-16

v0.35.1 是 v0.35.0 之后的 **PATCH 修复版本**：修复 OAuth 响应验证、未读配置覆盖价格、Codex 额度误暂停、Gemini 契约和日报旧证据，收口模型启用、价格保存及证据管理读取。公开接口兼容，相对上一版新增 Identity 136，只发布既有 root 的两项读取权限；前端独立发布，收费与历史账本保持既有边界。详见 [release-v0.35.1.md](docs/releases/release-v0.35.1.md)。

### Added

- 新增 `/admin/upstream-contracts` 管理页，查看不可变契约、灰度绑定与候选修复证据，按独立权限提供候选创建和 CAS 状态变更；兼容精确整数版本、权限撤销及读取失败后的禁写。
- Identity 迁移 136 以可审计、可重复执行的增量向既有 root 发布供应商核验和上游契约两项只读权限，保留显式拒绝、用户绑定和全部写权限门禁。

### Fixed

- 拒绝 OAuth 上游错误 HTTP 响应、缺失凭据或身份，避免 GitHub 空 ID 等无效身份进入登录链路；邮箱接口失败不再产生已验证邮箱。
- 模型定价配置成功读取前禁止编辑和保存，防止读取失败、缺读权限或提前建立空草稿覆盖已有价格。
- Codex partial quota 保留 primary/secondary 窗口归属，避免周额度 96% 被当成短周期额度触发账号误暂停。
- Gemini 冻结契约识别模型路径中的实际 API 版本并兼容代理前缀，供应商日报保留最新导入的证据 ID。
- 补齐 Billing/Channel 已实现供应商报告与上游契约 RPC 的 IAM 执行覆盖登记，修复会话已具备读取权限但调用仍被 403 拒绝；内部探测与结果回传继续保持系统专用。
- 恢复具备权限的模型启用与价格保存，保留精确版本前置条件和中文操作原因；增加周度关键断言健康检查。

## [0.35.0] - 2026-10-15

v0.35.0 是 v0.34.18 之后的 **MINOR 功能版本**：交付原生用量证据、持久结算送达、供应商原币对账、有限上游契约与隔离修复运营链，并纳入完整复审与 CI 修复。公开接口兼容，新增内部 RPC、管理页面与 9 组迁移；Billing 135 必须先于新版服务应用，前端单独发布。既有生产部署不包含 10 月 15 日复审修复；收费名单、用户价格与历史账本不自动改变。详见 [release-v0.35.0.md](docs/releases/release-v0.35.0.md)。

### Added

- 转换前原生 JSON/SSE/WS 用量证据、execution intent、SQLite/WAL outbox、不可变结算输入及显式 receipt，按精确 source/model 白名单受控启用。
- 持久库存与 canary 预算、供应商 CSV/API 原币精确对账、只追加报告与更正、周复盘和 `/admin/vendor-reports` 权限入口。
- 有限上游契约、独立回放、reviewer 签名与 canary/gray/promote/rollback；隔离 cost/repair/weekly workers、持久任务预算与供应商证据看板，profiles 默认关闭。

### Fixed

- 保留零值、未知与歧义，验证真实输出和流终结，限制 durable intent 一次 HTTP 发送，拒绝同 intent 的协议 fallback/redirect。
- outbox 为 header/terminal/final 预留容量并保留迟到 ACK，修复恢复背压、结算重放截止时间、任务 claim 退避与对账 run 排序；未知原值不制造更正差额。
- 灰度恢复与回滚重启观察窗，修复签名期限、候选隔离、有限规则冲突和探测周期／冻结预算；运营脚本拒绝不完整对账 PASS。
- 修复 MySQL 预留引用排序规则、DeepSeek 库存／模型目录、过时渠道动作、供应商报告页 lint 及 Go 1.27 扫描器兼容性；精确豁免四处历史 SHA256 扫描误报。

### Changed

- 新增 Billing 126/131/132/135、Channel 127/130/133、Monitor 128、Identity 134 迁移及三方言镜像；CI 三库迁移验证通过，135 的 MySQL/Postgres 历史数据 backfill 专项仍待独立完成。
- 归档 P0–P3 部署与复审证据，区分工程交付、制品发布及真实费用／生产灰度验收；保留现有收费与授权边界。

## [0.34.18] - 2026-10-13

v0.34.18 是 v0.34.17 的 **PATCH 可靠性修复版本**：将可用性故障与容量、配置、模型及本地失败分开，增加共享重试预算、具名探针与渐进恢复，避免限流误开熔断和迟到成功错误恢复。无公开 API 破坏性变更、迁移或前端更新；新增内部 RPC，依次更新 Channel、Relay、monitor，Channel 保持单实例。生产已部署等价业务提交并通过普通渠道非流式/SSE 真实推理与账务验收。详见 [release-v0.34.18.md](docs/releases/release-v0.34.18.md)。

### Fixed

- 健康结果改为成功/失败/中性，转发前本地错误与上游结果分离，独立探活不再授权推理恢复。
- 429/423/529 容量冷却、配置版本隔离和实际模型暂停独立于可用性熔断；新增权威执行许可与结构化观察 RPC，保持具名调用身份。
- 共享重试预算与随机退避限制过载放大；配置/事故/观察/探针校验拒绝旧结果，流式终止验证后才计成功，半开租约和五步恢复限制恢复流量。
- Compose E2E 生成独立服务凭证并同步接收方映射，修复新增执行许可 RPC 拒绝共享身份导致的 Chat 503；增加构建前身份回归检查，重新发布 v0.34.18。

### Changed

- 记录三服务生产部署及两次 `qwen3.8-flash` 真实 Chat 验收，验证单次结算、来源归属、观察送达和临时 Token 清理；明确单实例、高流量实测及未覆盖故障矩阵的边界。

## [0.34.17] - 2026-10-12

v0.34.17 是 v0.34.16 的 **PATCH 修复版本**：恢复升级后 MySQL 混合排序规则环境中的退款对账，避免把 partial/0 差异误记作完整成功；修复生产只读取证 SQL 超时，并纳入 IAM 根入口、尾斜杠导航与桌面/手机布局修复。无 API/proto 或迁移变化，保持既有充值倍率；运行时仅需更新 Billing，前端独立核对摘要。详见 [release-v0.34.17.md](docs/releases/release-v0.34.17.md)。

### Fixed

- MySQL 退款对账统一订单/用户表达式排序规则，保留同订单同用户匹配、重复与孤立账本检查；新增实际执行的三库混合排序规则回归，生产启动对账已恢复 completed/0 差异。
- executor 只读取证避免日志 level 索引造成的逐账本重复扫描，保持 15 秒 SQL 上限和完整关联/归因/金额断言。
- IAM 根入口按权限进入首个可访问页面，规范化尾斜杠子页；统一控件样式、矩阵滚动区和长角色名布局，保留控制台准入与授权刷新边界。

### Changed

- 当前计划、TODO 和文档索引同步到 2026-10-12，归档 10 月 8 日实施基线，明确隔离复验与生产七天准入的证据边界。

## [0.34.16] - 2026-10-11

v0.34.16 是 v0.34.15 之后的 **PATCH 修复版本**：统一订阅配额窗口与 CNY 价格契约，修复钱包购买少扣 10,000 倍的资金问题；保留管理台写前置条件并回填零版本号；按来源状态同步模型可用性；修复中文操作原因被 gRPC 元数据拒绝；并交付一批跨服务并发、支付与可靠性 review 修复。无 API/proto 破坏性变更；迁移 096、124、125 均已在生产应用，billing/admin 需配置 `RECHARGE_AMOUNT_MULTIPLIER`。详见 [release-v0.34.16.md](docs/releases/release-v0.34.16.md)。

### Fixed

- 订阅配额窗口与价格契约：钱包扣费将 CNY 套餐价／升级差价经 `RECHARGE_AMOUNT_MULTIPLIER` 换算，新订单冻结价格、倍率与时长快照，支付请求不再覆盖套餐价；连续升级只收差价，拒绝负价格溢出免费升级；部分退款按退款比例缩短时长。
- 仪表盘展示当前订阅窗口的已结算用量与冻结配额，无订阅时保留 UTC 自然日并标注；购买确认弹窗重读目录，过期报价或下架套餐阻止提交；金额保留最多 8 位小数。
- 新增 `GET /api/v1/admin/subscriptions/progress` 按用户订阅进度查询；RBAC 事实矩阵复审至 833 行。
- 管理台写前置条件：迁移 124、125 回填历史零版本号，批量配额写入转发逐账号 CAS，保留编辑起始版本并读取当前属主缓存，后台刷新不再掩盖编辑冲突。
- 模型管理按启用映射及启用来源计算渠道数、订阅账号数、供应商和有效状态；来源全部禁用后模型同步禁用，仍有可用来源时保持启用，同一账号跨分组只计数一次。来源恢复保留模型的手动禁用设置。
- 列表和详情新增 `configured_status`，单行按钮按配置开关操作；列表与导出的显式 `status=0` 正确筛选有效禁用模型，公共目录排除无可用来源的模型。渠道、订阅账号变更后同步刷新模型缓存。
- 模型用量记录改为仅读取模型 ID，避免每次请求执行来源可用性及供应商聚合查询。
- 跨服务 review 修复：租约化尝试跟踪与原子容量上限、WebSocket 逐轮准入、并发 Token 扣费保留、邮箱变更后会话失效、余额／退款／事务边界加固、重定向凭据与 OAuth 错误防泄露、JSON 数字保留、流取消与日志关闭竞争修复。
- Unicode 操作原因经二进制 gRPC 元数据传输，滚动升级期间 ASCII 保留文本键；IAM 路由白名单接受控制台启用／禁用渠道的 POST。

上述模型可用性修复已于 2026-10-09 更新生产 channel-service、admin-api 和前端，写前置条件修复及对应前端已于 2026-10-10 热部署；两批均完成生产验收。详见[生产更新记录](docs/runbooks/model-source-availability-production-2026-10-09.md)。

### Changed

- Compose 为 billing/admin 增加 `RECHARGE_AMOUNT_MULTIPLIER` 环境变量（默认 10），lite/postgres 变体对齐；取值直接决定钱包扣费金额，升级时勿顺带调整。

## [0.34.15] - 2026-10-09

v0.34.15 是 v0.34.11 之后的 **PATCH 安全修复与发布恢复版本**：完整包含鉴权、支付计费、凭据保护与分布式投递修复、IAM／Compose 夹具修正，并修复五项新公布的 HTTP/2 漏洞。v0.34.12 门禁失败，v0.34.13／v0.34.14 主动中止，三个原 tag 保留，无正式制品。新增安全依赖及标准库补丁需重新构建并替换服务镜像；已部署前端可保留，无 API/proto 或 DDL 变更。详见 [release-v0.34.15.md](docs/releases/release-v0.34.15.md)。

### Fixed

- 将 `golang.org/x/net` 升级至 v0.60.0，修复 CVE-2026-78659、78660、78663、78669、97032，同步最小必需依赖。
- 保留 v0.34.12 的全部业务安全修复，以及 v0.34.13／v0.34.14 的真实 owner 加密夹具修正。

### Changed

- 本地工具链、CI 及全部 Docker 构建入口固定为 Go 1.27.2，防止复用未包含标准库安全补丁的构建环境。
- 核查 CodeQL #329：高熵 API token 缓存索引并非密码哈希，附证据标记误报并注明用途；密码继续使用 bcrypt。

## [0.34.14] - 2026-10-09

> 候选版本：发现新公布的 HTTP/2 安全告警后主动取消流水线，未生成正式制品；修复纳入 v0.34.15，原 tag 保留。

v0.34.14 是 v0.34.11 之后的 **PATCH 安全修复与发布恢复版本**：完整纳入鉴权、支付计费、凭据和分布式投递修复，并修复 IAM 浏览器／Compose 两类明文夹具。v0.34.12 门禁失败，v0.34.13 确认剩余夹具问题后主动中止，两个 tag 保留；相对已上线业务代码仅增加测试／发布文档，生产无需重复部署。详见 [release-v0.34.14.md](docs/releases/release-v0.34.14.md)。

### Fixed

- Compose 通过现有管理 API 创建 mock 渠道，复用真实 owner 凭据加密和能力投影，验证创建结果、数据库密文及能力记录。
- 初始化等待管理 HTTP 就绪，覆盖容器已运行时的启动连接重置；本地独立 MySQL/Redis 全链路通过，包含模型调用、余额扣减及消费账本。
- 完整纳入 IAM owner-backed 浏览器加密夹具和渠道 HTTP 预检，10 项浏览器用例通过且无跳过。

### Changed

- 标记两个未生成制品的候选版本，保留失败／取消记录；v0.34.14 重新执行全部正式发布门禁。

## [0.34.13] - 2026-10-09

**发布中止**：确认 Compose 明文夹具问题后主动取消，未生成正式制品，原 tag 保留；升级使用 v0.34.15。

v0.34.13 是 v0.34.11 之后的 **PATCH 安全修复与发布恢复版本**：完整包含 v0.34.12 候选的鉴权、支付计费、凭据与分布式投递修复，修复真实 IAM 浏览器矩阵的明文渠道夹具。v0.34.12 未通过发布门禁，原 tag 保留；相对已上线业务修复只增加测试／发布文档，无运行时、API/proto 或数据库结构变化，生产无需重复部署。详见 [release-v0.34.13.md](docs/releases/release-v0.34.13.md)。

### Fixed

- IAM owner-backed 浏览器夹具使用现有 AES-GCM 工具加密渠道 key，匹配严格凭据读取规则，保留真实 HTTP/gRPC/SQL 及授权负例。
- 浏览器启动前预检渠道列表 HTTP 200，提前发现夹具损坏；完整矩阵本地 10 项通过、无跳过。

### Changed

- 标记 v0.34.12 为发布中止，保留失败 tag 与门禁记录；使用 v0.34.13 重新执行完整正式制品流程。

## [0.34.12] - 2026-10-09

**发布中止**：IAM 浏览器与 Compose 门禁失败，未生成正式 Release 或镜像，原 tag 保留；升级使用 v0.34.15。

v0.34.12 是 v0.34.11 的 **PATCH 安全与计费可靠性版本**：统一支付系统授权和供应商订单事实核对，修复故障切换账务归属、IP 感知鉴权与 WebSocket 逐轮额度预留，并加固账号恢复、凭据读取、Redis 租约和事件投递。无 API/proto 或数据库结构变更；升级前检查既有密钥、历史明文凭据和 Redis，运行时涉及九个主服务、已启用的渠道 worker 及独立前端。生产已部署等价修复。详见 [release-v0.34.12.md](docs/releases/release-v0.34.12.md)。

### Fixed

- 支付标记和资产发放仅接受系统身份；对账核对本地订单号与完整金额事实，供应商建单后附加信息失败仍保留订单用于恢复。
- 重试／故障切换使用实际账号归属和用量；过期权益不参与可用额度，回收预留保持原子性，续订保留既有权益事实。
- 鉴权保留客户端 IP，IP 限制令牌绕过过时缓存；WebSocket 每轮重新鉴权并预留额度，JWT 核对 issuer，缺少 Token 哈希密钥不再采用固定默认值。
- 邮箱恢复要求有效证明，邀请注册和 OAuth 使用已验证邮箱；账号名冲突通过真实 IAM 存储边界重试，公开注册／恢复／验证入口限流。
- 凭据解密失败不再回退为明文；持久化 OAuth 会话和到期提醒去重使用 Redis，账号租约不复活，事件保留未读／pending 消息并支持失败重试和死信。
- 限制请求体和上游响应，通知发送遵循取消并校验目标／邮件头；修复缓存计数、部分字段更新校验、前端退出、支付链接和 Token 删除确认。

### Changed

- 补齐授权、资金并发、账号恢复、投递与界面回归，刷新 Channel Wire 输出及 831 项已审查 RBAC 入口事实。
- 明确历史明文凭据迁移前置条件；生产已完成九个主服务、渠道 worker 和 77 个前端文件发布，并保留回滚备份。

## [0.34.11] - 2026-10-08

v0.34.11 是 v0.34.10 的 **PATCH 界面与账号治理可靠性版本**：管理页面授权续验保留控件和草稿，旧恢复／管理更新不再覆盖新封禁，旧重置不再擦除新窗口用量；增加 SQL 分片、游标续扫与可选轻量 worker。运行时影响 Channel 与独立前端，无 API/proto 或数据库迁移，新增可选分片配置；生产已部署等价修复和两分片。详见 [release-v0.34.11.md](docs/releases/release-v0.34.11.md)。

### Fixed

- 共享权限按钮和导出使用有效展示快照保留控件，授权续验期间禁用执行；对象权限、真实撤权、失败及到期边界保持。
- 账号恢复和管理更新在事务内比较事件版本及捕获状态，保留手动授权阻断与管理员禁用，避免旧任务覆盖新事件。
- 额度重置复核策略、时区和窗口边界，过时任务不清零；统一账号／快照锁顺序，修复 MySQL 零 changed rows 快照误报 NotFound。
- 同步 worker 共用 HTTP 注册后的 RBAC 来源位置与 AST 摘要，保留全部 829 项入口及权限／负例契约。

### Added

- 按账号 ID 在 SQL 内分片，游标分页与超时续扫；可选 `account-ops-shards` profile 提供只运行重置／恢复及 health/metrics 的轻量 worker。
- 新封禁、旧管理更新、重置策略变更、分片和续扫的存储／race 回归，以及桌面／手机管理控件连续轮询检查。

### Changed

- 管理控件回归纳入关键测试，补拒绝页面显式权限刷新恢复，保持原覆盖率门槛；部署证据改为 path/sha256 记录，避免摘要误报且不放宽安全规则。
- 归档前端及 Channel 两分片生产验证、配置和回滚顺序；后台任务默认关闭，单分片配置向后兼容。

## [0.34.10] - 2026-10-08

v0.34.10 是 v0.34.9 的 **PATCH 支付校验与交付验收版本**：有效签名回调必须匹配本地订单金额、支付渠道及已配置 app_id，避免匿名回调误走本人查单授权后漏校验。补齐真实购买/权益链路、本地关键覆盖率和固定镜像部署门禁，归档隔离长流与故障矩阵；运行时只更新 Billing，无 API/proto、迁移或新增业务配置。详见 [release-v0.34.10.md](docs/releases/release-v0.34.10.md)。

### Fixed

- 已验签支付宝通知直接核对本地订单，错误/缺失金额、错误渠道与配置 app_id 不匹配均拒绝；保留原支付发放事务和重复回调幂等。
- 部署脚本按环境目标、实际运行 image ID 备份及固定 Compose 引用执行，禁止远端构建/拉取，核对所选服务镜像和健康；多服务失败保留已完成服务引用。
- 部署文档检查使用兼容 BSD 的临时 YAML，确保 Kubernetes 资源实际执行校验。

### Added

- 真实 HTTP/RPC/IAM/SQLite 与 RSA2 购买闭环、发放回滚/恢复、重复回调、本人/API Key 用量及钱包幂等续期回归；外部支付宝沙箱一次续期的脱敏证据。
- executor 12 档、每档 50 对的长流模式，共 600 对；24 项新旧路径/上游来源故障矩阵及低样本 INSUFFICIENT 非零退出门禁。

### Changed

- `make verify` 接入既有关键分支覆盖率专项，保持阈值；补发布前桌面/移动 smoke 结果与本机 worker 退出边界。
- 同步阶段计划及生产 executor 只读复核；正式七天起点仍不成立，保留两枚 Token 灰度与 legacy。

## [0.34.9] - 2026-10-07

v0.34.9 是 v0.34.7 之后的 **PATCH 发布恢复版本**：完整纳入 v0.34.8 候选已上线的用户分组、订阅购买／支付及权限页面修复，同步独立 Release 冒烟对「按钮保留但禁用」的新断言。v0.34.8 没有生成完整 Release 制品，原 tag 保留；相对已上线热修复仅测试／文档变化，无 API/proto、迁移或配置变更。详见 [release-v0.34.9.md](docs/releases/release-v0.34.9.md)。

### Fixed

- Release 授权刷新冒烟不再要求按钮消失，改为验证可见且禁用、刷新后恢复；继续验证草稿、读缓存及权限撤销后的清理。
- 完整包含 v0.34.8 候选的用户可用分组、钱包购买／续订、支付创建 IAM 覆盖与权限页面修复。

### Changed

- 将 v0.34.8 标记为发布中止，保留失败流水线和旧 tag；升级目标改为 v0.34.9，当前生产无需重复重启。

## [0.34.8] - 2026-10-07

v0.34.8 发布候选已中止：Release 通用 Playwright 冒烟使用旧的按钮隐藏断言，两项失败，未创建 GitHub Release 或发布镜像。tag 保留，正式变更纳入 v0.34.9；业务热修复已上线。

v0.34.8 是 v0.34.7 之后的 **PATCH 用户侧 IAM 与权限页面可靠性修复版本**：恢复普通用户可用分组读取，补齐钱包续订、能力探测和支付创建执行点，移除 IAM 页面重复导航及轮询闪动。更新 `admin-api`、`channel-service`、`billing-service` 和独立挂载的前端；无 API/proto、迁移或配置变更。生产已运行修复等价镜像。详见 [release-v0.34.8.md](docs/releases/release-v0.34.8.md)。

### Fixed

- 用户可用组编排使用专用服务能力读取内部目录／报价／模型；本人路由事实、实际分组权益过滤和普通后台管理权限校验保留。
- billing 的 `PurchaseSubscription`、`GetRoutingCapabilities` 与 `CreatePaymentOrder` 纳入 IAM 已完成执行点，钱包扣款前增加 owner 本人账户校验。
- 权限管理子页面移除与侧边栏重复的导航，授权轮询期间保留控件和有效数据，暂时禁用动作执行。
- 授权手动恢复测试使用真实用户事件，避免查询完成与 React 通知之间的时序竞态。

### Added

- 真实 HTTP/RPC/IAM/SQLite 支付购买集成回归，覆盖服务端定价、幂等重放、套餐下架及跨用户／无会话／错误 caller 拒绝。
- 用户可用组与管理读取隔离、钱包扣款前本人校验、权限页面轮询展示回归及两次生产部署证据。

### Changed

- 更新分组与订阅生产 runbook，明确钱包购买和支付创建的独立链路、固定 Compose 镜像标签及生产验证范围。

## [0.34.7] - 2026-10-07

v0.34.7 是 v0.34.6 之后的 **PATCH 权限与界面可靠性修复版本**：恢复 IAM 模型健康读取，精确匹配组名，停止持续 403 的请求循环，并完整发布控制台后台刷新与 Playground 展示/体积优化。更新 `channel-service` 和独立挂载的前端；无 API/proto、迁移或配置变更。详见 [release-v0.34.7.md](docs/releases/release-v0.34.7.md)。

### Fixed

- 模型健康查询兼容现网 CSV 成员读取，不再提前拒绝 All/资源 ID/组范围；特殊组名按字节匹配，allow/deny 在计数和分页之前应用。
- 前端按真实授权版本记住 owner 403，阻止授权刷新重建查询形成无界请求循环；支持显式重试及真实权限变化后恢复。
- 无变化的后台授权轮询保留页面、有效数据和草稿，主题/语言 storage 事件不再重载权限；真实边界变化仍清理旧数据。
- Playground 同批重复提交不再并发执行。

### Added

- 受限、安全的 Markdown 答复展示与代码手动复制，关键路径覆盖率和桌面/手机生产 bundle 浏览器门禁。
- 模型健康范围、特殊组名、分页、deny 与持续 403 恢复的回归测试。

### Changed

- 前端改用系统字体，移除 98 个打包字体分片，首屏 CSS gzip 降至约 17 kB。
- 记录 executor 第二阶段条件复核；不改变 relay 运行路径。

## [0.34.6] - 2026-10-07

v0.34.6 是 v0.34.4 之后的 **PATCH 可靠性与验收修复版本**：恢复 IAM 切换后的后台定时对账，强化完整 IAM 持续门禁，补齐本人订阅/owner/目录只读验收与证据范围。运行时只更新 billing，前端静态资源不变；无 API/proto、迁移或业务配置变更。详见 [release-v0.34.6.md](docs/releases/release-v0.34.6.md)。

### Fixed

- Linux IAM 门禁动态导入禁止写入 bytecode，隔离复现去掉本机缓存前缀，避免测试通过后工作区检查失败；v0.34.5 发布候选中止，tag 保留，本版为正式发布。

- 第一批复审：IAM 门禁拒绝精简矩阵、`test.only` 与预期失败，PR diff 失败不再静默跳过专项；每次独立保存 IAM 验收文件，避免被通用 smoke 删除。补齐目录只读与直接 owner 授权回归并修正 SQL 证据表述，见 [审查记录](docs/design/iam-first-batch-review-2026-10-07.md)。
- IAM 启用后定时对账不再因可选明细字段权限要求用户会话而在保存运行记录前中止；仅后台本进程路径使用既有信任，外部 operator、运行权与字段权限仍验证。2026-10-07 已更新生产 Billing 为最终 v0.34.6，启动轮 #366 completed、差异 0，环境及 IAM 状态保持。

### Added

- 固定 IAM 入口契约接入本地 verify/后端 CI；共享 E2E 新增真实 owner 浏览器专项与 PR 路径选择，拒绝跳过或缺失的 Go/Playwright 验收。
- 本人订阅进度与 API Key 用量的真实跨服务冻结额度回归、桌面/手机权限详情检查及第一批只读生产/关键链路验收，见 [实施记录](docs/runbooks/iam-first-batch-acceptance-2026-10-07.md)。

## [0.34.5] - 2026-10-07

v0.34.5 发布候选已中止：Linux CI 工作区一致性检查失败；没有 GitHub Release 或镜像发布，tag 保留。业务部署与候选记录见 [release-v0.34.5.md](docs/releases/release-v0.34.5.md)，正式变更纳入 v0.34.6。

## [0.34.4] - 2026-10-06

v0.34.4 是 v0.34.3 之后的 **PATCH 安全修复版本**：关闭七条 GitHub Code Scanning 告警，固定配置查询边界并移除未使用的易受攻击前端 CLI 工具链。更新 config 与前端；无 API/proto、迁移或配置变更。详见 [release-v0.34.4.md](docs/releases/release-v0.34.4.md)。

### Fixed

- 配置 get/set/delete 改为固定 SQL 与显式绑定参数，使用数据库方言引用固定 key 列；恶意输入及原有 IAM/CAS 回归通过，三条 CodeQL 告警自动关闭。
- 保留相同 MIT 许可样式变体并移除 shadcn CLI 依赖链，消除 braces、proxy-addr 和 postcss-selector-parser 的漏洞；source-map-js 更新至 1.2.2。npm audit/Trivy 均为零，四条依赖告警自动关闭。

## [0.34.3] - 2026-10-06

v0.34.3 是 v0.34.2 之后的 **PATCH 前端修复版本**：权限目录“详情”在当前视口内打开响应式弹窗，保留只读查看和精确修改权限。只更新前端；无 API/proto、迁移、后端或配置变更。详见 [release-v0.34.3.md](docs/releases/release-v0.34.3.md)。

### Fixed

- IAM 权限详情和目录草稿通过可见弹窗打开，解决长列表下方的编辑器导致点击“详情”看似无反应；支持关闭、切换记录及获准引用显示，原有元数据预检/CAS 和只读限制保持有效。

## [0.34.2] - 2026-10-06

v0.34.2 是 v0.34.1 之后的 **PATCH 修复版本**：恢复已登录用户的本人订阅进度查询，并补齐联系字段可见性的前端生成类型。线上只更新 admin；无新增 API/proto、迁移、配置或前端运行时变化。详见 [release-v0.34.2.md](docs/releases/release-v0.34.2.md)。

### Fixed

- 本人订阅 HTTP 入口在认证成功后设置 verified operator 上下文，向 billing 转发真实会话，修复 `/api/v1/subscriptions/progress` 的 `user session required`；异用户和无效会话仍拒绝。
- 同步 `web/src/types/api.ts` 的 `contactFieldsVisible`，修复 v0.34.1 前端 CI 的 API 类型生成一致性失败。

## [0.34.1] - 2026-10-06

v0.34.1 是 v0.34.0 之后的 **PATCH 修复版本**：恢复 API Key 订阅用量查询和 IAM 用户管理的获准字段，修复公开价格页的模型过滤与模态展示。更新 billing、channel、identity、admin 和前端；API/proto 兼容性新增，无数据库迁移或新增运行时业务配置。详见 [release-v0.34.1.md](docs/releases/release-v0.34.1.md)。

### Fixed

- 固定 caller 表补齐 relay 的订阅用量读取能力，修复 `/v1/subscription/usage` 的 `502 subscription service error`，保留 API Key 主体绑定与无关 caller 拒绝。
- IAM 用户列表从 billing 获取当前管理员获准的余额和已用快照；范围受限账户仍省略财务字段，获准零值正常显示，依赖故障独立标记。
- 用户联系字段增加明确可见性，区分空邮箱和无查看权限，修复空邮箱误显示“受限”。
- 公开价格与启用、公开模型目录取交集并返回输入/输出模态；目录错误不再回退到未过滤的价格配置。

### Added

- channel 的专属 admin caller 公开目录 RPC `ListPublicModels`，仅返回公开模型元数据，过滤先于总数与分页；同步回归与 829 行入口契约。

## [0.34.0] - 2026-10-06

v0.34.0 是 v0.33.6 之后的 **MINOR 权限管理版本**：新增 RBAC 授权治理、管理界面、服务身份和全资源执行边界，完成 IAM 离线迁移及生产正式交接；修复本人用量、设计复审问题和发布门禁。涉及全部九服务、前端、API/proto、三库迁移 110–123 与部署配置；详见 [release-v0.34.0.md](docs/releases/release-v0.34.0.md)。

### Fixed

- 固定 caller 表补齐 Relay 读取路由事实的系统能力，恢复 Responses/SSE/WebSocket 绑定源复验；源撤权及无关 caller 仍拒绝。

- legacy 会话摘要投影已验证本人，修复订阅购买 401，并保持无效/密码撤销会话拒绝；Lite/PostgreSQL 补齐六个 owner 的 identity 地址，避免 localhost 回退造成 503。

- 定时全历史密钥扫描仅豁免四条已核对的历史 IAM 测试签名指纹；通用浏览器 smoke 分离真实 IAM 专用场景并补齐服务端授权摘要及手机等待；路由验收安装隔离专属服务身份和固定 receiver map。

- RBAC 设计复审修复 deny 分配期限扩权、分配载荷借用撤销权、管理创建凭证委派遗漏、隐藏授权来源读取、非法范围与不兼容分配、归档权限复活，以及 root 摘要、菜单层级和前端读写 gate 差异；记录与回归见 [审查记录](docs/design/rbac/design-review-2026-10-05.md)。已更新线上九服务及前端并应用 123 迁移，模式保持 iam/complete，见 [生产更新](docs/design/rbac/review-production-deployment-2026-10-05.md)。

- IAM 专属服务调用表补齐 identity 对本人账本列表和按日统计的调用权限，修复用户首页／用量统计因内部 403 显示为 0；billing 继续独立验证会话和本人范围，未增加系统豁免。已更新线上 billing，见 [验证记录](docs/design/rbac/self-usage-fix-2026-10-05.md)。

- D1 交接补齐 config/Wire 与仓储的 owner DSN 一致性，保留构建版本文件，保障迁移 CLI 的 JSON stdout，并将控制台请求期限从默认 1 秒调整为 30 秒，避免逐项 IAM 配置读取被取消。

- IAM 模式的管理 gRPC 入口补齐专属服务 principal、真实 full method 和 fixed caller 校验；共享 service token 携带 root JWT 仍拒绝。root 执行豁免也受本版显式 grant 限定。

- RBAC 资源版本与兑换码 ID 的整数转换增加范围校验：拒绝超出 int64 的版本/ID 和异常负版本，避免无符号请求绕回负数后错误匹配；覆盖实际资源写入与配置删除回归，全仓 gosec 检查通过。

### Added

- IAM 权限目录说明/排序的 DTO、持久化、过滤排序与编辑界面；新增 identity 所属 `123_add_iam_permission_metadata` 三库迁移，展示元数据不改变固定执行资格或授权范围。

- RBAC D0 离线迁移工具、固定历史 grant、全量候选/shadow/对账、root 签名 manifest、原子切换和幂等恢复；完成三库 race、真实 HTTP/gRPC、财务列权限及 7 组浏览器演练，见 [D 阶段交付记录](docs/design/rbac/d-cutover-delivery.md)。
- D1 生产预检、专属服务凭证草案生成、源码摘要和停写执行手册；三套 Compose 支持各 owner 独立 SQL 通道及默认关闭的救援配置，构建上下文排除运行时环境凭证。

- RBAC B0–B4 全量后端闭合：服务专属身份与完整入口边界、用户/本人授权、渠道/账号/模型/路由组、资金/订单/共享订阅、日志/配置/健康/通知，以及复合动作、独立字段权限和总览 section 预检。补齐导出、批量、OAuth、archive/全量成员替换、通知确认/测试/规则和持久化资源写审计，见 [B 阶段闭合记录](docs/design/rbac/b-execution-progress.md)。
- 新增 112–122 三库迁移：资源写审计、通知管理与资源 CAS、上游成本稳定 ID、配置 tombstone/key mutex；删除重建不能复用旧版本，并发首次创建不会产生重复配置。

### Changed

- RBAC 主设计、实施清单及 823 行入口契约同步；真实 B0–B4 HTTP/gRPC 角色矩阵、B1–B4 SQLite/MySQL/PostgreSQL race 和全仓门禁完成。Compose 服务身份模板及静态核验脚本就绪；2026-10-03 已更新全部线上服务、前端和分库迁移，并修复 admin 历史迁移元数据默认值，见 [生产更新记录](docs/design/rbac/b-legacy-production-deployment.md)。C1–C3 和 D0 已交付；2026-10-05 经授权完成 D1 真实停写、旧通道撤权及 IAM 正式交接，线上已为 iam/complete，见 [D1 生产记录](docs/design/rbac/d-iam-production-deployment.md)，现纳入 v0.34.0 发布。

## [0.33.6] - 2026-09-30

v0.33.6 是 v0.33.5 之后的 **PATCH 支付观测与控制台体验版本**：支付宝异步回调增加脱敏成功受理回执，Playground 支持编辑重用历史用户消息，并更新前端间接依赖。无公共 API/proto、迁移或新增配置；更新 `billing-service` 和前端 `web/dist`。详见 [release-v0.33.6.md](docs/releases/release-v0.33.6.md)。

### Added

- 支付宝回调验签、订单核对和成功受理后记录订单哈希及最终状态；无效通知不记录成功回执，日志不含回调敏感字段。
- Playground 历史用户消息可填回输入框编辑后发送，保留会话历史和当前设置。
- 生产服务、独立沙箱 HTTP 回调与账本、前端静态资源的脱敏验收记录。

### Changed

- 前端间接依赖更新：`ip-address` 10.7.2、`brace-expansion` 5.0.12、`fast-uri` 3.1.8、`undici` 7.30.0。
- 阶段清单和 O5/F17 运维文档按已完成验收与剩余证据边界更新。

## [0.33.5] - 2026-09-29

v0.33.5 是 v0.33.4 之后的 **PATCH 观测准确性版本**：熔断拒绝独立计数，identity/channel/billing 补齐服务端 gRPC 延迟指标，O5 隔离采样按各目标抓取窗口修正并撤回证据不足的根因结论。无公共 API/proto、迁移或前端更新；升级 `relay-gateway`、`identity-service`、`channel-service`、`billing-service`。详见 [release-v0.33.5.md](docs/releases/release-v0.33.5.md)。

### Fixed

- Relay 熔断拒绝按 `result="rejected"` 计数，不再抬高上游失败指标；指标测试重复运行不再受全局计数残留影响。
- O5 隔离测试逐目标等待成功抓取并使用各自前后边界；查询错误和关键样本缺失会明确失败。历史归因收窄为待验证假设。

### Added

- identity/channel/billing 服务端 gRPC 方法处理时间、状态指标及 1ms/2.5ms 延迟桶。

## [0.33.4] - 2026-09-28

v0.33.4 是 v0.33.3 之后的 **PATCH 对账准确性与支付对账告警版本**：billing 对账不再把已删除渠道的历史账本报为差异，支付对账持续失败 5 分钟触发告警；生产完成 6 项对账差异数据修复，最新对账运行差异为 0。无公共 API/proto 变更、数据库迁移或前端更新；仅需升级 `billing-service`。详见 [release-v0.33.4.md](docs/releases/release-v0.33.4.md)。

### Fixed

- 对账跳过无计数器行的已删除渠道，消除生产渠道 6/7/8 的幻影差异（-7.2M/-15.5M/-132.9M quota）；仍存在但漂移的渠道继续正常报告。
- 生产数据修复：渠道 1/9 计数器对齐账本权威值，回填 2 条缺失消费日志并修正 1 条日志 quota，31 笔幻影应收（overdue 等于预留退款额、钱包全程为正）标记 settled；对账运行差异归零。

### Added

- 支付对账每次完成的扫描记录最新失败状态指标 `micro_one_api_billing_payment_reconcile_failed`，持续 5 分钟未恢复触发 `PaymentReconciliationFailing` 告警；关停中断保留此前状态；Prometheus 规则测试纳入 CI。
- O2 生产验收的真实告警证据与 O5 生产 RPC 后续观察记录。

## [0.33.3] - 2026-09-28

v0.33.3 是 v0.33.2 之后的 **PATCH Claude Code 网关兼容与安全修复版本**：透传 auto mode 服务端分类器所需的功能头与安全检查结果，修复压缩响应损坏和网关私有头泄露。无公共 API/proto 变更、数据库迁移或前端更新；仅需升级 `relay-gateway`。详见 [release-v0.33.3.md](docs/releases/release-v0.33.3.md)。

### Fixed

- Anthropic OAuth 与 API-key 转发保留客户端版本头及全部 beta 值，原生请求和响应保留未知安全检查字段与 SSE 事件。
- 不再转发入站 Cookie、鉴权、逐跳头和客户端压缩偏好；gzip 响应、SSE 和用量解析保持正常。

### Added

- API-key/OAuth、JSON/SSE、gzip、工具 ID、安全检查字段及请求头隔离的回归覆盖。

## [0.33.2] - 2026-09-27

v0.33.2 是 v0.33.1 之后的 **PATCH 用户角色修复版本**：修复新账号默认保存为访客、与管理员降级后的普通用户角色不一致的问题，完成生产 identity-service 更新与角色流程验收。无公共 API/proto 变更、数据库迁移或前端资源更新；详见 [release-v0.33.2.md](docs/releases/release-v0.33.2.md)。

### Fixed

- 普通注册、邀请码注册、后台创建及 OAuth 首次登录显式使用普通用户角色 `1`，不再持久化角色零值 `0`（访客）；已有账号登录时保持原角色。
- 生产独立 Compose 补齐仓库模板已有的 identity-service `ADMIN_TOKEN` 透传，恢复管理令牌调用的提升、降级校验；原配置和镜像均已备份。

### Added

- 新账号初始及持久化角色、提升/降级往返、HTTP 注册后角色和 OAuth 已有角色保留的回归测试；生产注册与管理接口角色回读的脱敏验收记录。

### Changed

- Q3 后续性能对照基线更新为 v0.33.1，补充 O5 生产受控采样记录；自然流量不足时仍不作生产缓存成本结论。

## [0.33.1] - 2026-09-27

v0.33.1 是 v0.33.0 之后的 **PATCH 观测可靠性版本**：修复 Relay 启用 OTLP 导出时的启动失败，加入内部 Jaeger 持久化接收与 Grafana 数据源，并完成 O5 Redis 隔离故障延迟复测。无公共 API/proto 变更或数据库迁移；详见 [release-v0.33.1.md](docs/releases/release-v0.33.1.md)。

### Fixed

- Relay 的 OpenTelemetry 资源不再把旧 semconv schema 与新版 SDK 默认资源合并；启用 OTLP exporter 后可正常启动并导出 span。

### Added

- 内部 Jaeger OTLP/HTTP receiver、48 小时 Badger 持久化存储和 Grafana Jaeger 数据源；生产 Relay HTTP span 已按请求 ID 回查。
- O5 Redis 故障独立采样窗口的 RPC 延迟复测与生产 O2 后续观察证据。

### Changed

- Q3 后续 Linux/amd64 性能对照基线更新为 v0.33.0。

## [0.33.0] - 2026-09-27

v0.33.0 是 v0.32.2 之后的 **MINOR 通知能力与验收版本**：Alertmanager 告警组可通过已有邮件发送端投递，支付重复回调保持首次持久化的平台交易号，并补齐 F17、Q3、O5 的隔离验收与证据边界。无新增公共 HTTP API 或数据库迁移。详见 [release-v0.33.0.md](docs/releases/release-v0.33.0.md)。

### Added

- Alertmanager 告警组支持 `email`，以 `ALERTMANAGER_EMAIL_RECIPIENT` 提供单个收件人；Compose 透传该变量，假 SMTP 测试覆盖 firing/resolved，生产 QQ SMTP 受控投递已验。
- F17 支付丢回调、暂时查单失败、重复签名回调和发放失败的隔离故障注入；Q3 同机 Linux/amd64 三轮性能对照门禁；O5 Redis 隔离故障 chat/结算测试。

### Fixed

- 已支付订单重复回调的返回对象不再被新的平台交易号覆盖，保持与持久化记录一致；数据库行及资产发放幂等性不变。
- Q3 基线 MySQL 健康检查改用 TCP 探测；O5 延迟采样修正抓取边界，旧 RPC P95 结论须复测。

### Changed

- Q3 后续对照基线重定为 v0.32.2；旧归档基线上的 P95 增幅作为跨版本功能成本记录。生产邮件链路已受控验收，真实规则触发和收件箱呈现仍待观察。

## [0.32.2] - 2026-09-26

v0.32.2 是 v0.32.1 之后的 **PATCH 运行可靠性与验收收口版本**：保护多 Relay OAuth 轮换、补齐控制台历史快照与可复现门禁，并让 Alertmanager 使用企业微信机器人格式。内部 channel gRPC 增量扩展，三方言新增迁移 109；生产 notify-worker 已更新，真实外部告警送达仍待验收。详见 [release-v0.32.2.md](docs/releases/release-v0.32.2.md)。

### Added

- Redis 租约与持久化 pending/revision 协调多 Relay OAuth 刷新，新增 channel claim RPC、迁移 109、冷账号扫描及降级告警。
- Playground 每轮请求检查器快照、充值页主题与键盘语义；raw 路由 E2E、历史迁移语义、PR 按路径触发 E2E、事故模板和前端构建字节预算。
- 三样本性能回归脚本和 Dashboard 同 fixture 索引对照；保留 Linux/amd64 当前提交及生产 MySQL 对照待验收边界。

### Fixed

- Alertmanager 告警组可选择企业微信等已有 sender，Compose 透传通知类型及接收地址；拒绝无效类型和没有收件人的 email 配置，避免通知静默入队后无法送达。

### Changed

- 生产独立 Compose 保留原有定制，仅为 notify-worker 透传告警类型；本机交叉构建并上线 notify-worker，记录镜像、回滚与健康证据。真实外部 firing/resolved 回执尚未取得。

## [0.32.1] - 2026-09-23

v0.32.1 是 v0.32.0 之后的 **PATCH 可靠性与安全修复版本**：修复流式取消误记成功、管理台安全响应头缺失及 SQLite 并发创建分组锁冲突。**无 API/proto 变更、无新增迁移**；更新 channel-service、admin-api、relay-gateway，无需重新发布前端。渠道 9 已完成真实取消复验，详见 [release-v0.32.1.md](docs/releases/release-v0.32.1.md)。

### Fixed

- SQLite 创建路由分组依赖唯一键处理重复 key，避免事务内先读后写遭遇并发 WAL 快照锁冲突。
- admin-api 的 SPA 页面和静态资源补齐安全响应头；页面 CSP 根据配置的 Relay origin 限定连接来源，拒绝非法地址，并兼容现有图表样式。
- Relay 普通渠道 Chat/Messages/Responses 的流中断不再误记为成功，取消和请求预算超时分别记录为 `canceled` / `timeout`；中断后禁止重试和追加 JSON 错误，Chat 在账务清理前取消上游流。orchestrator 保留中断原因及最终路由来源。

### Added

- Playground CSP 隔离浏览器验证脚本，以及真实 HTTP/1.1、HTTP/2 上游取消、单次预留释放和审计终态回归；渠道 9 上线复验确认 Messages/Chat 取消后释放、不扣费，详见[第三批实施记录](docs/design/next-stage-plan-2026-09-22.md#第三批实施与验收记录2026-09-23)和[脱敏证据](docs/runbooks/evidence/next-stage-channel9-cancel-2026-09-23.json)。

## [0.32.0] - 2026-09-23

v0.32.0 是 v0.31.1 之后的 **MINOR 功能与可靠性版本**：交付第二批运行观测、告警追踪、订阅冻结额度解释和账号治理，修复原子重置、请求终态与缓存坏值问题。**API/proto 增量扩展，无新增数据库迁移；升级覆盖五个服务、前端和监控配置**。真实通知送达、OTel 导出及生产性能仍待验收，详见 [release-v0.32.0.md](docs/releases/release-v0.32.0.md)。

### Added

- billing 权威订阅用量 RPC，逐窗口/预留倍率展示已结算、冻结、可用额度及无限/超限状态；admin/relay 与前端统一解释。
- 路由注册强制观测、Relay HTTP span 与请求/审计/Playground ID 关联；Alertmanager 接持久通知队列，补齐送达、去重冲突、限流降级和探测用量看板。
- 账号恢复策略服务端筛选及手机/桌面恢复原因、等待时间展示，Anthropic/Codex 探测用量独立计数。

### Fixed

- 原子配额重置防止陈旧扫描清除新窗口用量，失败时回滚重置记录并支持重试。
- HTTP 前置拒绝、内部 deadline、panic、1xx 和重复 WriteHeader 的终态记录与固定路径标签；保留流式/WS writer 能力及单次健康、结算语义。
- 对账通知遗漏两类差异，错误/断流后请求 ID 丢失，以及 Redis 损坏/null/空值残留和误计命中。

### Changed

- 整片缓存失效明确命名为 InvalidateAll，V2 保持权威回源；文档区分本地验收与生产送达、导出、传播延迟测量。
- 纠正订阅到期后再次购买为新建记录的文档，补齐窗口、倍率、购买快照及旧字段兼容契约，不改变业务语义。

## [0.31.1] - 2026-09-23

v0.31.1 是 v0.31.0 之后的 **PATCH 可靠性修复版本**：恢复 Responses→Chat／Anthropic 及默认兼容行为，保留流式中断释放、禁止重放和正确结算，补齐 OAuth 凭证后台补写与版本保护、低流量熔断及请求预算，并同步 main 的安全整数转换修复。**API/proto 增量扩展，三方言新增 channel 迁移 108，主要升级 channel-service 和 relay-gateway**。详见 [release-v0.31.1.md](docs/releases/release-v0.31.1.md)。

### Fixed

- 恢复既有 Responses→Chat／Anthropic 与 Messages→Chat 转换；仅对确实无法转换的状态能力明确报错，原生请求保留透传；修正缓存创建 usage 明细和重复计费口径。
- 流式裸 EOF 不再伪造成功，中断、取消和下游写失败释放预留；上游成功后转换或结算失败不重放，重试与退避共享时间预算。
- OAuth 轮换后写库失败保留最新完整凭证，后台补写冷账号；revision 条件更新防止陈旧写入覆盖重新授权，错误日志不泄露凭证。
- 低流量连续失败跨窗口触发熔断，半开限制单探测，账号候选不再受固定八次上限阻断。
- 熔断阈值与重试序号使用经过范围校验或饱和的整数转换，同步 main 的 G115 修复及边界测试，无新增扫描豁免。

### Added

- 凭证专用写入 RPC、credential_revision 字段及 MySQL/PostgreSQL/SQLite 迁移 108；凭证待写数量、年龄、补写结果指标与告警。
- 可选的连接、响应头、流式空闲、流式总预算和非流式总预算配置，以及下游 gRPC 熔断阈值校验；新增流式隔离矩阵验收证据。

## [0.31.0] - 2026-09-22

v0.31.0 是 v0.30.1 之后的 **MINOR 功能与可靠性版本**：补齐计费持久恢复、有限额度 Key 幂等扣减与对账回读，新增根请求/attempt 追踪、管理台路由审计及普通渠道与订阅账号双向故障切换，并修复通知、Redis 消费、OAuth 持久化失败可见性和管理台数据口径。**API/proto 增量扩展，三方言新增迁移 101–107，升级覆盖九个服务及前端**。支付丢回调恢复与隔离栈流式矩阵仍有验收缺口，详见 [release-v0.31.0.md](docs/releases/release-v0.31.0.md)。

### Added

- billing 持久 settlement task、重试与重启恢复；identity 按 reservation 保存有限额度 Key 扣减结果与幂等键。
- reservation/log 根请求、尝试序号、来源和实际上游模型字段；管理员请求尝试查询与 planned/outcome 路由审计回读，管理台提供审计入口。
- pending 支付主动查单、配置持久 revision、通知 processing 租约、成本 CSV 导出，以及 Redis 消费失败、OAuth Store 失败、未注册模型样本丢弃指标。
- MySQL/PostgreSQL/SQLite 迁移 101–107 及各服务 ownership；脱敏生产核查、隔离故障矩阵与升级验收记录。

### Fixed

- Chat 重试锁定来源导致普通渠道与订阅账号无法双向回退；DNS 解析失败不重试；结算失败后重放上游；切换后的授权、模型映射、SSE usage 与计费归属不一致。
- MySQL 幂等扣减重放因冲突写入 RowsAffected 差异返回内部错误；异步结算遗漏上游订阅账号用量回写；对账运行未落库、部分失败与差异回读丢失及保留窗口不一致。
- Redis pending 缺少自动重领，通知关闭仍伪装发送、租约恢复与 webhook 业务拒绝处理不完整；OAuth Store 失败缺少重试和指标，Kimi endpoint 覆盖初始化顺序错误。
- 模型失败统计与平均延迟口径、监控 channel 依赖地址、账本跨页排序、渠道健康表达、旧 adminToken 干扰订单角色判断及 CSV 公式注入。
- 前端生成 API 类型漂移、pre-push 安全工具 PATH 和不安全整数转换；精确忽略 Gitleaks 对历史 token 显示名称的误报。

### Changed

- 配置 revision 只代表持久化版本，退款响应区分站内冲正与不支持的外部原路退款；未知历史请求身份不推测回填，历史账务缺口不自动冲正。
- `make verify` 纳入前端生成 API 类型漂移检查；故障恢复证据分别标明已验证、部分验证与待验收场景。

## [0.30.1] - 2026-09-17

v0.30.1 是 v0.30.0 之后的 **PATCH 修复版本**：管理台"系统选项"中的注册奖励金额（新用户默认金额 / 邀请人奖励金额 / 被邀请人奖励金额）此前是只写不读的死配置，注册流程从未读取，且前端存在二次换算 Bug（输入 2 显示并存成 0.0002）。本版让 identity 注册时从 `system_options` 解析三项奖励（兼容 legacy `QuotaFor*` 别名）并经 billing `TopUpQuota` 落账本发放，修复金额输入换算，并解决 schema 隔离部署下选项表读不到导致的静默零值。**无 proto 变更、无数据库迁移、无新增必填配置**；未配置选项时行为与 v0.30.0 一致（邀请奖励仍由 `INVITER/INVITEE_BONUS_*` 环境变量兜底）。详见 [release-v0.30.1.md](docs/releases/release-v0.30.1.md)。

### Added

- identity 注册奖励发放：新用户默认金额覆盖密码注册与 OAuth 首次注册；邀请人 / 被邀请人奖励优先取 `AmountFor*` 系统选项，未配置时回退既有环境变量，显式配置 0 表示禁用；所有奖励经 billing `TopUpQuota` 写入账本。

### Fixed

- 系统选项页金额行草稿值被二次换算：输入 2 重新渲染为 0.0002 并按错误值保存，现草稿保持显示单位、保存时单次换算；被写坏的存量配置需在选项页重新保存一次。
- schema 隔离部署（如 `IDENTITY_SCHEMA=oneapi_identity`）下 identity 查询不到 admin 所属的 `system_options` 表导致奖励静默为 0：按 `ADMIN_SCHEMA` / 本库 / `oneapi_admin` 候选链解析，全部不可读时记录告警而非静默失败；Compose 模板向 identity-service 透传 `ADMIN_SCHEMA`。
- `internal/integration` 的 `testIdentityRepo` 补齐 `GetSystemOption`，修复 govulncheck 与 Integration 两个 CI 任务的编译失败。

## [0.30.0] - 2026-09-15

v0.30.0 是 v0.29.0 之后的 **MINOR 启用与稳定性收口版本**：按 [v0.30 阶段路线图](docs/design/v0.30-roadmap.md)完成 P0–P2 共 7 项任务——接通分组 v2 部署开关并完成 MySQL / SQLite 真实服务验收、补齐路由 / outbox 可观测性与告警、收口管理台汇总性能与降级语义、迁移 runner 旧元数据表预检，以及分组日常操作与账务解释链路。**无 proto 变更、无新增数据库迁移、无新增必填配置**；唯一语义变化是 `/api/admin/summary` 分项失败由伪造零值改为 `null` + 状态字段（响应键稳定）。详见 [release-v0.30.0.md](docs/releases/release-v0.30.0.md)。

### Added

- 分阶段 SELECT / RPC 只读预检、部署配置断言，以及 MySQL / SQLite 真实服务验收；覆盖合同、三种结算模式、会话、撤权、Redis 故障和创建入口回退，并接入共享 nightly / release E2E。
- 路由 / outbox 可观测性：三个 owner 的积压 / 最老消息年龄 / 投递成功失败与扫描时间指标，权威 RPC 错误、准入 reason 与快照校验失败计数；九项 Prometheus 告警、Routing and Outbox Operations Grafana 看板与[可观测性 runbook](docs/runbooks/routing-observability-runbook.md)。
- 管理员只读接口 `GET /api/v1/admin/routing-access/{user}/available`：目标用户可用组目录，返回访问来源、有效倍率、价格来源 / 版本、结算模式与订阅覆盖（additive）。
- 管理台解释链路：新组启用条件检查、授权来源与有效价格解释、Token 页有效倍率与用户专属标识、调用日志 v2 冻结快照的扣费与分账解释。
- [v0.30 阶段路线图](docs/design/v0.30-roadmap.md)与脱敏生产运行基线，统一 P0 交付和后续 P1 状态；三份 P1 验收记录合并为 [p1-acceptance-2026-09-15](docs/runbooks/p1-acceptance-2026-09-15.md)。

### Fixed

- 补齐三种 Compose / Kubernetes 的分组 v2 开关与 identity / billing 的 channel 依赖；Lite / PostgreSQL relay 补齐订阅数据库连接，Lite 同时挂载共享数据库卷，避免合同权益被空内存仓库误判。
- ordered Responses 恢复时直接重新校验会话绑定组，避免较早候选覆盖或阻断仍有效的绑定路由。
- channel 的旧能力查询兼容 PostgreSQL BOOLEAN 与历史整数 enabled 字段。
- 迁移 runner 在 brownfield 标记和首个业务 DDL 前以事务探针预检 `schema_migrations` 写法，旧 `applied_at NOT NULL` 无默认值表在业务 DDL 前被阻断并给出可操作错误；`Status` 改为严格只读。
- 订阅 outbox 补齐错误回调，投递失败不再被静默丢弃。

### Changed

- 管理台汇总聚合下沉到 service 层受限并发编排（每请求 4 路、总预算 8 秒 / 分项 2 秒）；分项失败语义由伪造零值改为 `null` + `partial` / `sections` / `alerts_complete` 状态，前端区分「暂无数据」与「数据暂不可用」；同负载 P95 380.5ms → 109.3ms。

## [0.29.0] - 2026-09-13

v0.29.0 是 v0.28.1 之后的 **MINOR 路由分组重设计版本**：交付分组重设计 v2 全部阶段（A–F），把分组从散落各处的字符串升级为有稳定 ID、生命周期、资源成员和使用权限的路由分组实体，并交付订阅合约、按组结算模式、有序候选组和用户专属倍率；配套修复一轮跨服务审查问题。全部能力默认关闭（新代码 + 旧行为），proto additive，三方言新增迁移 `092`–`100`（全部 additive）。详见 [release-v0.29.0.md](docs/releases/release-v0.29.0.md)。

### Added

- 路由分组实体（`routing_groups`）及 channel/account 成员关系，稳定 ID、生命周期、资格模式与 revision；随既有 CSV 配置双写回填（迁移 `092`）。
- 用户路由资格与 Key 选组分离：默认组 + 显式授权组（含来源与有效期）；管理台分组列表与显式新建分组（`POST /api/v1/admin/routing-groups`，新建组固定停用）。
- billing 请求快照：reservation 冻结价格与路由上下文，`LedgerEntry` 记录 `routing_group_id/key` 与 `request_snapshot_hash/json` 证据（迁移 `093`，开关默认关）。
- identity 路由事实：用户与 Token 携带默认组、授权与 revision，鉴权返回 `routing_context_version=2`；`common.v1` 新增 `ResolvedRoutingContext` / `RoutingSubjectFacts` / `UserRoutingGroupGrant`（迁移 `094`，默认关）。
- Token `inherit` / `fixed` 组模式与多组授权；授权与生命周期变更经 `routing_change_outbox` 投递（迁移 `095`，默认关）。
- 订阅合约：套餐声明覆盖组与访问权益，订阅冻结购买时合同快照，权益版本化、到期按来源撤销（迁移 `096`，默认关）。
- 按组计费策略：`routing_billing_policies` 版本化价格/模式，支持 `wallet_only` / `subscription_first` / `subscription_only` 结算模式（迁移 `097`，默认关）。
- 有序候选组（ordered/Auto）：Token 显式有序组列表，前置组无资源才切换，绑定失效不静默漂移（迁移 `098`，默认关）。
- 用户专属组倍率（heads + history，迁移 `099`）与组成员关系 priority/weight 覆盖（迁移 `100`），均默认关。
- 路由分组运维 runbook（`docs/runbooks/routing-groups-runbook.md`）：迁移核对、逐阶段开关启用、验证与回退。
- `scripts/test-deploy-update.py`：deploy 参数校验回归测试。

### Fixed

- relay 有序路由把非 NotFound 的组读取错误当作组不存在静默穿透；现在仅 NotFound 穿透，真实错误中止尝试。
- channel `HasRoutingCandidates` 在注册表读取失败时放宽访问、并吞掉非 NotFound 探测错误；注册表拒绝不再放宽，意外错误向上传播。
- billing 订阅覆盖判定与 reserve 语义不一致（未滚动窗口 + 最宽松限额）；统一为滚动窗口 + 最严格限额。
- 无订阅的钱包用户查询组价格误报 `ErrSubscriptionNotFound`；现在回落到钱包价格。
- 订阅购买事务在事务连接外读取 plan / group / billing policy，单连接 SQLite 死锁；新增 `GetPlanByIDInTx` / `GetGroupByIDInTx` / policy `GetInTx` 把读取留在事务内。
- identity v2 默认组命令改写 migration 授权，把临时/订阅访问变成永久访问；现在只改偏好。
- web 有序组选择器丢弃不可用候选导致序号静默重排；管理台覆盖解析拒绝小数优先级/权重。
- `deploy-update.sh` 在参数校验前部分部署靠前服务；现在任何构建/远程调用前校验完整服务列表。
- 跨服务 schema 路由数据清点发现的问题；文档链接门禁拒绝仓外 Markdown 链接。


## [0.28.1] - 2026-09-11

v0.28.1 是 v0.28.0 之后的 **PATCH 修复版本**：修复 v0.28.0 引入的模型健康监测在**线上主流量路径上从未生效**的问题——订阅适配器（hybrid adaptor）路径整体替换了 RetryExecutor，却只记录账号维度健康、遗漏模型维度，导致管理台"模型健康"页面自 v0.28.0 上线起一直为空、`model_health_states` 始终 0 行。无 proto 变更、无数据库迁移、无新增配置项，不改变路由与计费决策。详见 [release-v0.28.1.md](docs/releases/release-v0.28.1.md)。

### Fixed

- 订阅适配器路径补齐模型维度健康记录：每次真实上游尝试记录一条样本，以 `upstreamAttempted` 守卫，本地准入失败（并发 / RPM / 会话窗口 / 凭据解析）不写入。
- 新增 `RecordSubscriptionModelHealth`，把来源命名空间显式钉在 `subscription`，避免未投影的账号 ID 被误记为 `channel/<id>` 幽灵行；与既有路径共享同一套健康分类策略。
- 上游状态码重新包成 typed `RetryableError`，使共享分类策略能识别 5xx / 429 并拒绝把 4xx 客户端错误计为模型故障。
- 异步模型健康队列的失败日志从 `Debug` 提升为采样 `Warn`（每 100 次一条），panic 恢复分支同样上报；此前线上 `LOG_LEVEL=info` 下整条记录链路可"全死但零信号"。

## [0.28.0] - 2026-09-10

v0.28.0 是 v0.27.0 之后的 **MINOR 模型可观测性版本**：新增按来源与上游模型粒度的被动模型健康监测与管理台看板，修复多轮 `/v1/responses` Websocket 连接按累计 usage 重复计费的问题，并把 404 模型不可用判定收窄到 API 形状响应体。proto additive（`channel.v1` 新增 `RecordModelHealth` / `ListModelHealth`）；MySQL / SQLite / PostgreSQL 三方言新增迁移 `091`；无新增必填配置，不改变路由与计费决策。详见 [release-v0.28.0.md](docs/releases/release-v0.28.0.md)。

## [0.27.0] - 2026-09-10

v0.27.0 是 v0.26.6 之后的 **MINOR Lite 部署与账务审计版本**：修复 SQLite Lite 结算自等待和方言 schema 缺口，新增空环境 Quickstart / smoke / 脱敏演示与只读历史 usage 审计工具，固化 canonical charge 门禁的 float64 与 PromptExclusive 口径，并升级安全依赖。无公共 API / proto 变更；MySQL 无新增迁移，SQLite / PostgreSQL 包含方言迁移 `011` 与 `090`。详见 [release-v0.27.0.md](docs/releases/release-v0.27.0.md)。

### Added

- 新增 Lite 从 clone 到首个 Relay 请求的 Quickstart、空环境 smoke、脱敏截图和操作演示；初始管理员密码写入卷内 0600 私有文件。
- 新增 `scripts/reconcile/history-audit` 只读审计命令，基于三表 SELECT 输出确定性 JSON / CSV，不提供写入或冲正路径。
- SQLite / PostgreSQL 新增 `011` 渠道字段补齐迁移和 `090` 账务时间类型修复迁移；旧行数据在升级中保留。
- 新增 LLM 计费讲解与 Chat / Responses / Messages 协议转换指南。

### Fixed

- 修复 SQLite 单连接结算事务的自等待：账户、订阅组和定价读取改为事务绑定，动态定价在占用连接前加载；钱包与订阅双轨结算通过真实 SQLite 回归。
- 修复 Lite bootstrap 密码输出、数据卷权限、project 隔离和增量迁移路径。
- 修复 Lite 示例密钥留空后部署检查失败：仅为静态校验生成临时密钥，保留真实部署的必填约束。
- 修复 72h charge 门禁 SQL 的 DECIMAL 舍入和 legacy PromptExclusive 推导差异；冻结 K3 窗口复验 0/0，配置-only 回滚演练双向通过。
- 升级 gRPC / x/net 修复 CVE-2026-84445，并移除 Lite 示例中的确定性加密密钥。

### Changed

- K3 精确订阅来源 canonical charge 维持不变；GLM-5.3 扩面与全量 charge 经书面决策顺延到后续版本。
- Lite `.env` 示例要求部署者生成唯一 `CHANNEL_ENCRYPTION_KEY`，浏览器跨域默认拒绝。
- 升级 `hono`、`js-yaml`、`@vitest/mocker` 与相关前端传递依赖。

## [0.26.6] - 2026-09-06

v0.26.6 是 v0.26.5 之后的 **PATCH 计费与生产可靠性修复版本**：canonical charge 新增按
订阅账号与上游模型精确匹配、默认 fail-close 的白名单，Responses 上游 4xx 不再统一误报
502，Compose 在数据库 readiness 后再启动 admin，并升级 Go/Web 安全依赖。无公共 API /
proto 变更、无新增数据库迁移；新增可选配置
`BILLING_CANONICAL_USAGE_CHARGE_ALLOWLIST`。详见
[release-v0.26.6.md](docs/releases/release-v0.26.6.md)。

### Fixed

- canonical charge allowlist 缺失、为空或非法时回退 Observe，精确限制订阅账号与上游模型；
  reservation 提交路径补齐来源回填。
- 修复 billing/log 毫秒与整秒窗口边界、双轨 ledger 对账误报，并增加固定 72 小时 charge
  验收脚本。
- 修复 Responses 确定性上游 4xx 被统一改写为 502，补充 413/415/422、fallback 和脱敏日志
  状态矩阵。
- 修复 Compose 重建时 `admin-api` 抢在数据库就绪前启动，导致订阅与系统选项能力持续 501。
- 升级命中安全告警的前端传递依赖。

### Changed

- 升级 `google.golang.org/grpc`、`golang.org/x/crypto`、`fast-uri` 与 `qs`。
- 48 小时 canonical observe 已通过，K3 精确订阅来源进入固定 72 小时有限 charge 观察；
  v0.26.6 tag 不触发当前生产 Relay/billing 容器重启。

## [0.26.5] - 2026-09-02

v0.26.5 是 v0.26.4 之后的 **PATCH Relay 计费归因修复版本**：修复 legacy `/v1/responses` 与显式 OneAPI 渠道成功结算缺失 `source_kind` / `upstream_model_id` 的问题，使 canonical usage observe 记录可还原实际上游来源和定价模型；同时修正 `docs(release)` 提交被 commit-body 门禁误报的 CI 规则。无公共 API / proto 变更、无新增数据库迁移、无新增配置项。详见 [release-v0.26.5.md](docs/releases/release-v0.26.5.md)。

### Fixed

- 修复 legacy Responses 普通、流式、fallback 与 previous-response stored-route 成功结算未应用渠道来源字段，导致 canonical observe 的 `source_kind` / `upstream_model_id` 覆盖率不足。
- 修复 OneAPI 显式渠道成功结算未写入 `source_kind=channel` 和渠道上游模型的问题。
- 修正 commit-body 检查规则，使已文档化的 `docs(release)` 平凡提交豁免与仓库规范一致。

### Changed

- Responses / OneAPI 成功记录现在持久化实际渠道来源与上游定价模型；Token、价格、扣费模式、路由和对外响应不变。

## [0.26.4] - 2026-09-01

v0.26.4 是 v0.26.3 之后的 **PATCH 控制台性能修复版本**：消除 `/dashboard`、`/usage`、`/admin/logs` 等页面约 1 秒的打开延时——哈希静态资源改为一年 immutable 缓存并启用 gzip，charts 依赖隔离到图表页按需加载，导航悬停预取路由模块，账户查询跨组件复用并修复跨账号缓存与旧角色闪现问题；新增迁移 089（Dashboard 聚合联合索引）。无公共 API / proto 变更。详见 [release-v0.26.4.md](docs/releases/release-v0.26.4.md)。

### Added

- 迁移 089：`billing_ledgers` 新增 `(user_id, type, created_at)` 联合索引，加速用户 Dashboard consume 聚合（MySQL / PostgreSQL / SQLite）。

### Fixed

- 修复控制台页面每次打开约 1 秒的延时：懒加载页面先下载 JS 才发 API、charts 公共包被非图表页面预加载、哈希资源无长期缓存且无压缩、导航与页面重复请求账户接口。
- 修复 `AdminRoute` 刷新时信任 `localStorage.userRole`，可能短暂放行旧角色进入管理页面的问题。
- 修复登录/退出后 React Query 缓存残留，可能短暂显示上一用户数据的问题。

### Changed

- `/assets/*` 返回 `public, max-age=31536000, immutable`，文本资源按 `Accept-Encoding` 协商 gzip（尊重 `q=0` 与 `Range`，WOFF2 不压缩，404 不加长缓存，空文件输出合法空 gzip 流）；HTML 保持禁缓存。
- 侧边栏链接悬停/聚焦时预取目标路由模块；导航栏、Dashboard、个人资料、充值、兑换共用账户查询缓存（用户信息 5 分钟、账户概览 30 秒）。

## [0.26.3] - 2026-09-01

v0.26.3 是替代未完成发布的 v0.26.2 的 **PATCH Relay 路由、双语界面与发布门禁修复版本**：完整包含 v0.26.2 的模型路由和界面修复，并同步生成 API 类型、兼容中英文 Playwright 定位器，使 Release E2E 门禁可通过。无公共 API / proto 变更、无数据库迁移。详见 [release-v0.26.3.md](docs/releases/release-v0.26.3.md)。

### Fixed

- 修复模型路由大小写不一致、客户端 `[1M]` 标记泄漏，以及渠道显式 `model_mapping` 被 `upstream_model_id` 覆盖的问题。
- 修复 Web 中英文切换不完整、动态文案粘连及法律页面未翻译的问题。
- 修复生成 API 类型未同步导致的 CI 一致性失败，以及本地化无障碍名称导致的 Release Playwright 冒烟测试失败。

### Changed

- v0.26.3 替代未产出完整 GitHub Release 和多架构镜像的 v0.26.2；升级和部署应直接使用 v0.26.3。
- 管理端 Playwright 定位器同时匹配中英文可访问名称，Web API 类型包含完整 canonical usage 字段。

## [0.26.2] - 2026-08-31

v0.26.2 是 v0.26.1 之后的 **PATCH Relay 路由与 Web 界面修复版本**：统一模型标识处理，恢复显式渠道模型映射优先级，并同步中英文界面文案。无公共 API / proto 变更、无数据库迁移。详见 [release-v0.26.2.md](docs/releases/release-v0.26.2.md)。

### Fixed

- 修复模型路由大小写不一致和客户端 `[1M]` 标记泄漏到路由、计费及上游请求的问题。
- 修复渠道显式 `model_mapping` 被 `upstream_model_id` 覆盖的问题。
- 修复 Web 管理端和用户端中英文切换不完整、动态文案粘连及法律页面未翻译的问题。

### Changed

- 模型精确映射、白名单、能力检查、重试和 sticky 路由统一使用大小写不敏感的标识匹配。
- 前端共享翻译目录增加占位符插值和完整英文法律文案。

## [0.26.1] - 2026-08-31

v0.26.1 是 v0.26.0 之后的 **PATCH 工具链与仓库现代化版本**：统一 Go 1.27 工具链与代码风格，升级兼容依赖，修复 middleware 测试 goroutine 清理，并携带最新 executor observation 文档。无公共 API / proto 变更、无数据库迁移。详见 [release-v0.26.1.md](docs/releases/release-v0.26.1.md)。

### Fixed

- 修复 middleware idempotency 测试的 goroutine 清理路径。

### Changed

- 所有服务、Dockerfile、CI 和 Go module 统一使用 Go 1.27，采用 `any`、整数 range、`min` / `max` 和集合辅助函数。
- 更新运行时 / 依赖文档及 executor observation 的最新窗口记录。

## [0.26.0] - 2026-08-31

v0.26.0 是 v0.25.0 之后的 **MINOR 用量语义与计费审计版本**：分离 reported usage 与规范五桶计费值，增加 ambiguous 语义隔离、逐笔定价快照和管理端五桶审计展示，包含数据库迁移 `085`–`088`。详见 [release-v0.26.0.md](docs/releases/release-v0.26.0.md)。

### Added

- 新增五桶 usage envelope、reported / billable totals、解析状态、字段形状、候选成本和 usage semantic source blocks。
- 新增 `billing_pricing_snapshots` 定价证据表与 `pricing_config_hash`，并在管理端展示逐桶 token、单价、成本和快照信息。
- 新增 MySQL、PostgreSQL、SQLite 的 usage 语义与定价快照迁移 `085`–`088`。

### Fixed

- 修复通过 channel 类型猜测 prompt/cache 语义的问题，ambiguous usage 不再被算术关系静默解释。
- 修复 producer gate 配置不一致导致 canonical usage 证据链不完整的问题。

### Changed

- 新增 `legacy` / `observe` / `charge` canonical usage 模式和历史行“历史口径”展示；`088` 只增加定价证据，不改变当前计费金额。

## [0.25.0] - 2026-08-31

v0.25.0 是 v0.24.0 之后的 **MINOR 模型能力与定价注册版本**：增加模型输入 / 输出模态与 cache-read 定价，统一注册表价格为每 1M tokens，并补齐 `083`、`084` 数据库迁移和旧 MySQL 默认值兼容。详见 [release-v0.25.0.md](docs/releases/release-v0.25.0.md)。

### Added

- channel API、模型管理和导入导出新增输入 / 输出模态与 cache-read 定价字段。
- 新增 MySQL、PostgreSQL、SQLite 的模型模态和定价迁移 `083`、`084`。

### Fixed

- 将历史模型输入 / 输出价格从每 1K tokens 正确转换为每 1M tokens。
- 修复旧 MySQL 默认值兼容和 Web 上游成本 key 格式展示。

### Changed

- Web 模型管理、模态图标、用户定价页和上游成本页面同步新的注册表字段。

## [0.24.0] - 2026-08-31

v0.24.0 是 v0.23.3 之后的 **MINOR Web 体验与运营基础版本**：完成用户端与管理端的
可访问性设计重构，增加中英文界面、中国用户协议与隐私政策、注册显式同意和
可配置的运营主体信息。无数据库迁移、无公共 API / proto 破坏性变更，详见
[release-v0.24.0.md](docs/releases/release-v0.24.0.md)。

### Added

- 新增持久化中英文切换，用户端与管理端文案、日期和数字格式跟随 locale。
- 新增公开用户协议、隐私政策和注册显式同意；`admin-api` 支持配置并公示运营者名称、
  注册地址与隐私联系邮箱。
- 重建 Web 设计令牌、响应式导航、状态组件、登录 / Playground 流程和语义化图表。

### Fixed

- 英文注册页的协议同意文案、法律链接、校验错误和运营主体配置保持英文。

### Changed

- 刷新 Micro-One API 图标、字标、本地 Noto Sans SC 字体资产与授权记录。
- Anthropic native SSE 测试覆盖 `Edit` 工具跨多个 `input_json_delta` 的原样传递；
  无 relay 运行时变更。

## [0.23.3] - 2026-08-31

v0.23.3 是 v0.23.2 之后的 **PATCH 安全修复版本**：收紧服务间认证、上游网络访问、登录限流和 relay 编排器灰度凭证边界，并修复 CodeQL 报告的凭证配置风险。无数据库迁移、无公共 API / proto 破坏性变更，但升级前必须统一配置 `SERVICE_TOKEN` 并重新计算编排器 HMAC allowlist。详见 [release-v0.23.3.md](docs/releases/release-v0.23.3.md)。

### Fixed

- 内部 gRPC 服务统一校验 `SERVICE_TOKEN`，identity-service 增加跨副本 Redis 登录失败限流，入口代理地址改为按可信 CIDR 解析。
- 上游 provider 使用 SSRF 安全 transport，阻断私有 / 保留地址、代理绕过和不安全重定向。
- relay 编排器 allowlist 改为使用 `SERVICE_TOKEN` 作为密钥的 HMAC-SHA256 摘要，旧的普通 SHA-256 配置不再读取。
- Grafana 默认管理员密码改为显式必填，补齐部署清单中的内部令牌和代理边界配置，修复 CodeQL 凭证告警。

### Changed

- 内部部署与运维文档更新服务令牌、可信代理 CIDR、HMAC allowlist 和 fail-closed 运行约束。

## [0.24.0] - 2026-09-04

v0.24.0 是 v0.23.2 之后的 **MINOR Web 体验与运营基础版本**：完成用户端与管理端的
可访问性设计重构，增加中英文界面、中国用户协议与隐私政策、注册显式同意和
可配置的运营主体信息。无数据库迁移、无公共 API / proto 破坏性变更，详见
[release-v0.24.0.md](docs/releases/release-v0.24.0.md)。

### Added

- 新增持久化中英文切换，用户端与管理端文案、日期和数字格式跟随 locale。
- 新增公开用户协议、隐私政策和注册显式同意；`admin-api` 支持配置并公示运营者名称、
  注册地址与隐私联系邮箱。
- 重建 Web 设计令牌、响应式导航、状态组件、登录 / Playground 流程和语义化图表。

### Fixed

- 英文注册页的协议同意文案、法律链接、校验错误和运营主体配置保持英文。

### Changed

- 刷新 Micro-One API 图标、字标、本地 Noto Sans SC 字体资产与授权记录。
- Anthropic native SSE 测试覆盖 `Edit` 工具跨多个 `input_json_delta` 的原样传递；
  无 relay 运行时变更。

## [0.23.2] - 2026-08-27

v0.23.2 是 v0.23.1 之后的 **PATCH 协议兼容与灰度可靠性版本**：修复 Responses 经 Anthropic
API-key 渠道时的本地 502，补齐流式 executor 观察和失败边界，并发布受控 Relay Playground。
无数据库迁移、无公共 API / proto 破坏性变更。详见
[release-v0.23.2.md](docs/releases/release-v0.23.2.md)。

### Added

- staged executor 覆盖流式 Responses、Anthropic Messages 和 Chat Completions，补齐终态感知的
  quota 结算、retry / failover 与按执行路径分组的 Prometheus 指标。
- 新增内存态凭证、模型发现、SSE 解析、取消和请求检查能力的 Relay Playground。

### Fixed

- Anthropic API-key adaptor 支持 Responses 请求、非流式响应和 SSE 双向转换，不再在请求发往
  StepFun 前以 unsupported-format 本地失败并映射为 502。
- post-forward 失败不再触发重复上游调用；协议能力 retry 限定到 Responses；流消费者取消可终止
  chunk 投递；生产 CORS 默认 fail closed。
- 修复 Playground 上线后的重复 CORS 响应头、raw-request 路由与客户端错误映射问题。

### Changed

- relay gRPC 地址可通过可选 `RELAY_GRPC_ADDR` 覆盖；未配置时保持原默认值。
- 新增 executor 7 天观察手册，记录生产回滚、根因、修复 canary 与新旧路径判定口径。

## [0.23.1] - 2026-08-24

v0.23.1 是 v0.23.0 之后的 **PATCH 可靠性与安全修复版本**：隔离单模型上游故障，避免 retry 放大渠道级熔断；阻断请求凭证进入用量日志；并校验 `/models` 健康探测响应。无数据库迁移、无公共 API / proto 破坏性变更。详见 [release-v0.23.1.md](docs/releases/release-v0.23.1.md)。

### Fixed

- 同一请求同一来源的 retry 健康结果合并结算；模型无健康节点不再污染渠道级熔断，也不再重复减少选择器 `inflight`。
- transport-neutral executor 的用量日志仅接收安全请求元数据，敏感请求 headers、body 和 bearer token 不再进入日志边界（CodeQL #277）。
- monitor-worker 拒绝 HTML 200、缺字段或错误字段类型的 `/models` 响应，记录为 `invalid_response`。

## [0.23.0] - 2026-08-24

v0.23.0 是 v0.22.5 之后的 **MINOR 执行边界与灰度能力版本**：新增默认关闭、token allowlist 保护的 Chat Completions 非流式 executor staging 路径，补齐 transport-neutral 端口、adaptor registry、failover 结算和失败矩阵，并修复成本图表标签重叠。无数据库迁移、无公共 API / proto 破坏性变更。详见 [release-v0.23.0.md](docs/releases/release-v0.23.0.md)。

### Added

- 新增 relay executor transport-neutral 端口、adaptor registry 和按 SHA-256 bearer token allowlist 控制的 staging 路径。
- 新增失败候选 Release、成功候选单次 Commit / Log、重试 request ID 隔离及默认关闭 / 一键回滚测试。

### Fixed

- 修复上游 executor 错误体直接透传和 failover 结算边界问题。
- 修复管理后台成本图表标签重叠。

### Changed

- 新增 `RELAY_ORCHESTRATOR_ENABLED`、`RELAY_ORCHESTRATOR_TOKEN_SHA256` 配置，默认关闭且不保存原始 token。

## [0.22.5] - 2026-08-22

v0.22.5 是 v0.22.4 的 **PATCH 账务正确性与安全修复版本**：分离支付与执行核算口径，补齐订阅流量上游成本，为 channel 用量与 usage log 写入增加事务级幂等键，并修复 gosec / gitleaks 扫描阻塞项。包含向后兼容迁移 `080`-`082`。详见 [release-v0.22.5.md](docs/releases/release-v0.22.5.md)。

### Fixed

- 订阅账本不再与钱包余额直接比较；上游成本按请求固化，渠道对账同时核对用量与成本。
- channel 用量以 billing reservation 为幂等键，claim 与计数更新同事务提交，重试不再重复累加。
- usage log 以 `user_id + request_id` 为幂等键，claim 与日志写入同事务提交，历史 consume 日志已回填 claim。
- gosec G705 误报的 SSE passthrough 获得精确 suppression；gitleaks 命中的测试合成密钥改为显式占位符并保留历史 fingerprint。

## [0.22.4] - 2026-08-22

v0.22.4 是 v0.22.3 的 **PATCH 生产修复版本**：修复订阅零余额误扣、Anthropic 工具调用丢失、Responses 回退缓存 Token 丢失，并将订阅续费入口改为日期时间选择器。包含一次向后兼容的数据库迁移 `079`（新增 `balance_amount` 并双写兼容旧列），RPC 新增 `balance_amount` 字段并保留旧字段别名。详见 [release-v0.22.4.md](docs/releases/release-v0.22.4.md)。

### Fixed

- 订阅覆盖金额不再经 float64 USD 向下取整，零余额订阅用户不再被误判为余额不足；无限订阅显式表达为无上限。
- `/v1/messages` 经 adaptor 管线保留 OpenAI 兼容渠道的工具调用增量，Anthropic 工具调用不再被流式桥接丢弃。
- Responses 转 Chat 回退保留 prompt 缓存明细并合并流式 usage，Codex 用量日志不再把缓存命中记录为 0。
- 管理后台订阅续费由原始 Unix 时间戳 `prompt` 改为原生日期时间选择器。

## [0.22.3] - 2026-08-21

v0.22.3 是 v0.22.2 的 **PATCH 生产修复版本**：修复 billing 价格键大小写不一致、CC Switch / Claude 模型探测与流式兼容，以及上游敏感词策略拒绝误触发渠道熔断的问题。详见
[release-v0.22.3.md](docs/releases/release-v0.22.3.md)。

### Fixed

- billing 价格、倍率和三级上游价格键统一大小写归一化，避免静默回退默认倍率。
- CC Switch / Claude 模型鉴权、模型可见性、Token 导入和 SSE 流式响应兼容性。
- `sensitive_words_detected` 不再作为渠道基础设施失败计入健康熔断。

## [0.22.2] - 2026-08-21

v0.22.2 是 v0.22.1 的 **PATCH 兼容性修复版本**：适配 Kimi K3 对聊天请求参数和输出 token 字段的限制，修复 Kimi K3 调用持续返回参数错误的问题。详见
[release-v0.22.2.md](docs/releases/release-v0.22.2.md)。

### Fixed

- Kimi K3 请求移除不支持的固定采样参数，并将 `max_tokens` 规范化为 `max_completion_tokens`。

## [0.22.1] - 2026-08-21

v0.22.1 是 v0.22.0 的 **PATCH 安全修复版本**：阻断 OAuth adaptor 对私有/保留
地址的 SSRF 请求，并为 adaptor JSON 响应补充 `nosniff` 防护。详见
[release-v0.22.1.md](docs/releases/release-v0.22.1.md)。

### Fixed

- 在 OAuth adaptor 发起 outbound call 前校验最终上游 URL，拒绝私有和保留地址。
- 为 adaptor JSON 响应设置 `X-Content-Type-Options: nosniff`。

## [0.22.0] - 2026-08-19

v0.22.0 是 v0.21.0 之后的 **MINOR 安全与可靠性版本**：完成渠道凭证加密写入与存量迁移、持久化服务 fail-fast、OpenAPI/前端契约门禁、批量映射与批量删除完整性、请求体分级限制和前端错误兜底；无 API/proto 破坏性变更、无自动数据库 schema 迁移。详见 [release-v0.22.0.md](docs/releases/release-v0.22.0.md)。

### Added

- 新增 `channel-credentials` dry-run / apply 工具，迁移输出只包含计数与记录 ID。
- 新增 OpenAPI 生成校验、前端生成类型漂移校验和 Relay 执行边界 ADR。

### Fixed

- 禁止渠道凭证因缺少密钥而回退写入明文；channel / identity 持久化仓储缺少 DSN 时 fail-fast。
- 修复渠道模型映射 N+1、禁用渠道批量删除静默遗漏、请求体超限语义和前端通知/路由错误兜底问题。

### Changed

- 持久化 channel-service 必须配置 16/24/32 字节 `CHANNEL_ENCRYPTION_KEY`；升级已有环境前需按发布说明完成存量凭证迁移。

## [0.21.0] - 2026-08-18

v0.21.0 是 v0.20.5 之后的 **阶段收尾版本**：完成 v0.21 路线图定义的资金安全验证、真实 MySQL / PostgreSQL migration smoke、Release E2E 门禁和 P3-0 观察基线闭环。**无 API 破坏性变更、无新增数据库迁移、无 proto / 应用配置变更、无新增运行时功能**。详见 [release-v0.21.0.md](docs/releases/release-v0.21.0.md)。

### Added

- **v0.21 阶段验收记录**：固化首个结算周期对账、MySQL / PostgreSQL migration smoke、真实 Release E2E 和 P3-0 观察基线的验证结论。
- **触发式治理边界**：明确手动分区 DDL、热点文件拆分和 P3 五大议题不作为本版本前置，继续按路线图触发条件管理。

### Changed

- **发布文档状态**：路线图更新为阶段完成并进入 v0.21.0 发布收尾；发布说明补充兼容性、升级步骤和验证证据。

## [0.20.5] - 2026-08-18

v0.20.5 是 v0.20.4 之后的 **PATCH 生产稳定性版本**（4 个提交，`254970a` → `e219741`）：Responses → Chat Completions fallback 改用共享协议转换器，修复 Codex / DeepSeek 工具历史中的并行调用、乱序输出、孤儿输出与中断调用导致上游 400 的问题；管理后台修复 proto3 `omitempty` 造成禁用模型状态显示 `undefined` 的问题；release 工作流在镜像和 GitHub Release 发布前强制执行与 nightly 共用的 compose E2E + Playwright admin smoke。**无 API 破坏性变更、无数据库迁移、无 proto/应用配置变更**。受影响范围：relay-gateway、admin 前端 `web/dist`、release / nightly workflow 与执行文档。详见 [release-v0.20.5.md](docs/releases/release-v0.20.5.md)。

### Fixed

- **Responses fallback 工具历史**：fallback 改用 `internal/apicompat` 共享转换器，合并并行 tool calls、重排 tool outputs、附加 reasoning，并过滤中断调用与孤儿输出；空 input 保留显式空 user message，复杂 Codex / DeepSeek 历史不再被上游 400 拒绝。
- **管理后台禁用模型显示**：`listModels` / `getModel` 将 proto3 `omitempty` 省略的 `status=0` 归一化为禁用状态，列表、详情与启停操作不再显示 `undefined`。

### Changed

- **release 发布门禁**：新增 reusable `e2e.yml`，nightly 与 release 共用 compose E2E + Playwright admin smoke；release 先在目标 tag 上执行 E2E，失败即阻断镜像推送与 GitHub Release，并保留失败工件上传。

### Added

- **发布与观测证据**：记录 nightly E2E 连续 5 / 5 达标与 reusable workflow 远端验证；核实 Prometheus retention 健康并闭环 Grafana 只读凭据，补齐 2026Q3 P3 基线数据质量结论。

## [0.20.4] - 2026-08-16

v0.20.4 是 v0.20.3 之后的 **PATCH 生产稳定性版本**（7 个提交，`3ea0a6f` → `d96b3c0`）：修复路由死端以 `codes.Unknown` 穿越 gRPC 后被 relay 侧 circuit breaker 计为失败，导致 channel-service 整体熔断且无法自愈的生产事故；手动 ledger / logs 分区脚本增加 schema 治理、迁移 `078` 与 claim 覆盖硬前置检查；nightly E2E 等待 committed list query 消除 export 竞态，并沉淀 2026Q3 P3 观察基线。**无 API 破坏性变更、无数据库迁移、无 proto/应用配置变更**。受影响范围：relay-gateway、运维侧手动分区 SQL 与 nightly E2E。详见 [release-v0.20.4.md](docs/releases/release-v0.20.4.md)。

### Fixed

- **relay 路由死端与熔断语义**：`CHANNEL_NOT_FOUND` / `ROUTE_DEAD_END` 分别映射 gRPC `NotFound` / `FailedPrecondition`，不再计入 channel-service circuit breaker 或被当作可重试 `Unknown`；HTTP / Anthropic 边界保持路由死端 503，真实传输失败仍触发保护。
- **手动分区前置守卫**：ledger 脚本先校验迁移治理、`078` applied 与 ledger → claim 零缺失；logs 脚本校验 schema 迁移治理，任一条件不满足即中止。
- **admin export E2E 竞态**：等待同源 committed users list query 后再触发导出，避免 React Router 异步提交期间旧 handler 发出缺失筛选的请求。

### Added

- **2026Q3 P3 观察基线**：建立入口延迟、429/502、熔断与 dedupe claim 覆盖快照，并登记 Prometheus 保留窗口、Grafana 凭据与 counter 缺口；P3 议题维持触发式准入。

## [0.20.3] - 2026-08-15

v0.20.3 是 v0.20.2 之后的 **PATCH 质量门禁版本**（7 个提交，`c366dd9` → `a338a1c`）：CI 新增真实 MySQL / Postgres migration smoke（fresh、repeat no-op、状态审计、失败注入）；修复 compose MySQL healthcheck 过早 healthy 与 admin users export E2E 异步提交竞态；建立 P3-0 季度观察基线并补充延迟分位数、429/502 与熔断面板。**无 API 破坏性变更、无数据库迁移、无 proto/应用配置变更、无服务运行时代码变更**。详见 [release-v0.20.3.md](docs/releases/release-v0.20.3.md)。

### Added

- **迁移质量门禁**：CI 新增 MySQL / Postgres service-container migration smoke，`Makefile` 暴露对应 target，脚本验证 fresh apply、repeat no-op、状态审计与无效 SQL 失败注入。
- **P3-0 观察基线**：新增季度基线模板；Grafana relay-gateway dashboard 增加 P50/P95/P99 延迟、429/502 比例与熔断状态 / trips 面板。

### Fixed

- **compose MySQL readiness**：healthcheck 强制 `127.0.0.1` TCP ping，避免 entrypoint 临时 Unix socket 导致 migrate one-shot 启动竞态。
- **admin export E2E 竞态**：等待 React Router committed filter 与实际导出请求，不再依据早期 URL 状态间接断言，nightly 恢复双 suite 成功。

## [0.20.2] - 2026-08-14

v0.20.2 是 v0.20.1 之后的 **PATCH 补强版本**（5 个提交，`3cde415` → `538f80e`）：管理后台新增「上游成本」页面，支持按渠道 / 订阅账号 / 全局裸模型配置每 1M tokens 的上游采购价、缓存读取价格与 legacy 键迁移；对账脚本新增 ledger ↔ dedupe claim 双向覆盖检查，迁移窗口孤儿账本不再静默漏检。**无 API 破坏性变更、无数据库迁移、无 proto/配置变更**。受影响范围：admin-api（含管理前端 web/dist）与运维侧对账工具。详见 [release-v0.20.2.md](docs/releases/release-v0.20.2.md)。

### Added

- **管理后台上游成本**：新增 `/admin/upstream-costs` 页面与导航/总览入口，支持新增、编辑、删除、legacy 键 dry-run 预览与确认迁移；上游成本条目新增 `cache_read_price` 并预留 5m/1h 缓存创建价格。
- **对账守护**：`scripts/reconcile/checks.go` 新增 `checkClaimCoverage`，双向校验 `billing_ledgers` 与 `billing_ledger_dedupe_claims` 覆盖完整性，孤儿 ledger/claim 均判失败。

### Fixed

- **上游成本可选价格语义**：通过 `*_set` 标记区分「未发送」与「显式清空」；服务端拒绝负 input/output/cache 价格；迁移结果返回实际 `executed` 数量并正确计入目标键已存在的 `skipped` 项。

## [0.20.1] - 2026-08-14

v0.20.1 是 v0.20.0 之后的 **PATCH 修复版本**（2 个提交，`5c89752` → `64a6ed6`）：升级管理前端传递依赖 nanoid 3.3.17 → 3.3.18 修复 CVE-2026-67213（随机 ID 生成死循环 DoS，nanoid 仅存在于构建期工具链、不进入运行时 bundle）；将 v0.19–v0.20 执行记录归档并确立 v0.21 路线图为唯一规划入口。**无 API 破坏性变更、无数据库迁移、无 proto/配置变更、无运行时行为变化**，服务端无需重新部署。详见 [release-v0.20.1.md](docs/releases/release-v0.20.1.md)。

### Fixed

- **web(nanoid)**：postcss 传递依赖 nanoid 3.3.17 → 3.3.18，修复 CVE-2026-67213 无限循环 DoS（代码扫描告警）；lockfile 根包 `engines` 同步为 `node >=24 <25`（对齐 `web/.nvmrc`）。

### Changed

- **docs**：新增 `docs/design/v0.19-v0.20-execution-record.md`（归档）与 `docs/design/v0.21-roadmap.md`（唯一规划入口），`docs/README.md` / `docs/TODO.md` 精简指向。

## [0.20.0] - 2026-08-14

v0.20.0 是 v0.19.1 之后的 **MINOR 功能版本**（10 个提交，`47e619e` → `79108d5`）：接通 relay-gateway HTTP 入口请求 / 延迟指标（`NewHTTPMetricsMiddleware` 挂载最外层、路径低基数归一）；为 RANGE 分区后的 `billing_ledgers` 新增非分区全局 dedupe claim 表（迁移 `078`，同事务原子裁决并发资金写，修复分区边界表达式 / 分区名比较 / 财务分区误自动 DROP）；修复 admin 表格 URL 筛选快速连续变更的 stale-closure 竞态；修复 nightly compose E2E / Playwright smoke（卷路径、locators、pb.go 生成、SERVICE_TOKEN）。**无 API 破坏性变更，包含数据库迁移 `078`**。受影响服务：relay-gateway、billing-service、log-service、admin-api（含前端）。详见 [release-v0.20.0.md](docs/releases/release-v0.20.0.md)。

### Added

- **Relay HTTP 入口指标**：`platform/middleware.NewHTTPMetricsMiddleware` 挂载 relay-gateway 路由链最外层，记录最终 status、method、低基数 path 与延迟直方图；`/healthz` / `/metrics` 不计入。
- **分区安全账本幂等**：新增 `billing_ledger_dedupe_claims` 非分区全局 claim 表（迁移 `078`，含存量回填）；`CreateLedgerInTx` 同事务先 claim 后 insert，冲突统一映射 409。

### Fixed

- **分区维护**：`billing_ledgers`（`TO_DAYS`）与 `logs`（Unix epoch）按表选择边界表达式；修复 `2006-01` / `200601` 分区名格式比较；`pYYYYMM` 上界改为次月 1 日；财务账本分区不再被自动 DROP，归档需独立审批。
- **Admin 表格筛选竞态**：`useAdminTableState` 用 pending-issued ref 累积 URL 更新，外部 URL 变化才 resync；同步逻辑移入 effect 避免 react-hooks refs lint 违规；三组回归单测覆盖。
- **Nightly E2E**：prometheus/grafana 卷改仓库相对路径；smoke 对齐中文文案与新组件；upload-artifact v7；compose-e2e 生成 pb.go stubs；gRPC 调用附带 SERVICE_TOKEN。

### Changed

- billing-service `partition.tables` 配置字段 deprecated：旧值仍可解析，运行时忽略，只维护 `billing_ledgers`。

## [0.19.1] - 2026-08-13

v0.19.1 是 v0.19.0 之后的 **PATCH 工程收尾版本**（1 个提交，`23d6c8e`），落地 v0.19 路线图 P2 全部三项：工具链版本固定（`scripts/tool-versions.env` 唯一版本源，消除 `@latest` 漂移）、`make clean` 扩展 + 新增 `make verify` 聚合门禁 + compose/migrate 前置检查、热点文件拆分评估（维持触发式）。**不含任何生产代码变更、无 API/数据库/proto/配置变更、无运行时行为变化**，无需重新部署。详见 [release-v0.19.1.md](docs/releases/release-v0.19.1.md)。

### Added

- **工具链版本固定（P2.1）**：`scripts/tool-versions.env` 统一固定 buf v1.72.0 / wire v0.7.0 / gosec v2.28.0 / govulncheck v1.6.0 / gitleaks v8.30.1 / syft v1.51.0 / go-licenses v1.6.0，`Makefile include` 与 `security.yml source` 共用；`make init` 与全部 `security-*` 目标不再使用 `@latest`；新增 `make tools-upgrade-check`（只读对比 pinned vs latest）；前端 `web/.nvmrc`（24）+ `package.json engines >=24 <25`；策略文档 `docs/design/v0.19-toolchain-pinning.md`。
- **`make verify` 聚合门禁（P2.2）**：一键执行 unit / race / architecture / migration-check / frontend（lint/test/build），与 `ci.yml` PR 门禁对齐。
- **前置检查（P2.2）**：`compose-prereq`（docker + compose 文件，挂 `test-e2e` / `test-e2e-suite`）、`migrate-prereq`（`MIGRATIONS_DSN` / `SQL_DSN`，挂 `migrate` / `migrate-status`）。

### Changed

- **`make clean` 扩展（P2.2）**：新增根目录 ad-hoc 二进制 6 个、`test/e2e/e2e-test`、`coverage.out`、`web/test-results`、`web/playwright-report`、安全扫描报告文件；全部显式列出、幂等，不使用宽泛通配。


## [0.19.0] - 2026-08-12

v0.19.0 是 v0.18.4 之后的 **MINOR 稳定化版本**（4 个提交，`c0ddf36` → `27485b7`），主线为「兼容性守护 + 迁移治理 + 可发布性」：协议转换链路显式契约矩阵、迁移静态一致性门禁、CI integration/e2e 分层、基础设施包直接单测；唯一生产代码改动是 `platform/tracing` 的 OTLP 裸 `host:port/path` 路径归一化修复。**无 API 破坏性变更、无数据库迁移、无 proto 变更、无配置变更**，无强制重新部署需求。详见 [release-v0.19.0.md](docs/releases/release-v0.19.0.md)。

### Added

- **协议兼容性契约矩阵（P1.1）**：`internal/apicompat` + `internal/server` 以「注册表 + 覆盖断言」登记 Responses↔Anthropic / Chat↔Responses / WebSocket sticky 全部转换坐标，新增路径漏注册即测试失败；共享 fixture 覆盖全部三种 server-side web-search tool 变体；规则文档 `docs/design/v0.19-compat-matrix.md`。
- **迁移治理静态门禁（P1.2）**：`cmd/migrate-check` + `make migration-check`——新增重复数字前缀硬失败（历史重复 allowlist）、ownership.yaml 覆盖校验（补 `061` → billing）、`auto_mirror_from_prefix: "072"` 起 postgres/sqlite 逐字镜像强制；SQLite fresh + incremental 生命周期测试。
- **CI 测试分层（P1.3）**：`ci.yml` 新增 integration job（所有 `internal/integration` 每次 PR 运行）+ backend 挂钩 migration-check；新增 `nightly.yml`（compose e2e + Playwright admin smoke + 失败工件采集，`E2E_KEEP_ON_FAILURE` 保留容器供诊断）。
- **基础设施单测（P1.4）**：`platform/grpc/xgrpc`、`platform/grpc/resilience`、`platform/security/auth`（含 race 门禁纳入）、`platform/security/crypto`、`platform/tracing`、`pkg/timeout` 直接单测。

### Fixed

- **fix(platform/tracing)**：`normalizeOTLPEndpoint` 对裸 `host:port/path` endpoint 返回无前导斜杠的 path，导致 `otlptracehttp.WithURLPath` 拼出 malformed URL（platform-L3 回归家族）；现与带 scheme 分支行为一致。


## [0.18.4] - 2026-08-12

v0.18.3 之后的 **PATCH 修复版本**（1 个提交，`29e875d`），修复 admin 运营后台「高消耗渠道」排行把订阅账号流量误渲染为「已删除渠道」的问题，并为全部 Top-N 用量排行补上不依赖 SQL 返回顺序的确定性 quota 降序排序；前端概览页新增「高消耗订阅账号」排行卡片。**无 API 破坏性变更、无数据库迁移、无 proto 变更、无配置变更**。受影响服务为 admin-api（含管理前端 web/dist）。详见 [release-v0.18.4.md](docs/releases/release-v0.18.4.md)。

### Fixed

- **fix(admin): correct usage ranking dimensions and ordering（29e875d）**：订阅账号流量携带等于账号 id 的合成 `channel_id`，`AggregateUsageTopN("channel")` 单维度聚合时这些行混入渠道排行并被渲染为「已删除渠道」，还挤占 Top-N 名额；修复为按 `["channel", "subscription_account"]` 双维度请求（limit=0），在 service 层先剔除订阅账号行再截取 Top-N。同时修复 billing 仅在 bucket 数超过 limit 时才做 SQL Top-N、bucket 较少时行序不确定的问题——所有维度统一在 service 层按 quota 降序重排。影响 admin-api。

### Added

- **前端「高消耗订阅账号」排行卡片**：`OverviewPage` 新增 `top_subscription_accounts` 排行（cyan 配色，标签带平台标注），概览排行区从 4 列扩展为 5 列。影响 web/dist。


## [0.18.3] - 2026-08-12

v0.18.2 之后的 **PATCH 测试收口版本**（2 个提交，`a21970a` + 矩阵补齐），**不含任何生产代码变更，无运行时行为变化**：将发布后落在 develop 上的 Anthropic fallback tool 测试对齐（`a21970a`）收口进 tag，并补齐 fallback 路径的 web_search 兼容性最小矩阵（请求 history `web_search_call` 丢弃、非流式 blocks 丢弃、流式 blocks 丢弃 + 文本/终止事件不受干扰），与 apicompat 侧 OAuth 层用例一一对应。审查确认 `a21970a` 为纯测试对齐——fallback 与 OAuth 路径共用 `convertResponsesToAnthropicTools()`（be53c14 在该函数中跳过 web_search），「tools=2」为正确预期，且新断言方向是收紧而非放松。**无 API 变更、无数据库迁移、无 proto 变更、无配置变更**；生产运行 v0.18.2 的用户无需为本版重新部署。详见 [release-v0.18.3.md](docs/releases/release-v0.18.3.md)。

### Added

- **test(server): fallback web_search minimal compatibility matrix**：在 `internal/server/responses_anthropic_fallback_test.go` 新增三个用例，覆盖 fallback 边界的请求 history `web_search_call` 丢弃（`TestResponsesRequestToAnthropicBodySkipsWebSearchCallHistory`）、非流式 `server_tool_use`/`web_search_tool_result` blocks 静默丢弃（`TestAnthropicResponseToResponsesDropsServerToolBlocks`）、流式 blocks 丢弃且文本 delta 与 `response.completed`/`[DONE]` 终止事件不受干扰（`TestTransformAnthropicStreamDropsServerToolBlocks`）。无生产代码变更。

### Changed

- **test(server): align Anthropic fallback tool expectations（a21970a 收口）**：`TestResponsesRequestToAnthropicBodyNormalizesCodexTools` 预期 tools 数 3 → 2，新增显式断言 client tools（`exec_command`/`multi_agent_v1`）保留、`web_search` 跳过。与既有实现语义对齐，非掩盖实现偏差。

## [0.18.2] - 2026-08-12

v0.18.1 之后的 PATCH 修复版本（7 个提交，`759181f` → `8b40b63`），核心是修复 Kimi K3 等 Anthropic 兼容上游联网搜索导致 codex 端「Search results for query: …」文本无限粘连、多轮对话崩溃的 bug：完全静默丢弃 `server_tool_use` / `web_search_tool_result` content blocks（codex 不支持对应 output item 类型），并在 OAuth relay 路径（`ClaudeOAuthAdaptor`）的 `convertResponsesToAnthropicTools()` 中跳过 web_search tools——此前仅 fallback 路径剥离 tool 标识符，OAuth 路径仍触发上游服务端联网搜索。同时完成 v0.18 P4 可观测性闭环：`xgrpc.UnaryClientMetricsInterceptor` 接入全部 gRPC dial 点并在真实流量下回填 BASELINE；新增 relay 下游 gRPC 熔断器 `resilience` 配置段（env-gated 默认关闭，生产已开启）。**无 API 破坏性变更、无数据库迁移、无 proto 变更**。受影响服务为 relay-gateway、channel-service、identity-service、billing-service、monitor-worker。详见 [release-v0.18.2.md](docs/releases/release-v0.18.2.md)。

### Fixed

- **fix(apicompat): 修复 Kimi K3 web_search 文本粘连死循环（759181f / ddacd81 / be53c14 三递进提交）**：Kimi K3 等上游联网搜索返回 `server_tool_use` + `web_search_tool_result` blocks。ddacd81 将其从「转换为 codex 不支持的 `web_search_call` output items」改为完全静默丢弃（新增 `SkippingBlock` flag 保证跳过期间 delta/stop 不干扰已打开的 message/reasoning/function_call item 状态），流式 / 非流式 / 请求三方向完整处理；be53c14 根治 OAuth relay 路径——`ClaudeOAuthAdaptor` 此前把 web_search tools 以 `web_search_20250305` 原样转发触发上游服务端联网搜索，现与 fallback 路径一致地完全跳过。影响 relay-gateway（OAuth + fallback 路径）。
- **chore(security): gosec G101 误报标注（8b40b63）**：`ReasonTokenSubnetViolation = "TOKEN_SUBNET_VIOLATION"`（v0.18.1 引入）被 G101 硬编码凭证正则命中，实为错误码标签；按仓库惯例加 `#nosec` 标注，pre-push gosec 门禁通过。

### Added

- **feat(relay): 新增 resilience 配置段，env-gated 默认关闭（8f11028）**：relay-gateway 下游 gRPC 熔断器配置入口 `RELAY_RESILIENCE_ENABLED`（默认 false）/ `RELAY_RESILIENCE_TIMEOUT`（默认 3s）；启用后下游调用经 `ResilientClient` 包装并记录 `circuit_breaker_state`。默认关闭不改变行为。影响 relay-gateway。
- **feat(observability): v0.18 P4 可观测性闭环（445771a + 30ffb73）**：`xgrpc.UnaryClientMetricsInterceptor` 接入全部 gRPC dial 点（relay-gateway / channel / identity / billing / monitor / internal/data），纯计时无 I/O；生产真实流量回填 BASELINE（identity 2.7/6.9/9.6ms、channel 1.5/9.3/18.6ms、billing 1.0/20.9ms、log 0.6/4.8/21.9ms P50/P95/P99；commit async 31/60/92ms、reserve sync 8/40/48ms），无热路径回归。运维开启 relay resilience 后 `circuit_breaker_state` 4 下游 closed、24h trips=0。附 identity server/test 与 pkg/errors 历史 gofmt 漂移修复。影响 relay-gateway、channel-service、identity-service、billing-service、monitor-worker。


## [0.18.1] - 2026-08-11

v0.18.0 之后的 PATCH 修复版本（3 个提交，`e6c1673` → `0ebe48a`），修复两个影响生产可用性的缺陷并完成 v0.18 P2 工程卫生：（1）Token 创建默认配额 bug——前端仅发送 `{name}` 时 `unlimited_quota` 被解析为 `false`（bool 零值），Token 以永久耗尽状态写入、首次使用即被拒绝；（2）identity → relay 错误码链路映射错误——`ErrTokenExhausted` 映射为 gRPC `NotFound` → HTTP 401，误导客户端将有效但耗尽的 key 当作错误 key（修正后：耗尽 → 429、禁用 → 403、子网 → 403）；同时修复 MySQL `RowsAffected==0` 导致幂等更新误判 NotFound 的 DSN 边界（影响 10+ 调用点）、补齐 billing commit/reserve Prometheus Observe 与 admin-api gRPC 客户端延迟拦截器。**无 API 破坏性变更、无数据库迁移、无 proto 变更**。受影响服务为 identity-service、relay-gateway、admin-api、billing-service。详见 [release-v0.18.1.md](docs/releases/release-v0.18.1.md)。

### Fixed

- **fix(identity): token create defaults to unlimited + correct error-code mapping**：请求结构 `unlimited_quota` 改用 `*bool`（省略 → nil → 默认无限），新增 biz 守卫 `ErrTokenQuotaInvalid` 拒绝退化零配额 Token；全链路错误码修正：`exhausted → ResourceExhausted(429)`、`disabled → PermissionDenied(403)`、`subnet → PermissionDenied(403)`、`not found/expired → Unauthenticated(401)`；relay-gateway 5 个错误处理器补 `codes.Unauthenticated → 401`。影响 identity-service、relay-gateway。
- **fix(test): exclude network-bound integration tests from unit gate**：5 个 `*/internal/integration` 包绑定真实 TCP listener（需网络权限），在 CI sandbox 中 `bind: operation not permitted`；从 `test-unit` 排除、新增 `make test-integration`。同步修正 `TestRelayIntegration/DisabledToken` 断言（401 → 403）。

### Added

- **feat(observability): v0.18 P2 engineering hygiene (C2/C4/C5)**：C2 MySQL `withClientFoundRows` DSN helper（gorm + `*sql.DB` 双路径统一 matched-rows，修复 10+ 调用点幂等更新 false-NotFound）；C5 billing commit/reserve Prometheus Observe（sync/async 标签分离避免双重计数）+ `xgrpc.UnaryClientMetricsInterceptor` 接入 admin-api 三 dial；C4 分区触发阈值文档 + 运维手册（无代码变更）。影响 admin-api、billing-service 及全部 xdb 使用者。

## [0.18.0] - 2026-08-10

v0.17.1 之后的 MINOR 功能版本（4 个提交，`fd09278` → `636fdd4`），完成 v0.18 路线图 P0 并修复 P1 首周期发现：admin 资金写路径的请求级幂等（方案 B，DB 唯一键）。购买（`PurchaseSubscription`）与充值（`TopUpQuota`）的钱包扣款/充值 ledger 携带基于 `(user_id, request_id)` 的显式去重键，复用 `billing_ledgers.ledger_dedupe_key` 既有全局唯一索引作为闸门——并发同键重复请求整笔事务回滚，钱包绝不被扣两次（关闭 M6 已知边界 #1）。同时顺带修复存量 bug：购买扣款 ledger 回退到不含 user_id 的 legacy 键导致同一 group 的第二次购买（即使不同用户）唯一键冲突失败；并修复 P1 对账首周期（C6）发现的卡单检测误报（余额订单被当卡单）。**无数据库迁移、无新增配置项**；API additive（两份 proto 新增 `request_id` 字段）。受影响服务为 admin-api、billing-service（含前端购买流程）。详见 [release-v0.18.0.md](docs/releases/release-v0.18.0.md)。

### Added

- **feat(billing): v0.18 P0 request-level idempotency for admin money paths**：购买/充值 ledger 显式携带 `(user_id, request_id)` 去重键（`{action}:{user_id截断48}:{request_id≤100}`），复用 `ledger_dedupe_key` 全局唯一索引；并发同键第二次 INSERT 唯一约束冲突 → 整笔事务回滚，钱包不被扣两次。客户端发送 `Idempotency-Key` 头（与 relay 同协议），空键映射 `auto:{hex}`（legacy 兼容）；重复请求 → gRPC `AlreadyExists` → HTTP 409。前端购买流程携带 session 级 `Idempotency-Key`。新增 `ErrDuplicateRequest`、`make test-race` 覆盖 app/billing + app/admin。修复 legacy 去重键冲突 bug（同一 group 多用户可各自购买）。影响 admin-api、billing-service。

## [0.17.1] - 2026-08-10

v0.17.0 之后的 PATCH 版本（3 个提交），修复上游 SSE 流卡死导致连接泄漏的生产问题：新增滑动 idle 超时，活跃流不受影响，仅在上游连续 timeout 无字节时主动断开；收尾 P3 性能基线文档与 jsonx 最终决策（纯文档）；修复 TODO.md 相对路径错误导致的 CI markdown 链接检查失败。无 API 破坏性变更、无数据库迁移、无 proto 变更。受影响服务为 relay-gateway。详见 [release-v0.17.1.md](docs/releases/release-v0.17.1.md)。

### Fixed

- **fix(relay): bound stalled upstream SSE streams**：OpenAI / Anthropic / Azure / Gemini provider 的 streamClient 此前为裸 `&http.Client{}`（无超时），上游 SSE 响应 stall（建立连接后停止吐字节不断开）时 `io.Copy` 无限阻塞、仅靠 context deadline 兜底。新增 `stream_timeout.go`：ResponseHeaderTimeout 约束响应头等待，`streamIdleReadCloser` 实现滑动 idle 超时（有字节到达就重置，连续 timeout 无字节才断开），正常长流式响应不受影响；stall 断开时输出 warn 日志。影响 relay-gateway 流式路径。
- **fix(docs): correct P31 execution report link path in TODO.md**：`docs/TODO.md` 两处相对路径多写一层 `../`（`../../scripts/...` → `../scripts/...`），导致 `check-markdown-links.py` CI 检查失败。

### Changed

- **chore(p3): complete P3.1 amd64 baseline + P3.2 jsonx final decision**：P3.1 Linux/amd64 三版本基线复测（v0.16.0 vs develop，3×8min k6 全负载，chat P95 116.68ms vs 116.34ms 无回退）、P3.2 jsonx 决策（amd64 上 sonic 双向胜出，保留 pkg/jsonx 不回退），归档基准数据与 CPU profile。纯文档与基准数据，无代码逻辑变更。


## [0.17.0] - 2026-08-08

v0.16.0 之后的 MINOR 功能版本（14 个提交），完成 v0.17 路线图 P0（工程收尾）与 P1（运营闭环）两项交付并补齐发布门禁：修复两个前端依赖安全漏洞（nanoid CVE-2026-67213、js-yaml GHSA-5p4m-2wfm-xmqj，code-scanning #270/#269）、修复 Docker CI 的 9 服务 × 2 架构（18 job）矩阵、升级 CI 运行时与 CodeQL、加固 gross-profit 指标口径、统一 Grafana dashboard，并为 P3 性能基线与 jsonx 决策补充可复现证据。无 API 破坏性变更、无数据库迁移、无 proto 变更。详见 [release-v0.17.0.md](docs/releases/release-v0.17.0.md)。

### Added

- **chore(p1): complete v0.17 roadmap P1 — charge monitoring, reconciliation automation, forced-failure verification**：新增 cache-creation charge 监控告警规则 + 运行手册、`scripts/reconcile/` 一键对账（reconcile.sh / checks.go / 供应商账单模板）、发布后强制失败验证脚本（verify-forced-failure.sh + forced_failure_checks.go）与运行手册。影响 admin-api、relay-gateway、billing-service。
- **chore(p3): P3.1 baseline harness fixes + P3.2 jsonx benchmark evidence**：k6-baseline.js 新增 SMOKE 模式、Makefile benchmark 正确落盘、P3.1 运行手册、上帝 mock upstream；pkg/jsonx 与 apicompat 代表性负载 benchmark、P3.2 决策文档（arm64 证据：Unmarshal 2.2–3.8x 快、Marshal 大负载收敛 ~5%，保留 jsonx 不回退 Marshal）。

### Changed

- **chore(p0): complete v0.17 roadmap P0 — CI race guard, probe logging, docs index**：新增 `make test-race` 并接入 CI；anthropic_model_probe 补结构化日志；docs 索引对齐。
- **fix(billing): isolate gross-profit metric for tests + document scope and threshold calibration**：gross-profit 指标 registry 可注入、测试不再读共享 DefaultGatherer；文档明确口径（仅覆盖成功 write-ledger 提交）；reconcile README 补阈值校准章节。
- **fix(monitoring): unify dashboard files to raw grafana format**：billing / relay-gateway / service-dependencies dashboard 统一为 raw grafana 格式。
- **ci: upgrade actions to Node 24 runtimes / ci(security): upgrade codeql-action v3 -> v4**：12 个 Actions 升 Node 24 majors、CodeQL 5 处引用升 v4，消除弃用告警。
- **chore(benchmark): repair reproducible performance baseline**：k6 吞吐口径、mock upstream、BASELINE.md 重写。
- **docs(release): 发版流程在合并 main 前先推送 develop**：AGENTS.md 发版流程调整。

### Fixed

- **fix(deps): bump nanoid 3.3.16 -> 3.3.17 (CVE-2026-67213)**：修复无限循环 DoS（code-scanning #270）。影响 admin-api 前端。
- **fix(deps): bump js-yaml to 4.3.1 (GHSA-5p4m-2wfm-xmqj)**：修复 `!!omap` 二次方 CPU DoS（code-scanning #269）。
- **fix(ci): expand Docker matrix to full 9 services x 2 platforms (18 jobs)**：修复 include+platform 组合折叠，显式计算 9×2 笛卡尔积。
- **fix(ci): write matrix-ci output with key prefix for GITHUB_OUTPUT**：修复 `$GITHUB_OUTPUT` 缺 `matrix-ci=` 前缀导致的解析拒绝。
- **fix(ci): reference matrix-ci output key correctly**：修复 job output 引用 `outputs.matrix-ci` 而非 `outputs.matrix`。

## [0.16.0] - 2026-08-06

v0.15.3 之后的 MINOR 功能版本（7 个提交），标志着 v0.11.0 路线图收尾阶段（P0–P3）全部完成：
routing-ops 双源指标降级（Prometheus → relay-gateway 直采）作为唯一面向用户的新功能，
P1 契约加固（同优先级精确回退 + 并发 active 唯一约束）补齐确定性回归测试，cache-creation
计费从 observe 切换为 charge 的生产闭环，以及 6 个服务 conf 包测试等工程卫生工作。
无 API 破坏性变更、无数据库迁移、无 proto 变更。详见 [release-v0.16.0.md](docs/releases/release-v0.16.0.md)。

### Added

- **feat(admin): P2.3 routing-ops dual-source metrics — relay-gateway scrape fallback**：当 Prometheus 不可用时，admin-api 自动降级为直接 scrape relay-gateway 的 `/metrics` 端点（`expfmt` 解析 exposition format，聚合 cumulative counter），保持 routing-ops 视图 `partial=false`。`RoutingRates` 新增 `Source` 字段，JSON 新增 `source`/`cumulative`；docker-compose 内置 `RELAY_METRICS_ENDPOINT` 默认值；`prometheus/common` 从 indirect 提升为 direct。10 条回归测试覆盖双源优先级、降级、全故障路径。影响 admin-api。

### Changed

- **chore(p3): clean up billing_model TODO + update TODO.md status**：`internal/biz/billing_model.go` 的 `channel_mapped ≡ upstream` 限制从 TODO 转为永久 NOTE（结构性变更超出当前计费模型）；`docs/TODO.md` 回写 P0–P3 全部完成状态。

### Fixed

- **docs(v0.16): consolidate v0.16 roadmap + fix mock race + dedup comment**：新增 `docs/design/v0.16-roadmap.md` 作为 P0–P3 收尾文档，替换各文档中的 `.workbuddy` 临时链接；修复 `mockConcurrentCreateRepo` 竞态（补 `GetActiveSubscriptionByUser` 加锁）；删除 `routing_rates.go` 重复注释行。

## [0.15.3] - 2026-08-06

v0.15.2 之后的 PATCH 版本（3 个提交），内容为内部重构与代码规范，无对外行为变更：将全仓库
JSON 序列化统一收敛到 `pkg/jsonx` 单一封装层（底层 sonic `ConfigStd`，保持 `encoding/json`
语义——HTML 转义、map key 排序、字符串拷贝），第一步迁移 52 个非测试文件的
`encoding/json`→`jsonx`（含升级 sonic 至 v1.15.2，唯一保留 `bodylimit.go` 因依赖 sonic 未暴露
的类型断言），第二步替换 53 个热点文件的直接 `sonic.*`/`sonic.ConfigStd.*` 调用、补齐
`jsonx.Get` 与 `AGENTS.md` JSON 策略章节，第三步一次纯机械 `gofmt -w` 收尾 50 个不规范文件。
无 proto 变更、无数据库迁移、无新增配置项。详见 [release-v0.15.3.md](docs/releases/release-v0.15.3.md)。

### Changed

- **refactor(json): replace encoding/json with sonic via pkg/jsonx wrapper**：扩展 `pkg/jsonx` 为 `encoding/json` 的 drop-in 替代（`sonic.ConfigStd`），迁移 `app/*`、`internal/*`、`domain/*`、`platform/*` 共 52 个非测试文件；升级 `github.com/bytedance/sonic` 至 v1.15.2；`platform/middleware/bodylimit.go` 保留 `encoding/json`（依赖 sonic 未暴露的类型断言）。影响全部后端服务。
- **refactor(jsonx): route all sonic calls through pkg/jsonx wrapper**：将 `internal/server`、`internal/apicompat`、`internal/adaptor`、`internal/biz`、`internal/identity`、`domain/upstream/provider/*`、`app/{channel,config,log,monitor,notify}`、`platform/{events,middleware/idempotency}` 共 53 个文件的直接 `sonic.*`/`sonic.ConfigStd.*` 替换为 `jsonx.*`；新增 `jsonx.Get`（封装 `sonic.Get`）与 `pkg/jsonx/json_test.go`（与 `encoding/json` 一致性 + 基准）；`AGENTS.md` 新增 JSON 序列化策略章节。影响全部后端服务。
- **style(gofmt): format 50 noncompliant Go files across the repo**：纯机械 `gofmt -w` 扫描——import 分组排序、结构体字面量字段对齐、闭包体重新缩进、单行函数展开、多余空行清理。无语义改动。`gofmt -l` 全仓库 clean。

## [0.15.2] - 2026-08-05

v0.15.1 的 PATCH 修复版本（3 个提交），全部位于 relay-gateway：修复 v0.15.1
渠道统计去噪因 `applyPlanInputs` 赋值顺序反转而完全失效的回归（`SourceKind`
恒空、`UpstreamModelID` 被写成字面量 "subscription"）；修复订阅来源 Anthropic
协议上游（如 kimi）流式响应的三个缺陷——`data:` 无空格行被静默丢弃、上游中途
断连缺 `[DONE]` 哨兵、`message_start` 前关闭无终止事件——导致 codex 报
"stream disconnected before completion"；并将 `response.completed` 之后的
`response.failed` 守卫补齐到 adaptor 路径，消除矛盾双终止。无 API 破坏性变更、
无数据库迁移。详见 [release-v0.15.2.md](docs/releases/release-v0.15.2.md)。

### Fixed

- **fix(relay): applyPlanInputs reversed source-kind/upstream-model assignment**：按正确顺序接收 `upstreamCostKeyInputsFromPlan` 的 `(sourceKind, upstreamModelID)` 返回值；订阅流量恢复跳过 channel 维度统计，规范化计费 cost key 恢复正常。影响 `relay-gateway`。
- **fix(relay): ensure terminal SSE event on upstream stream interruption**：`sseData` 同时接受 `data:` / `data: ` 两种形式；`scanner.Err()` 分支在终止事件后追加 `[DONE]`；上游在 `message_start` 前关闭时合成 `response.failed`。修复同时应用于 adaptor 路径与 fallback 路径，含回归测试。影响 `relay-gateway`。
- **fix(relay): guard adaptor-path scanner error against completed+failed**：`pumpAnthropicToResponses` 镜像 `CompletedSent` 守卫，已完成的流只追加 `[DONE]`，不再叠加 `response.failed`。影响 `relay-gateway`。

## [0.15.1] - 2026-08-05

v0.15.0 的 PATCH 修复版本（2 个提交）：收尾订阅变更链路的 M6 缺陷——换组用量窗口
仅在真正跨组时重置（同组改套餐保留已跑用量，避免丢数据与免费刷新配额），并为
`ChangeSubscription` 增加行锁串行化（`SELECT ... FOR UPDATE`）防止并发变更互相覆盖
写回；同时让 relay-gateway 跳过订阅来源流量的 channel 维度用量统计（合成 ChannelID
导致 channel-service 刷 "channel not found" 告警噪声）。无 API 破坏性变更、无数据库
迁移。详见 [release-v0.15.1.md](docs/releases/release-v0.15.1.md)。

### Fixed

- **fix(subscription): M6 - reset usage only on group change + row-locked ChangeSubscription**：用量窗口重置改为条件触发（仅 `ToGroupID != fromGroupID` 才清零）；`SubscriptionUsecase` 新增可选 `TxRunner`，`ChangeSubscription` 在 `RunInTx` 内用 `GetByIDInTx`（`SELECT ... FOR UPDATE`）+ `UpdateSubscriptionFieldsInTx` 串行化并发变更；admin-api 接线 `NewTxRunner(repo)`；`subscription_name` 仅在请求实际改变时窄写。影响 `admin-api`、`billing-service`。
- **fix(relay-gateway): 跳过订阅流量的渠道用量统计**：新增 `recordChannelUsageFromDetail` helper，对 `SourceKind == "subscription"` 直接跳过并记 `skipped_channel_stats` 指标，channel 来源保持原逻辑。影响 `relay-gateway`。

## [0.15.0] - 2026-08-04

MINOR 功能版本（6 个提交）：闭合订阅账号 weight 反馈回路（channel selector 的
per-process inflight 计数首次接入 relay 实际占用，`loadFactor` 取
`max(local, crossReplica)`），打通审计平台 actor / request-id 提取（relay-gateway
与 admin 退款 / identity 登录的敏感操作审计记录从此可归因，mutable `*actorHolder`
解决 Go 不可变 request 导致 actor 为空的问题），修复前端 4 个 npm 依赖漏洞
（hono / undici / fast-uri / brace-expansion）。无数据库迁移、无 API 破坏性变更。
详见 [release-v0.15.0.md](docs/releases/release-v0.15.0.md)。

### Added

- **feat(relay,channel): close the subscription-account weight loop (slot feedback)**：channel proto 新增 `RecordSubscriptionAccountSlot`；relay 通过可选 `SubscriptionAccountSlotReporter` 接口在 slot 授予/释放时 fire-and-forget 上报，选择器 `loadFactor` 取 `max(local, crossReplica)`。影响 `relay-gateway`、`channel-service`。
- **feat(audit): resolve actor + request-id extraction, wire admin & login audit**：`extractRequestID` 改读平台中间件；新增 `WithActor`/`ActorFrom` 标准上下文键；admin guard 两条鉴权路径盖戳 actor，退款 handler 显式审计；identity Login 成功/失败分支记录 `LogUserLogin` 并传真实 client IP。
- **feat(audit): mutable actor holder, injected auditors, relay actor, session prefix**：审计中间件注入可变 `*actorHolder` 解决 Go 不可变 request 问题；relay `getAuthSnapshot` 盖戳真实用户；identity auditor 注入 usecase；SessionID 取 8 字符前缀避免泄露会话 token。

### Fixed

- **fix(relay): make slot feedback truly fire-and-forget + idempotent pair**：`reportSubscriptionAccountSlot` 改后台 goroutine + 200ms 超时 + `context.Background()`；`releaseSlotWithReport` 用 `sync.Once` 守卫释放+上报幂等对。影响 `relay-gateway`。
- **fix(web): patch npm vulns (hono, undici, fast-uri, brace-expansion) + remove deprecated tsconfig baseUrl**：hono CVE-2026-69207 ReDoS、undici 6 条注入/desync、fast-uri CVE-2026-18446 host 混淆、brace-expansion CVE-2026-69152 DoS；移除弃用的 TS `baseUrl`。影响 `admin-api` 前端产物。

### Changed

- **test(relay): de-flake slot-feedback assertions for slow CI runners**：slot 上报断言改为集合校验（acquire + release 任意顺序）+ 5s poll 超时。

## [0.14.0] - 2026-08-04

MINOR 版本（4 个提交）：为订阅续费链路补齐 `renewal_strategy` 可观测字段（迁移
`077`，additive）、修复 admin 延长订阅的并发写 clobber 与过期激活缺陷、为 Redis
故障态并发语义补充多副本断言并文档化 fail-open 权衡，完成 code-review L 系列核验。
1 个 additive 数据库迁移。详见 [release-v0.14.0.md](docs/releases/release-v0.14.0.md)。

## [0.13.3] - 2026-08-03

v0.13.2 的 PATCH 修复版本（7 个提交）：订阅购买完成幂等性（claim-before-fulfil，
M10 资金相关）、relay 上游限流（429/423/529）不再误触发断路器、admin 补偿失败错误
透出与卡单检测、CI 矩阵/缓存/多架构推送加固。无 API 破坏性变更、无数据库迁移。
详见 [release-v0.13.3.md](docs/releases/release-v0.13.3.md)。


## [0.13.2] - 2026-08-02

v0.13.1 的 PATCH 修复：billing-service 异步结算分账恢复路径的空指针 panic 导致
crash loop（线上观测到约 1274 次重启），表现为 relay-gateway 的 `ReserveQuota`
gRPC 间歇失败、客户端收到空消息体的 402；以及迁移文件默认旧版共享 DB 历史导致
全新 MySQL / PostgreSQL / SQLite 无法干净建库。详见
[release-v0.13.2.md](docs/releases/release-v0.13.2.md)。

### Fixed

- **fix: resolve intermittent 402 caused by billing-service crash loop**：`ledger_repo.FindByDedupeKey` 在 tx 为 nil 时回退到 `r.data.DB` 不再 panic；`async_billing.processSettlement` 增加 `defer/recover` 防止单任务 panic 击穿 worker；`gatewayErrorMessage` 对每个状态码返回非空客户端安全文案（如 402 → insufficient quota）。影响 `billing-service` 与 `relay-gateway`。
- **fix(migrations): make clean-room DB provisioning work for all drivers**：`061`/`031`/`067` 改为按列/表/schema 存在性守卫（prepared statement，可重入），修复全新 MySQL 单库与 per-service schema 建库失败；`schema_split.sql` 从自动应用迁移中排除（仅作参考 DDL）；`ownership.yaml` 为 log 补 `016`、为 billing 补 `031`、移除 `037`；Postgres 基线 `000` 修复表约束内非法 `COLLATE`；SQLite runner 落实「duplicate column name 幂等 no-op」契约并拆分多列 ALTER（`009`）。

## [0.13.1] - 2026-08-01

v0.13.0 的 PATCH 修复：identity-service 调用 billing-service 的 gRPC 客户端补齐
`SERVICE_TOKEN` 携带，与 billing fail-closed 鉴权对齐；`SERVICE_TOKEN` 为空时服务
启动失败而非带病运行。详见 [release-v0.13.1.md](docs/releases/release-v0.13.1.md)。

### Fixed

- **fix(identity): attach SERVICE_TOKEN to billing gRPC client**

## [0.13.0] - 2026-08-01

生产加固版本（18 个提交）：身份/Token 安全（key 明文改 HMAC-SHA256 哈希、会话撤销、
子网限制、SERVICE_TOKEN gRPC 鉴权）、计费原子性与幂等（dual-track CAS、request_id
唯一索引、actual_cost、refund_reason、兑换码条件更新）、relay/流式稳定性（上游体
上限、SSE 无超时、真实错误比例熔断、类型化 fallback）、错误信息收敛。新增
`identity.v1.ConsumeTokenQuota` RPC 与 additive proto 字段；迁移 `072`–`076`
（additive），修复 `070` MySQL 幂等性。详见 [release-v0.13.0.md](docs/releases/release-v0.13.0.md)。

## [0.12.0] - 2026-07-30

v0.11.0 生产加固与功能补全：落地 v0.11.0 代码评审全部 CRITICAL/HIGH/MEDIUM/LOW
修复（WS 连接池跨命名空间串号、故障转移提前终止、告警永不触发、fallback 成本键错配
等），采纳 sub2api 四项更优实现，新增 Prometheus + Grafana 可观测性监控栈。迁移
`070`–`071`（additive）。详见 [release-v0.12.0.md](docs/releases/release-v0.12.0.md)。

## [0.11.0] - 2026-07-28

核心能力版本：`cache_creation` 全链路计费（五桶 token 语义、observe/charge 开关、
影子成本）、模型规范 ID 治理（canonical ID + 大小写不敏感唯一约束 + 未定价审计）、
统一路由可观测性（订阅账号 weight、selection metrics、routing-ops 运营视图与告警）、
模型版本化导入导出。迁移 `068`–`069`（additive）。详见 [release-v0.11.0.md](docs/releases/release-v0.11.0.md)。

## [0.10.2] - 2026-07-27

问题修复版本：修复 v0.10.0/0.10.1 暴露的模型路由问题（API-key 渠道与订阅账号优先级
硬编码、上游模型 ID 精确映射、GLM Responses 自定义工具 `input_schema` 422）。
详见 [release-v0.10.2.md](docs/releases/release-v0.10.2.md)。

## [0.10.1] - 2026-07-26

PATCH：修复国内订阅账户路由无法命中、上游模型 ID 大小写不敏感匹配丢失，以及 gosec /
Dependabot 安全告警。详见 [release-v0.10.1.md](docs/releases/release-v0.10.1.md)。

## [0.10.0] - 2026-07-25

重大功能版本：独立模型管理系统（账户模型映射、通配符匹配、模型别名、使用统计）与
国内订阅账户支持（智谱 GLM / MiniMax / Kimi：动态模型发现、配额查询、路由恢复探测）。
详见 [release-v0.10.0.md](docs/releases/release-v0.10.0.md)。

## [0.9.3] - 2026-07-20

基础设施升级：Kratos v2 → v3 全量升级（9 服务 + platform 共享库），proto 工具链从
protoc 迁移到 buf（生成与 lint，CI 与 Docker 构建同步接入）。
详见 [release-v0.9.3.md](docs/releases/release-v0.9.3.md)。

## [0.9.2] - 2026-07-19

PATCH：修复启用异步 Billing 与 Schema 隔离后出现的 token 扣费异常。
详见 [release-v0.9.2.md](docs/releases/release-v0.9.2.md)。

## [0.9.1] - 2026-07-19

PATCH：完成 Phase 2.4 Schema 隔离生产启用，修复配置问题并同步本地部署配置。
详见 [release-v0.9.1.md](docs/releases/release-v0.9.1.md)。

## [0.9.0] - 2026-07-18

落地架构重构 Phase 2.1/2.2/2.3/2.4/2.5 与 Phase 3.3：异步计费、渠道加权选路、日志
批量写入、per-service schema 隔离、配置热更新、WebSocket 优雅排空。
详见 [release-v0.9.0.md](docs/releases/release-v0.9.0.md)。

## [0.8.2] - 2026-07-17

v0.8.2 是 v0.8.1 之后的 PATCH 版本，聚焦 `internal/server/http.go` 架构重构拆分与 Phase 0 可观测性基线填充。无 API 破坏性变更、无数据库迁移、无部署配置变更。详见 [release-v0.8.2.md](docs/releases/release-v0.8.2.md)。

### Changed

- **`internal/server/http.go` God Object 拆分**：将 2470 行的主体文件按职责拆分为 13 个聚焦文件（Forwarder / BillingCoord / 按端点的 Handler / 响应与辅助工具），主体降至 472 行。属纯内部重构，无新增/删除端点、无路由变更、无响应格式调整。这是架构重构路线图 Phase 1 的最后一个 P0 项。
- `docs/design/BASELINE.md` 填充全部 16 处 TBD 基线数据（端点延迟、gRPC 调用延迟、缓存命中率、熔断器状态），原始压测结果归档至 `scripts/benchmark/results/phase0-baseline-2026-07-17.json`。
- `docs/TODO.md` 标记 http.go 拆分与 Phase 0 基线填充任务完成。

## [0.7.0] - 2026-07-12

v0.7.0 是 v0.6.1 之后的 Kratos 大仓结构迁移版本。范围覆盖 `v0.6.1..v0.7.0` 共 9 次提交、560 个文件、+8.6k/-3.2k 行。本版为纯结构性重构，不涉及 API 破坏性变更，不新增数据库迁移。

### Added
- 新增 `app/` 大仓结构：8 个子服务（admin/billing/channel/config/identity/log/monitor/notify）各含独立 `cmd/`、`internal/`、`configs/config.yaml`、`Dockerfile` 和 `Makefile`，共用根 `go.mod`。
- 新增 `platform/` 基础设施层：15 个基础设施包（audit/cache/config/database/events/grpc/http/logging/metrics/middleware/registry/security/tls/tracing/websocket），从原 `internal/pkg/` 提取。
- 新增 `domain/` 共享域库：`domain/subscription`（订阅域 biz+data，admin/billing/relay 共享）和 `domain/upstream`（上游 provider+credential），含 `domain/subscription/README.md` 边界与所有权说明。
- 新增 `scripts/check-architecture.sh` 架构边界守卫：7 条层级依赖规则（service→data、biz→service、biz→data、biz→DTO、data→service、data→DTO）+ wireinject 编译检查，集成到 CI。
- 新增 `AGENTS.md` 仓库级编码规约：DTO/DO/PO 三层模型与层间依赖箭头规则、加资源清单和测试策略。
- 新增 per-service `Makefile`（`make wire` / `make wire-check` / `make build`）和 root Makefile `wire` / `wire-check` target。
- 新增 admin `biz` 层（`SystemOption` DO、`SystemOptionsRepo` interface、`SystemOptionsUsecase`），将原 `service.SystemOptionsStore` 重构为符合 DTO→DO→PO 分层。

### Changed
- **Kratos 大仓结构迁移**：relay-gateway 保留为根 `cmd/relay-gateway/` + `internal/`；其余 8 个服务迁移到 `app/<service>/cmd/<service>/` + `app/<service>/internal/{biz,data,server,service}`。
- **配置布局重构**：原 `configs/<service>.yaml` 删除，各服务改为 `app/<service>/configs/config.yaml`；relay-gateway 使用根 `configs/config.yaml`。所有 Dockerfile 设 `ENV CONF_PATH=/configs/config.yaml`。
- **Dockerfile 拆分**：原根 Dockerfile 保留用于 relay-gateway，新增 8 个 `app/*/Dockerfile` 每服务独立构建；`deployments/docker/Dockerfile` 同步更新。
- `api/relay` 重命名为 `api/relay-gateway`；`internal/config` 重命名为 `internal/conf`。
- 导入路径更新：234 处 Go import 路径跨 132 文件更新以匹配新结构。
- `make wire` 全量重生成 9 个 `wire_gen.go`，完全可复现。
- `check-architecture.sh` 更新为支持 flat 结构 + root `internal/`。
- CI 工作流更新：Docker matrix 使用 `include` + path，新增架构检查 step 和生成文件新鲜度验证 step。

### Fixed
- 修复前端 web API 502/404 错误：`SubscriptionPlansPage.tsx` 移除冗余 `/api` 前缀（baseURL 已含 `/api`）；`http.go` 路由顺序修正（`operation-report` 在 prefix handler 前注册）；新增缺失的 `/admin/subscription-plans` SPA 页面路由。
- 修复 `go vet` lock-copy 告警：proto message 含 `sync.Mutex` 不可按值拷贝，改用指针。
- 修复 `go vet` "using resp before checking for errors" 告警：先捕获 err 再解引用 resp。
- 修复 relay-gateway `wire.go`：`newApp()` 返回 error，启动期 discovery/registrar/gRPC client/cache/subscription repo/mTLS 错误正确传播，mTLS 改为 fail-closed。
- 修复 admin `http_test.go`：适配 `service.SystemOptionsStore` → `biz.SystemOptionsRepo + SystemOptionsUsecase` 重构。
- Docker Compose 新增 `SSL_CERT_FILE` 环境变量和 `ca-certificates` 卷挂载，修复 relay-gateway 容器内上游 HTTPS 调用。

## [0.6.1] - 2026-07-09

### Fixed
- 修复 admin logo 静态资源 404（`8c6da60`）。
- 刷新 v0.6.0 品牌和 README（`76628b8`）。

## [0.6.0] - 2026-07-09

### Added
- 新增 `/v1/subscription/usage` API：返回用户订阅额度、已用量、剩余额度和下一次刷新时间。
- 新增管理后台订阅套餐管理页（`SubscriptionPlansPage.tsx`），支持套餐创建、上下架、价格与有效期配置。
- 支付订单新增 `plan_snapshot`，订单发放与后续套餐上下架/删除解耦。
- 新增订阅订单续费幂等、退款撤销/缩短订阅、订单到订阅确定性关联。
- 新增订阅账号治理自动化：fixed 策略 daily/weekly 额度重置、账号恢复、额度告警、治理指标与 runbook。
- 新增 Relay 订阅路径压测脚本、报告生成与压测 runbook。
- 新增单用户单 active 订阅数据库唯一约束（`059`）。

### Changed
- 订阅额度刷新锚点修正为自然日/自然周窗口，并返回 next-refresh times。
- 订阅运营报表新增 usage/fallback ratio。
- 默认订阅用户 RPM 限制保持关闭。

### Fixed
- 支付提交阶段吸收实际订阅用量，避免预估用量和最终账本不一致。
- 修复退款路径在用户已购买新订阅后错误回退到"当前 active 订阅"的风险。
- 修复并发创建 active subscription 时可能绕过业务层检查的问题。

### Security
- gosec SAST：0 issues。
- govulncheck SCA：0 vulnerabilities。
- gitleaks secret scan：0 leaks。
- 临时 replace `github.com/go-kratos/kratos/v2` 到包含 CVE-2026-6993 修复的提交。

## [0.5.0] - 2026-07-05

### Added
- 新增订阅套餐数据层与购买发放流，支持通过 `subscription_plans` 管理套餐并在支付订单成功后分配订阅权益。
- 订阅账号新增本地额度、5h 额度、RPM、会话窗口、额度重置配置和批量额度管理能力。
- 订阅账号额度事件增加幂等记录与聚合分析，管理后台可查看额度事件和账号额度状态。
- relay-gateway 新增 Redis-backed 订阅账号并发控制，并在多副本部署下共享账号并发槽位。
- 管理后台新增用户 RPM 限制展示、订阅账号额度/RPM/窗口控制项和成本分析维度补充。

### Changed
- Docker 构建新增自包含 `go-deps` stage，CI buildx matrix 不再依赖本地 `micro-one-api/go-deps:latest` 镜像。
- `scripts/deploy.sh` 增加依赖镜像 hash tag、可选并行构建和更稳的服务构建流程。
- `scripts/test-e2e-flow.sh` 保留 compose 实时输出，并在 compose 健康检查竞态时重试一次。

### Fixed
- 修复 GitHub Actions Docker matrix 因尝试拉取不存在的 `micro-one-api/go-deps:latest` 而全部失败的问题。
- 修复 gosec G115/G101/G705 告警，新增安全窄化转换工具并标注确认安全的误报点。
- 修复 gitleaks 历史占位符命中，当前文档示例改用环境变量并为确认误报 fingerprint 建立 `.gitleaksignore`。
- 修复订阅账号额度状态展示不完整和用户 RPM 限制展示缺失的问题。

### Security
- gosec SAST：0 issues。
- govulncheck SCA：0 vulnerabilities。
- gitleaks secret scan：0 leaks。
- 临时 replace `github.com/go-kratos/kratos/v2` 到包含 CVE-2026-6993 修复的提交,规避 Kratos `http.DefaultServeMux` confused deputy 告警。

## [0.4.0] - 2026-07-04

### Added
- relay-gateway Responses 路径新增 §5 多层调度:优先复用 `previous_response_id` route,其次复用 `session_hash` sticky channel,最后回退到原 `RelayUsecase.Plan`。
- Responses HTTP/WS sticky session 支持 `session_hash` / `sessionHash` body 字段和 `X-Session-Hash` / `OpenAI-Session-Hash` header,并在 Redis sticky store 中使用独立 `openai_ws_session:` namespace。
- relay-gateway 订阅账号路径新增 §6 `AccountPool` + `RuntimeBlocker` + FailoverLoop:订阅账号选号会跳过运行时熔断账号,subscription adaptor 在上游网络错误、`429`、`5xx` 时短 TTL 熔断当前账号并切换下一个账号重试。
- §7 新增 Codex 5h/7d 配额快照解析与 `account_quota_snapshots` 落点,relay-gateway 可从 Codex 上游响应记录 quota snapshot 并在阈值耗尽时自动暂停订阅账号。
- §7 新增 channel-service 订阅账号 OAuth 授权码绑定端点:支持 Claude/Codex `auth-url` 与 `exchange`,使用进程内 5 分钟 session_store,exchange 后创建 `subscription_accounts` 记录。
- §8 新增订阅系统 Prometheus 指标:覆盖业务订阅配额检查/用量回写、subscription adaptor 请求、failover、runtime block、上游错误透传和 Codex quota snapshot/auto-pause。

### Fixed
- `previous_response_id` 解析拒绝 `msg_` message id,避免把 message id 误当 Responses route id。
- 订阅账号上游 `401` / `403` / `429` / `cyber_policy` 错误改为按 §7 ErrorPassthrough 透传状态码、body 与 `Retry-After`,不再统一包装成网关错误。
- compose E2E mock channel 状态修正为 `ChannelStatusEnabled = 1`,避免模型列表可见但 relay 选号过滤后 chat completion 返回 500。
- `phase1_indexes.sql` 不再重复创建 `billing_ledgers.idx_created_at`,避免干净 MySQL volume 首次初始化时因重复索引中断。
- 订阅套餐支付宝支付成功后由 `billing-service` 自动发放 `user_subscriptions`,并阻止订阅订单在未配置发放器或缺少 `group_id` 时被误标为 `issued`。

## [0.3.1] - 2026-06-29

### Added
- 新增 SQLite3 Lite 部署模式：`deployments/docker-compose/docker-compose.lite.yml`、`.env.lite.example`、`migrations/sqlite/000_create_full_schema.sql`，单机部署可不再启动 MySQL 容器。
- 新增 Postgres 部署模式：`deployments/docker-compose/docker-compose.postgres.yml`、`.env.postgres.example`、`migrations/postgres/000_create_full_schema.sql`。
- 新增统一数据库打开器 `internal/pkg/xdb.Open` / `OpenSQL`，支持 `mysql`、`sqlite3`、`postgres` 三种方言，并支持从 DSN 推断 driver。
- 新增 SQLite3/Postgres 迁移目录说明与 Issue #4 落地文档。

### Changed
- 各服务数据库配置改为通过 `DATABASE_DRIVER` 选择方言，默认保持 MySQL 兼容。
- `cmd/migrate` 支持按 driver 选择表存在性探测与 Postgres `$N` 占位符转换。
- 主服务 Docker 镜像切换为 CGO-enabled Alpine 构建，以支持 `go-sqlite3`。
- MySQL 分区维护在 SQLite3/Postgres 下自动 no-op。

### Fixed
- 修复 `admin-api` system options 在 SQLite3/Postgres 下的连接、占位符与 upsert 兼容性。
- 修复 billing/log 聚合查询中的 MySQL 专用日期函数，使其兼容 SQLite3/Postgres。
- 修复 Postgres baseline 中 `time.Time` 字段类型与 GORM 模型不一致的问题。

## [0.3.0] - 2026-06-29

### Added
- **混合中转网关**:relay-gateway 新增 `Adaptor` 抽象层,把 Codex/Claude OAuth 等订阅账号与 30+ 厂商 API Key 通道统一接入,内含 `apicompat` 四格式转换矩阵(Anthropic ⇄ Responses ⇄ ChatCompletions,含流式 SSE 状态机)与 `identity` 指纹/伪装(metadata.user_id 重写、anthropic-beta 计算、fingerprint 注入)。
- **订阅账号端到端**:`subscription_accounts` 表 + 5 个 admin RPC(列表/创建/更新/删除/启停),管理后台新增「订阅账号」页,使用/费用/日志/渠道健康均按 `subscription_account_id` 维度归因;`scripts/import-subscription-creds.py` 一键导入凭据。
- **架构重构 P0**:http.go 从 2,391 行拆分为 `Orchestrator` + `Forwarder` + `Handler` 矩阵 + `http_raw_helpers` + `http_adaptor`;identity/channel/billing/log 四个 gRPC 客户端接入 sony/gobreaker 熔断 + 4 种降级策略(cache/async/noop/identity)。
- **架构重构 P1**:multi-level cache(L1 内存 + L2 Redis)+ singleflight 防击穿;计费改为异步预扣/批量结算;`SelectChannel` 加权轮询 + 失败率衰减;`logs`/`billing_ledgers`/`billing_reservations` 批量写。
- **架构重构 P2**:`logs` 表按月分区(partition cron 持续维护);统一幂等中间件;relay-gateway 优雅排空(graceful drain);gRPC mTLS 服务间认证;审计日志覆盖 admin 写操作。
- **可观测性补齐**:新增 30+ Prometheus 指标,涵盖 Relay/Selector/Cache/Breaker/Billing/Partition 多维度。
- 新增数据库迁移:`034_create_subscription_accounts.sql`、`035_add_subscription_account_quota_fields.sql`、`036-038_add_subscription_account_id_to_*.sql`、`phase1_indexes.sql`、`phase3_partitioning.sql`。
- 依赖:由 `encoding/json` 切换到 `bytedance/sonic` 提升 apicompat 序列化吞吐。

### Changed
- `internal/relay/server/http.go`:从 2,391 行精简到 1,862 行,只保留路由注册 + 中间件装配。
- 鉴权流程:本地 Auth Cache 命中时不再发起 gRPC;Token 状态变更通过 Redis Pub/Sub 广播失效。
- 计费流程:`ReserveQuota` 改为异步队列提交,失败回退到同步路径(降级策略之一)。
- 渠道选择:同优先级内由纯随机改为加权轮询 + 失败率衰减。
- `scripts/deploy.sh` 部署脚本加固,补齐 migrate 镜像调用与回滚路径。

### Fixed
- 订阅账号健康检查 404(`subscription_account_id` 未透传到 channel-svc gRPC)。
- 编辑订阅账号保存崩溃(`null` → `""` 规范化)。
- 成本归因:cost-analysis 页面之前未按订阅账号分桶,现在全链路带上 `subscription_account_id`。
- gRPC 客户端超时在长上下文场景下误杀,改为可配置 `grpc.dial_timeout` / `call_timeout`。
- relay `Content-Length` 校验对流式响应误判 411,改为仅在非流式路径校验。

### Security
- gosec SAST:本次新增代码 0 issues。
- govulncheck SCA:全代码库 0 vulnerabilities。
- gitleaks 密钥扫描:本次新增代码 0 leaks。
- OAuth 凭据存储:At-Rest 加密 + KMS-style 密钥派生;`scripts/import-subscription-creds.py` 在 stdin 接受凭据而非 argv。

## [0.2.9] - 2026-06-26

### Added
- 新增 Codex Responses WebSocket 协议入站支持：relay-gateway 在 `POST /v1/responses` 上探测 `Upgrade: websocket` 请求，自动切换为 WebSocket 双向转发，可直接作为 Codex CLI 的 WebSocket 后端；非 Upgrade 请求仍走原 HTTP/SSE 路径，向后兼容。
- 客户端 ↔ 上游双向 pump 逐帧镜像转发 Codex 事件，按 turn 解析 usage 并复用现有 reserve / commit / release 计费与 usage 日志链路。
- 新增上游连接池：每渠道空闲连接缓存，经 Ping 健康检查后复用，支持每渠道最大连接数（默认 8）与空闲淘汰（默认 5 分钟）。
- 新增跨进程会话粘滞：`response_id → channel_id` 绑定双写本地热缓存与 Redis，多副本部署下保持多轮会话同一渠道；未配置 Redis 时降级为纯内存。
- 新增多渠道故障转移：上游 dial 失败或首字节前的可重试错误自动按优先级换渠道（默认最多切换 2 次），字节已下发即停止 failover。
- 新增 `openai_ws` 配置块（超时、连接池、failover、sticky、Redis），所有字段可选。
- 依赖新增 `github.com/coder/websocket v1.8.14`。

### Security
- gosec SAST：本次新增代码（`openai_ws_*`）0 issues。
- govulncheck SCA：0 vulnerabilities。
- gitleaks 密钥扫描：本次新增代码 0 leaks（全仓 2 条命中为 README/推广文档中的 `YOUR_TOKEN` 占位符，非真实密钥）。

## [0.2.8] - 2026-06-25

### Added
- 新增 Anthropic Messages API 入站端点 `POST /v1/messages`，使 relay-gateway 能直接对接 Claude Code CLI 及原生 Anthropic SDK 客户端。
- 支持 Anthropic Messages 格式与内部 OpenAI 兼容选路/计费链路的双向转换：string/array content blocks、system prompt、tool_use / tool_result 工具调用。
- 流式响应支持 OpenAI SSE → Anthropic SSE 事件序列转换（message_start / content_block_start / content_block_delta / content_block_stop / message_delta / message_stop）。
- 支持 thinking-mode 模型（DeepSeek-R1、GLM-5.x），将 `reasoning_content` 转换为 Anthropic `thinking` content block。
- 鉴权支持 `x-api-key`（Anthropic 原生）和 `Authorization: Bearer` 两种方式。

### Fixed
- 流式 SSE 中途写入错误不再触发二次 `WriteHeader`。
- `Plan()` 失败返回 Anthropic 错误信封格式，而非 OpenAI 格式。
- 新增 `max_tokens` 上限保护（64000），防止资源耗尽。

### Security
- gosec SAST / govulncheck SCA / gitleaks 密钥扫描全部通过（0 issues / 0 vulns / 0 leaks）。

## [0.2.7] - 2026-06-24

### Added
- 通知记录新增最后一次投递失败原因字段，notify-worker 记录发送错误，管理后台通知面板在失败通知中展示失败原因。

## [0.2.7] - 2026-06-24

### Added
- Prometheus 指标补齐对账任务和渠道健康探测观测：新增对账运行次数/耗时/差异类型计数，以及 monitor-worker 渠道健康 sweep/probe 成功率、耗时和失败原因指标。

## [0.2.6] - 2026-06-20

### Added
- 管理后台新增通知面板，支持查看通知历史、按发送状态筛选、刷新列表和 pending 数量徽标。
- 管理后台新增渠道健康与成本分析页面，补齐健康趋势、成本、收入、毛利等可视化图表组件。

### Fixed
- 管理后台通知接口改为经 `admin-api` 代理到 `notify-worker`，避免前端直接依赖 worker 地址。
- 通知面板兼容 `notify-worker` 直接返回 `{items,total}` 的列表响应格式。
- `admin-api` 补齐 `/admin/channel-health`、`/admin/cost-analysis` 等 SPA 路由，修复刷新或直达页面时的路由回退问题。

## [0.2.5] - 2026-06-19

### Added
- `notify-worker` 新增企业 IM 通知通道：企业微信、钉钉、飞书/Lark 和 Slack。
- 渠道健康告警与对账告警的通知类型支持 `wecom`、`dingtalk`、`feishu`、`slack`。
- 新增 `NOTIFY_WECOM_WEBHOOK_URL`、`NOTIFY_DINGTALK_WEBHOOK_URL`、
  `NOTIFY_FEISHU_WEBHOOK_URL`、`NOTIFY_SLACK_WEBHOOK_URL` 配置项。

### Changed
- 企业微信和钉钉支持配置完整 webhook URL，也支持仅配置 key / access_token 自动拼接。
- 部署文档、README 与示例环境变量补齐企业 IM 告警配置说明。

## [0.2.4] - 2026-06-19

### Added
- 补充渠道健康告警配置文档与 docker-compose 示例环境变量说明。

### Changed
- README 最新发布指针更新到 v0.2.4。

## [0.2.3] - 2026-06-18

### Added
- 渠道健康状态与自动熔断：relay 上游调用会回写成功/失败和响应时间，
  channel-service 连续失败达到阈值后跳过该渠道，冷却期后允许半开恢复；
  管理后台渠道列表展示健康状态、失败次数和熔断冷却时间，并支持手动触发
  `/models` 健康探测。
- monitor-worker 支持定时探测启用渠道的 `/models` 健康状态。
- 新增 `CHANNEL_HEALTH_FAILURE_THRESHOLD`、`CHANNEL_HEALTH_COOLDOWN`、
  `CHANNEL_HEALTH_CHECK_ENABLED`、`CHANNEL_HEALTH_CHECK_INTERVAL`、
  `CHANNEL_HEALTH_CHECK_TIMEOUT` 配置项。

## [0.2.2] - 2026-06-15

### Added
- `notify-worker` 支持 pending 通知实际投递：webhook/event 走 HTTP POST，email 走 SMTP，
  并支持失败重试与最终 failed 状态。
- CI Docker 构建矩阵覆盖全部服务镜像。

### Changed
- 对账告警通知类型可通过 `RECON_ALERT_NOTIFY_TYPE` 配置；
  `RECON_ALERT_RECIPIENTS` 文档改为 webhook URL / email 目标语义。

## [0.2.1] - 2026-06-12

### Added
- **管理后台 Top 用量图表**: `OverviewPage` 增加 Top N 渠道 / 模型用量图表
  (`web/src/pages/admin/OverviewPage.tsx`),导航接入"用量排行"入口
  (`AppNavigation`),并补齐对应单测 (`AppNavigation.test.tsx`)。

### Changed
- 前端构建优化: `web/vite.config.ts` 增加 chunk 拆分策略,
  拆分 vendor / 路由懒加载 / ECharts 等公共依赖,降低首屏包体积。

### Fixed
- 端到端测试与 docker-compose 环境文档对齐: 补齐
  `deployments/docker-compose/.env.example` 的 e2e token / 通知相关变量;
  `test/e2e/main.go` 修正 token 流程以匹配实际 relay 行为;
  同步更新 `.env.example` 与 `docs/deployment.md` / `README.md` 文档。

## [0.2.0] - 2026-06-10

### Added
- **成本与利润分析 (Phase 2)**: `billing_ledgers` 新增 `upstream_cost` 字段(`migrations/029`),
  relay 提交时按渠道侧定价计算上游成本并写入账本;新增收入/成本/毛利相关统计维度。
- **多维 SQL 用量聚合 (Phase 1)**: `billing` 服务新增多维聚合 RPC(按用户/渠道/模型/Token/分组/小时|日),
  取代原先 admin 的 1000 条内存抽样统计;`migrations/028` 为 `billing_ledgers` 补充 `(created_at)`、
  `(channel_id, created_at)`、`(model_name, created_at)` 索引。
- **渠道对账 (Phase 3 起步)**: `RunReconciliation` 增加渠道维度校验
  (本地累计渠道用量/成本 vs 渠道 `used_quota`),以及 ledger/log 双写一致性比对。
- **对账差异告警**: `billing-service` 检测到对账差异时通过 gRPC 投递到 `notify-worker`,
  按 `RECON_ALERT_RECIPIENTS` 创建通知;出错仅记日志,不阻塞对账任务。
- **成本健康 dashboard**: 管理后台新增成本/毛利/渠道余额健康面板
  (基于 `reconciliation_runs` + 账本聚合)。
- **缓存 token 用量展示**: 用量统计与账本写入支持 `cache_read_tokens` 字段
  (`migrations/031`),后台与 `/v1/usage` 路径可见缓存命中率相关指标。
- **管理后台 i18n(zh-CN)**: 关键文案本地化。

### Changed
- 管理员日志/用量统计从内存抽样改为调用 billing 真实聚合,数字可信。
- 对账任务支持通过 `WithNotifier` / `WithRecipients` 选项装配通知;
  不配置通知端点时退化为仅日志模式(向后兼容)。

### Fixed
- 修复 relay 流式响应 logger 偶发空指针 panic。
- dashboard token 趋势 Y 轴在数值跨度大时改为紧凑单位显示。

## [0.1.1] - 2026-05-09

### Added
- 渠道余额刷新适配 OpenAI/DeepSeek/OpenRouter/SiliconFlow 等 provider。
- Docker builder stage 增加 `--platform=$BUILDPLATFORM` 多架构支持。
- `admin-api` 支持外部管理前端构建产物托管。

## [0.1.0] - 2026-05-06

首个公开版本,核心微服务边界确立:
- `relay-gateway`、`admin-api`、`identity-service`、`channel-service`、
  `billing-service`、`config-service`、`log-service`、`monitor-worker`、`notify-worker`。
- OpenAI 兼容 API 网关、用户/Token/额度/账务基本链路、Docker Compose 部署。
