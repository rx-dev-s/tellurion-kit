# TASKS 归档 — tellurion-kit（2026-12）

> **本文件是 `docs/TASKS.md` 的历史归档，进 git、不删除**。归档时间 2026-12-16；收录范围 = 2026-12 已收口（✅）的任务原文与当时的施工记录，**逐字搬入、未改写**（原文件 frontmatter 留在新台账；任务标题与正文原样保留）。

> **检索方式**：按任务 ID `grep -n "<ID>" docs/archive/tasks-archive-2026-12.md`；按 commit `grep -n "<sha>" docs/archive/tasks-archive-2026-12.md`；索引表在本节下方，含 ID / 标题 / 收口日期 / commit / 证据链接。

## 检索索引

| ID | 标题 | 收口日期 | commit / 正文所记哈希 | 证据链接 |
|---|---|---|---|---|
| `X-CI-BASELINE-PIN` | CI staticcheck 门与 test/-race 去重（kit 腿） | 2026-12-15 | 见本条施工记录 | [原文](#X-CI-BASELINE-PIN) |
| `AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION` | 沙箱能力声明 `SandboxCapabilities` | 2026-12-04 | 见本条施工记录 | [原文](#AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION)；`reports/v2/E-V39-3/` |
| `KIT-V2-W4-HMM-ESTIMATOR` | HMM 估计器 `statistics/process/hmm.go`（离线估计 + 滚动重估） | 2026-12-01 | `0c6573e` | [原文](#KIT-V2-W4-HMM-ESTIMATOR)；`reports/v2/E-V08-2/` |
| `KIT-V2-W4-PROCESS-ESTIMATOR` | 随机过程估计器 `statistics/process`（GBM/OU + 诊断） | 2026-12-01 | `364729d` | [原文](#KIT-V2-W4-PROCESS-ESTIMATOR) |
| `KIT-V2-W0-CAPABILITY` | 服务令牌 capability 声明 | 2026-12-01 | `7c83567` | [原文](#KIT-V2-W0-CAPABILITY) |

---

#### KIT-V2-W0-CAPABILITY · 服务令牌 capability 声明 [P0] ✅ 2026-12-01（`7c83567`）

> **2026-12-01 裁决（前提变更）**：上条「不新立单」针对的是**无消费方**的预埋。本单有真实消费方且已被设计点名：`tellurion-docs:docs/design/v2-0-implementation-design.md` §2.2 W0 的 `I-V02.P1` 明确要求「kit 增 capability claim + core `cmd/analysis` 校验」，且 core 已于 `9d99d6f` 落地消费面。按上条自己的「消费方有真实需求时才改」口径，本仓接单。

- **落点**：`auth/service_token.go`（`Capability` 闭集 + `IssueServiceTokenWithCapabilities` + `ParseServiceToken` 无声明即拒）、`auth/claims.go`、`auth/auth.go`；`CHANGELOG.md`、`docs/api-surface.txt`（`-update`，273 → 285 行）。
- **判据**：`go test ./auth -run TestServiceToken -v`（8 子用例：无声明/空声明/签发端越权/校验端越权/合法通过/线形状/白名单精确匹配/签名·过期·kind·禁用态不变）。
- **破坏性收紧（已知代价）**：`IssueServiceToken` 旧签名签出的令牌**不带声明、会被拒**；core 唯一调用点 `tools/issue_service_token.go` 已在同批改为必须显式给 `-capabilities`。CHANGELOG 已点名「谁被迫改代码」。
- **实测**：`go build/vet/test ./... -count=1` 全 0；总覆盖 86.6%（门 81%），`auth` 93.2%；守卫 `check_scope` / `check_release_matrix` / `check_surface_freeze` 全 0。
- **证据**：`reports/v2/E-V02-1/mutation-kit.log`（删「无声明即拒」分支 ⇒ exit 1，还原 SHA256 一致后 exit 0）。

#### KIT-V2-W4-PROCESS-ESTIMATOR · 随机过程估计器 `statistics/process`（GBM/OU + 诊断）[P0] ✅ 2026-12-01（`364729d`）

> **前提（2026-12-01）**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §V-06 把 `I-V06.P1/P2` 的落点钉在
> `kit:statistics/process/{gbm.go,ou.go,diagnostics.go}`，属 W4 串行组 ①；DAG 边为 `I-V06.P1/P2 → I-V08.P2` 与 `V-08.P3/P4 → I-V06.P3`。
> analytics 的 `I-V14.P2`（GARCH/GJR）与 `E-V06-2`（校准报告）已按 DAG 挂起等本单，明确不自写第二份估计器。

- **① 目标**：在 `statistics/process` 提供 GBM 与 OU 的参数估计与诊断，使下游能在**同一份口径**上做波动率路径生成、
  均值回归过滤与稳定性研究；预估不出来的输入必须显式失败，不许给「看起来合理」的参数。
- **② 上下文**：设计 §V-06 取证记录「kit `statistics` 只有 `basic/correlation/percentile/regression`，无 process 包」；
  `I-V06.P3/P4/P5` 的消费点（`pkg/risk/regime.go` 接 OU、`pkg/backtest` 的 GBM 基准与估计器版本快照）在 core，不在本仓；
  core 已收口 `I-V06.P3/P5`（`CORE-V2-V06-OU-CONSUMPTION` ✅ 2026-12-01）与 `I-V06.P4`（`CORE-V2-V06-PROCESS-PROVENANCE` ✅ 2026-12-01），现状见 §二 跨仓指针。
- **③ 要求**：`FitGBM(prices, dt)` 用对数收益的闭式高斯 MLE（`σ=s/√dt`、`μ=mean/dt+σ²/2`）；`FitOU(series, dt)` 用 AR(1)
  精确离散化反解（`θ=-ln b/dt`、`μ=a/(1-b)`、`σ=√(2θ·Var(e)/(1-b²))`）；`Diagnose()` 给逐参数 95% CI、残差 Ljung-Box、
  分半稳定性并输出 `Usable`/`Reasons`；`dt` 与全部参数由调用方显式传入，**不内置年化窗口或交易日历**；结果全部
  `float64`/`int` + JSON tag，供 analytics 直接消费（纯数值层，不含业务语义）。
- **④ 约束与非目标**：不在本仓做 GARCH（归 analytics `I-V14.P2`）、不做 HMM（`I-V08.P2`）、不做 Hawkes（`V-07` ⏸）、
  不碰 core / risk 的消费点、不碰 `internal/repoguard/**`；不引第三方数值库（闭式估计，无迭代求解器）。
- **⑤ 验收**：`go test ./statistics/process -run TestParameterRecovery -v` 与 `-run TestDiagnostics -v`——两条用例都真跑命中
  （已知参数序列估回容差内 / 误用序列判不可用），不是零匹配即绿；全包覆盖 92.1%；本仓 `go build ./... && go vet ./... && go test ./... -count=1`
  全 0；`check_scope` / `check_release_matrix` / `check_surface_freeze` 全 0。
- **⑥ 边界**：估计器口径归本仓（纯数值），分布层生成与报告归 analytics，消费点接线归 core；本单只落 kit 侧估计器与诊断。
- **实测**：GBM 恢复 drift 0.495916（真值 0.5）/ volatility 0.994019（真值 1.0）；OU 恢复 θ 1.962329 / μ 1.002271 / σ 0.492223
  （真值 2 / 1 / 0.5）；`TestDiagnostics` 5 个子场景覆盖「区间覆盖真值 / 把 OU 当 GBM 判不可用 / 前后半段回归速度不同判不稳定 /
  半段压平判稳定性缺失 / 零值拟合不给假可用」；`docs/api-surface.txt` 285 → 300 行。
- **破坏验证**（临时目录副本，不在共享工作树）：删 `σ²/2` 修正 ⇒ drift 恢复红（误差 0.498）；OU 方差改成 `√Var(e)` ⇒
  波动率红（0.246 对 0.5）；Ljung-Box 恒过 ⇒ 误用用例红；稳定性恒过 ⇒ 突变用例红；逐字节还原后全绿。
- **发版**：`v0.6.0`（2026-12-01，annotated tag 打在 `main` 上并 push）——与 `KIT-V2-W0-CAPABILITY` 两项 MINOR 一并发出；下游 analytics / core 的 pin 门槛自此为 `v0.6.0`。
- **外仓项（已收口，只留指针）**：`I-V06.P3/P5`（core `pkg/risk/regime.go` 接 OU、失败标「不可用」）与 `I-V06.P4`（`pkg/backtest/provenance.go`
  增估计器版本/窗口/参数）**不在本仓**；core 已收口（`CORE-V2-V06-OU-CONSUMPTION` / `CORE-V2-V06-PROCESS-PROVENANCE` ✅ 2026-12-01，
  core 现 require 本仓 `v0.9.1`），退出信号见 §二 跨仓指针。

#### KIT-V2-W4-HMM-ESTIMATOR · HMM 估计器 `statistics/process/hmm.go`（离线估计 + 滚动重估）[P0] ✅ 2026-12-01（`0c6573e`）

> **前提（2026-12-01）**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §V-08 把 `I-V08.P2`（离线估计：
> Baum-Welch、BIC、多起点）与 `I-V08.P6`（滚动重估 + 稳定性阈值）钉在 `kit:statistics/process/hmm.go`，属 W4；
> DAG 边为 `I-V06.P1/P2 → I-V08.P2 → I-V08.P3/P4 → I-V06.P3`。core 的在线滤波与 analytics 的 `E-V08-3` 都在等这一份。

- **① 目标**：在 `statistics/process` 提供高斯隐马尔可夫模型的历史窗估计、因果滤波与滚动重估稳定性判定，
  使下游能在**同一份口径**上做状态推断；状态数必须由判据选出，估不出来 / 不收敛必须报错且**不返回参数**。
- **② 上下文**：设计 §V-08 取证记录「`pkg/risk/regime.go` 是 MA+波动规则，无 HMM 估计与滤波；kit 无 HMM；
  analytics 无 regime 研究文件」。`I-V08.P1/P3/P4` 的落点在 core `pkg/risk`，`P5` 在 analytics，均不在本仓；
  `P3` 已随 core `CORE-V2-V08-HMM-CONSUMPTION` ✅ 2026-12-15 收口、`P5` 随 analytics ✅ 2026-12-01 收口，`P1` 只落因果两维（更宽特征集未交付），现状见 §二 跨仓指针。
- **③ 要求**：`FitHMM(observations, asOf, HMMOptions)` 只读 `[asOf-Window, asOf)`；`Window` 无默认值；3 个确定性初值 +
  BIC（`-2logL + k·ln n`）选状态数；对数域前向-后向、固定求和顺序、无 map、无随机数；`Filter` 只做前向因果滤波；
  `HMMRollingStability` 以合并标准差 / 概率为单位判定均值与转移漂移；结果全部 `float64`/`int` + JSON tag。
- **④ 约束与非目标**：不碰 core / analytics 的消费点（`pkg/risk/{regime.go,regime_filter.go,policy.go,manager.go}`、
  `internal/analysis/regime_study.go`）、不碰 `internal/repoguard/**`、不引第三方数值库、不内置交易日历或重估频率默认口径。
- **⑤ 验收**：`go test ./statistics/process -run TestHMMFit -v`（三档真值 -3/0/3 估回 -2.9603/-0.0140/3.0025，
  标准差 0.4875/0.5105/0.5078，自转移 0.9845；BIC 在 1..5 中选出 3；高斯数据只选出 1 档；未来数据不改历史窗结论；
  两次滤波逐位一致）与 `-run TestHMMStability -v`（稳定漂移 0.0366/0.0441 判可用；结构突变漂移 5.2278 判不可用）；
  本包覆盖 89.7%、全仓 87.5%（门 81%）；`go build/vet/test ./... -count=1` 全 0；三条护栏全 0。
- **⑥ 边界**：估计器与稳定性判据归本仓（纯数值），特征与在线推断归 core，OOS 增益与报告归 analytics；
  本仓只保证输出可被原样消费，不解释结果、不带业务命名。
- **实测**：`Selection` 候选 BIC 1/2/3/4/5 档 = 4422.91 / 2347.70 / 1571.79 / 1627.48 / 1693.09，选中 3 档；
  `docs/api-surface.txt` 300 → 311 行；稳定性报告 `reports/v2/E-V08-2/stability.md`（`go run ./tools/hmm_stability_report` 重跑）。
- **破坏验证**（`%TEMP%` 副本，不在共享工作树）：窗口终点改成 `len(observations)` ⇒ 历史窗用例红；滤波加入 backward
  项 ⇒ 逐位一致用例红；丢掉 `converged` 判定 ⇒ 不收敛用例红；漂移阈值恒过 ⇒ 稳定性用例红；状态数判据写死 2 档 ⇒
  参数恢复用例红。五条全 KILLED，`hmm.go` 还原后 SHA256 与基线一致；证据 `reports/v2/E-V08-2/mutation-kit.log`。
- **发版**：`v0.7.0`（2026-12-01，annotated tag 打在 `main` 上并 push；tag 对象 `98cbba3` → commit `85c5150`）。
  可解析实测：`git ls-remote --tags origin` 见 `refs/tags/v0.7.0` 与 `^{}`（= `85c5150`）、`go list -m …@v0.7.0` 命中、
  `GOPROXY=direct go list -m -versions` 列出到 `v0.7.0`、仓外临时模块 `go get …@v0.7.0` 后 `go run` 成功调 `FitHMM`/`Filter`。
  下游 core `I-V08.P3/P4` 与 analytics `E-V08-3` 的 pin 门槛自此为 `v0.7.0`。
- **外仓项（已收口，只留指针）**：`I-V08.P1/P3/P4`（core）与 `P5`（analytics）**不在本仓**；`P3` 已随 core `CORE-V2-V08-HMM-CONSUMPTION`
  ✅ 2026-12-15 收口、`P5` 已随 analytics ✅ 2026-12-01 收口；`P1` 的更宽特征集与 `P4` 的装配接线仍挂起，退出信号见 §二 跨仓指针。


#### AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION · 沙箱能力声明 `SandboxCapabilities` [P0] ✅ 2026-12-04

> **前提（2026-12-04）**：`tellurion-docs:docs/design/v2-0-implementation-design.md` §V-39（`I-V39.P3`）
> 与 §3 `E-V39-3` 要求把「网络隔离不支持」变成机器可读事实；设计原文标注该项「门禁未建」。
> 本仓此前无此单号（本次落码时一并补记）。

- **① 目标**：让「沙箱不支持网络出网隔离 / 文件系统 chroot / syscall 过滤」成为消费方与门禁可读的数据，
  而不是 `runner.go:53-65` 的注释；已实现的 timeout / memory / CPU / 进程限制按平台如实声明。
- **② 上下文**：`sandbox/runner/runner.go` 威胁模型已写明三项 ❌（需网络命名空间 / CAP_SYS_ADMIN / seccomp-bpf），
  POSIX 用 `sh -c 'ulimit …; exec'` 在子进程内套 rlimit，Windows 用 Job Object 且 `open_files` / `file_size`
  无等价物，以拒绝而非静默丢弃处理（`ErrLimitsUnsupported` / `WithAllowUnenforcedLimits`）。
- **③ 要求**：新增导出 `SandboxCapabilities() Declaration`（`Declaration.Platform` = `runtime.GOOS`，
  条目 `Capability{Name,Support,Detail}`，`Support` ∈ `unsupported|supported|partial|conditional`）；
  至少 `network=unsupported`、`filesystem_chroot=unsupported`、`syscall_filter=unsupported`；
  限制类条目由**同一张** `limitSupport()` 表同时渲染声明与 `unenforceableLimits()` 拒绝集合（单事实，不双写）。
- **④ 约束与非目标**：不改 `sandbox/runner` 既有隔离语义（不新增命名空间 / chroot / seccomp）；
  不以「声明支持」来让门禁变绿；不碰 `statistics/process`；不推 tag、不改 consumer pin。
- **⑤ 验收**：`go test ./sandbox/runner -run 'TestCapabilityDeclared|TestCapabilityDeclarationMatchesRuntime|TestRun_' -count=1 -v`、
  `go test ./... -count=1`、`go run ./tools/check_scope` / `check_surface_freeze` / `check_release_matrix` 全 0；
  两条破坏验证（`network` 声明改 `supported` ⇒ 红；断开声明与运行时的派生关系 ⇒ 红）逐字节还原后复绿。
- **⑥ 边界**：能力声明归本仓（`sandbox/runner`）；消费方如何据此拒绝作业（如 MCP 沙箱选型）归 core / agent。
- **落点**：`sandbox/runner/capability.go`（`Support` 闭集 + 十个 `Capability*` 名 + `Capability` / `Declaration` /
  `SandboxCapabilities` / `Declaration.Get`）、`capability_test.go`、`rlimit_posix.go` / `rlimit_windows.go`
  （各加 `limitSupport()` 与 `platformCapabilities()`；Windows `unenforceableOnWindows` 并入 `unenforceableLimits`）、
  `runner.go` 威胁模型注释指向声明；`CHANGELOG.md`、`docs/api-surface.txt`（`-update`，311 → 330 行）、
  `docs/api-schema.md` §1 的 `sandbox` 行。
- **实测**（2026-12-04 本机 Windows/amd64, go1.26.11）：`go build ./...` / `go vet ./...` / `gofmt -l` 全 0；
  `go test ./sandbox/runner -run 'TestCapabilityDeclared|TestCapabilityDeclarationMatchesRuntime|TestRun_' -count=1 -v`
  全 PASS（含 `TestRun_JobObjectCPUTimeLimitIsEnforced` 4.46s）；`go test ./...` 全 0；
  `check_surface_freeze` 首次报 `0 行消失 + 19 行新增`，`-update` 后 330 行逐行一致。
- **破坏验证**：`reports/v2/E-V39-3/mutation.log`（刀 1 `network` → `supported` ⇒ `TestCapabilityDeclared` 红；
  刀 2 删 `unenforceableLimits` 派生 ⇒ Windows 四红；逐字节还原后复绿）。
- **应发版本**：`v0.8.0`（MINOR，只增）。已于 2026-12-06 发版并 push（annotated tag `56e6ed8` → commit `d9b8a85`）；未改 contracts/core/agent 的 pin。

#### X-CI-BASELINE-PIN · CI staticcheck 门与 test/-race 去重（kit 腿）[P3] ✅ 2026-12-15

> **来源**：`tellurion:docs/TASKS.md` `X-CI-BASELINE-PIN` ③ 与「对侧仓要求」——kit 是 core 台账点名「CI 未被改动」的仓之一。core 侧 staticcheck 因存量 U1000 成片另立单，**本单只做 kit，不改 core**；core 台账状态回写也不在本单。

- **① 目标**：给 kit CI 装一道真实执行的 staticcheck 全包门；同时收敛「全量 `go test` + 全量 `go test -race`」跑两遍同一套件的重复。
- **② 上下文**：kit CI 原先只有 `gofmt` / `go build` / `go vet` / 三条随仓护栏 / `go test` 覆盖率门 / `go test -race`，`grep staticcheck .github/` 零命中；KT-12 明文要求 `-race` 覆盖面为**全仓所有包**，不允许缩到 `auth` / `httpserver` / `db`。
- **③ 要求**：staticcheck 钉 `v0.8.2`（与 data / risk / strategy / contracts CI 已验证版本一致，2026-12-15 实测与本仓 `go 1.26.12` 兼容），`./...` 全包执行，不用 `@latest`、不缩包；覆盖率门并入同一次 `-race` 执行，套件只跑一遍。
- **④ 约束与非目标**：不改 core；不引入新工具；不清 core 的存量 finding；不以 `//nolint` 大面积压 finding、不降检查级别。
- **⑤ 验收**：`.github/workflows/ci.yml` 的 PR job 有 staticcheck 步且本地 `go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...` EXIT=0；`go build ./...` / `go vet ./...` / `go test ./... -count=1` 全 0；覆盖率门仍 ≥ 81%；`-race` 腿在 CI 上真实执行（本机无 gcc，本地不作为证据）。
- **⑥ 边界**：CI 与命令文档（`README.md` / `AGENTS.md` §2）同步；core 台账回写归 core 单。
- **存量 finding 处置（如实登记）**：安装前实测 4 条——`httpclient/client_test.go:504` S1039、`otel/otel_test.go:76` SA1019（`attribute.Value.Emit`）、`sandbox/staticcheck/staticcheck.go:150` U1000（未用字段 `lineRE`）、`httpclient/client.go:38` SA1019（读 `logging.Logger` 兼容壳）。前三条直接修正（未用字段删除、测试改用 `Value.String()`、去掉多余 `fmt.Sprintf`，并清掉因此未用的 `fmt` import）；第四条 `httpclient.New` 没有 logger 注入点，读兼容壳是当前**唯一保持行为不变**的来源，故保留单行 `//lint:ignore SA1019` 并写明「待 v1.0.0 删除薄壳前补注入点」，未用 `//nolint` 批量压制。
- **实测（2026-12-15 本机 linux/amd64，go1.26.12）**：`gofmt -l .` 空；`go build ./...` / `go vet ./...` EXIT=0；`go run …staticcheck@v0.8.2 ./...` **EXIT=0（0 finding）**；`go test ./... -count=1 -coverprofile=…` EXIT=0、总覆盖 **87.3%**（门 81%）；`-race` 因本机无 C 编译器无法本地执行，按 KT-12 以 CI 输出为准。
