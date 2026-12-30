## Baili Workflow

本项目使用 `.baili/` 维护统一开发档案（本地 Markdown，零外部依赖）：
- 定位与术语：`.baili/PROJECT.md`
- 结构与命令：`.baili/MAP.md`
- 任务看板：`.baili/TODO.md`
- 决策与护栏：`.baili/DECISIONS.md`

常用命令：`/baili`（导航）、`/baili-scan`（更新结构）、`/baili-add`（插单）、`/baili-do`（单步执行）、`/baili-dodo`（过夜连跑）、`/baili-fix`（修 Bug 固护栏）、`/baili-done`（验收收尾）。

## 安全红线（不可违背）

1. **端口统一使用 `7010`**：默认端口固定为 `share.DefaultPort = 7010`；旧版配置遗留的 `7000` 自动迁移到 `7010`。
2. **严禁绑定 `0.0.0.0` / `::` / 公网 IP**：默认监听模式固定为 `share.DefaultHost = "lan"`，仅显式绑定本机局域网私有 IP（RFC1918）与 `127.0.0.1`。
3. **四层防外网护栏不可削弱**：配置校验（`ValidateAndNormalizeBindHost`）、Socket 绑定（`listenSingleIP` / `ListenLANWithFallback`）、HTTP 来源拦截（`withLANOnlyGuard` & `Manager.Handler` 仅放行回环/RFC1918/ULA/链路本地）、防火墙放行规则（Windows `remoteip=10.0.0.0/8,172.16.0.0/12,192.168.0.0/16`，Linux `ufw` 仅限私网段）。
4. **门禁守护**：`scripts/check.ps1` 与 `scripts/check.sh` 强制校验 `DefaultPort = 7010`、`DefaultHost = "lan"` 且禁止 `config.go` / `main.go` 出现 `"0.0.0.0"`。

## 变更与修复记录规范（Release 联动）

1. **每次修复问题必记入 `CHANGELOG.md`**：完成任意 Bug 修复（包括 `/baili-fix` 或日常修复）后，必须在 `CHANGELOG.md` 的 `## [Unreleased]` → `### 问题修复` 下以列表形式（`- **模块/现象**：修复说明`）追加一条面向用户的记录。
2. **用户可见新功能与安全改动同步记录**：完成新功能或重要加固/优化（如 `/baili-do`）后，同步追加到 `## [Unreleased]` 下对应的 `### 新功能` / `### 安全加固` / `### 性能优化` 列表。
3. **发布 Release 自动贴出列表**：打 Tag 发布前将 `## [Unreleased]` 条目归档至 `## v<版本号> - YYYY-MM-DD`（保留空的 `## [Unreleased]`）；`.github/workflows/release.yml` 自动调用 `cmd/release-helper notes --changelog CHANGELOG.md`，将对应版本（未归档时自动回退 `[Unreleased]`）的修复与更新列表嵌入 Release 正文的 `## 本次更新` 区块。
