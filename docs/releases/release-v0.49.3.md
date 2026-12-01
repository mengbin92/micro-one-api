# Micro-One API v0.49.3 发布公告

> 2026-12-01 · 上一版：[v0.49.2](./release-v0.49.2.md) · [GitHub Release](https://github.com/mengbin92/micro-one-api/releases/tag/v0.49.3)

v0.49.3 是 **PATCH 安全修复版本**。本版升级 Web 运行依赖 React Router 和开发依赖 cross-spawn。自托管实例可单独更新 Web 静态资源。

## 1. React Router 三项安全修复

Web 锁文件原先安装 `react-router@8.3.0`。Dependabot 和 Trivy 分别报告了以下三项上游漏洞。本版将依赖声明和锁文件一并升级至 `8.5.1`。 [依赖更新 PR #31](https://github.com/mengbin92/micro-one-api/pull/31)

| 漏洞 | 上游受影响的操作 | 严重度 |
|---|---|---|
| CVE-2026-139995 | 服务端渲染时展开路由清单，可能耗尽资源 | 高 |
| CVE-2026-139996 | turbo-stream 反序列化时可能污染对象原型 | 高 |
| CVE-2026-139994 | HTML 刷新跳转属性转义不足，可能导致跨站脚本 | 中 |

## 2. Windows 开发工具的命令注入修复

ESLint 的间接依赖 `cross-spawn@7.0.6` 在 Windows 启动批处理文件时存在命令注入风险。本版在 ESLint 允许的版本范围内将锁定版本升级至 `7.1.2`。影响范围为开发与构建工具。 [上游安全公告](https://github.com/advisories/GHSA-ghv9-86vm-4v8m)

## 兼容性说明

从 v0.49.2 升级可沿用现有 API、数据库结构和服务配置。

## 升级步骤

1. 检出 `v0.49.3`，在 `web/` 下使用 Node.js 24 执行 `npm ci` 和 `npm run build`。
2. 备份当前静态资源，按部署手册更新宿主机挂载的 Web 目录，最后切换入口页。 [部署手册](../deployment.md)
3. 访问需要登录的页面，确认匿名访问跳转至登录页，登录后可进入仪表盘。需要回滚时恢复静态目录备份。

## 验证

- `npm ls` 确认 Web 安装 React Router 8.5.1，ESLint 使用 cross-spawn 7.1.2。包含开发依赖的 `npm audit` 返回 0 条告警。
- `make verify` 全部门禁通过，包括 Go 单测与竞态检查、前端 817 项测试、229 项关键覆盖用例及生产构建。
- 桌面与移动端 Chrome 均通过匿名跳转和登录后进入仪表盘的回归。移动端菜单导航也通过验证。

## 完整变更日志

- `chore(deps): bump react-router`
- `chore(deps): update cross-spawn for Windows development`
- `docs(release): v0.49.3`
