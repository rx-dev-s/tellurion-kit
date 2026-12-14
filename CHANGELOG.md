# CHANGELOG — tellurion-kit

> 本仓的版本账本。**每个发版一节**，标题格式固定 `## [vX.Y.Z] - YYYY-MM-DD`（`tools/check_release_matrix` 按它和 README 兼容矩阵、`git tag` 三方对拍）。
> 未发版的改动记在 `## [Unreleased]` 下，发版时把那一节的内容搬进新版本节。
> 规则口径见 [`README.md`](README.md) 的「版本规则」（源头：`tellurion:docs/TASKS.md` QT-19 ③）。
> breaking 的条目必须写成「破坏性：<旧 → 新>」，光写「改了签名」不算留账。
> ⚠️ 本仓在最底层：一条 breaking 会同时打到 contracts / core / agent，所以「谁被迫改代码」要写在条目里。

## [Unreleased]

## [v0.9.1] - 2026-12-15

### 修复（PATCH：`otel` base-URL 默认路径，X-QA-AGENTIC-OPS P3 follow-up）

- **问题（2026-12-14 集群内实测）**：`OTEL_EXPORTER_OTLP_ENDPOINT` 按 OTLP 规范是 **base URL**（不含路径），
  但 `otel.NewProvider` 把 `Config.Endpoint` 直传 `otlptracehttp.WithEndpointURL`，而后者把入参当
  **完整 URL**。路径为空时请求落到根 `/`，Tempo 回 `404 page not found`，span 全被静默丢弃
  （analysis 日志：`traces export: failed to send to http://tempo...:4318/: 404 Not Found`）。
- **修复**：`NewProvider` 经 `traceEndpointURL` 归一化 endpoint —— 路径为空或只有 `/` 时补规范路径
  `/v1/traces`；显式给了路径的调用方一字不改。非法 URL 原样交给 exporter 报错，不在本层吞掉坏配置。
- **口径**：`Config.Endpoint` 现在同时接受 base URL 与完整 URL 两种形态（之前只有后者成立）。
  已按集群实测把 `/v1/traces` 写进 workload 的 8 个消费方**零影响**（路径非空 ⇒ 不改写）。
- **判据**：`go test ./otel -run 'TestTraceEndpointURL|TestNewProviderPostsToDefaultTracesPath|TestNewProviderKeepsExplicitTracesPath' -v`
  —— 表格 7 腿（base / 根斜杠 / 空白 / 查询串 / 两种显式路径 / 非法 URL）+ 两条**真 exporter** 腿
  （OTLP/HTTP 请求实际打到 `/v1/traces`；显式路径不被二次拼接）。破坏验证：去掉 `traceEndpointURL`
  直接传 `cfg.Endpoint` ⇒ base-URL 两条腿红（请求落在 `/`），还原复绿。
- **谁被迫改代码**：无。这是路径归一化，导出面零变化（`docs/api-surface.txt` 未动）。
- **已发版**：`v0.9.1`（PATCH），2026-12-15 打 annotated tag 并 push（`main` 上）。
  8 个消费仓升 pin 属各仓台账动作，不在本单（X-QA-AGENTIC-OPS 本单只有 ui / kit 两仓）。

## [v0.9.0] - 2026-12-14

### 新增（MINOR：`otel` 追踪接线包，ADR-054 D5）

- **ADR-054 D5（2026-12-14）**：新增包 `otel`，把 12 个仓的追踪接线收成一份共享机制：
  `Init` / `NewProvider`（OTLP HTTP exporter、`ParentBased(TraceIDRatioBased)` 采样、resource 只写
  `service.name` / `service.version`）、`ConfigFromEnv`（只读标准 `OTEL_*`：`OTEL_SERVICE_NAME`、
  `OTEL_EXPORTER_OTLP_ENDPOINT`、`OTEL_TRACES_SAMPLER_ARG`、`OTEL_EXPORTER_OTLP_INSECURE`）、
  gin 与 stdlib 两版 server span 中间件（入站 `traceparent` 优先、`X-Request-ID` 记为 `http.request_id`
  属性、`trace_id` 回写 `X-Trace-ID`）、出站 `Transport`（注入 `traceparent`）。
- **零值可用、无端点不报错**：不给 `Endpoint` 也不给 `Exporter` 时返回 no-op，但仍安装
  `tracecontext + baggage` propagator——本地开发不连 Tempo 是常态，但 traceparent 不能在这一跳断。
- **采样率 0 仍注入 traceparent**（只是不导出）：采样不该破坏链路关联，有专门用例钉住。
- **只增不改**：`observability` 包一行未动；新包单向依赖 `observability`（只在 `Transport` 里读
  `RequestIDFromContext`），不新增反向边。
- **谁被迫改代码**：无。消费方（core / agent / 各服务仓）在 kit 发版升 pin 后才可接线；未升 pin 的仓零影响。
- **应发版本**：`v0.9.0`（MINOR）。**已发版**：2026-12-14 打 annotated tag 并 push（`main` 上）。
- 同批：`tools/check_scope` 的登记包清单加入 `otel`（14 包），夹具与 `docs/SCOPE.md` §3 同步。

## [v0.8.0] - 2026-12-04

### 新增（MINOR：沙箱能力声明 `SandboxCapabilities`，E-V39-3 / I-V39.P3）

- **E-V39-3（2026-12-04）**：`sandbox/runner` 新增机器可读的能力声明
  `SandboxCapabilities() Declaration`，把 `runner.go` 威胁模型注释里的事实变成可被消费方与门禁读取的数据。
  `network` / `filesystem_chroot` / `syscall_filter` 在**所有平台**都是 `unsupported`——不是「尚未实现」：
  三者分别需要网络命名空间、chroot/CAP_SYS_ADMIN、seccomp-bpf，本包不使用这些内核设施，因此
  **如实声明、不补能力**。已实现的限制按平台如实声明为 `supported` / `partial` / `conditional`：
  POSIX 的 `memory` / `cpu_seconds` / `open_files` / `file_size` 为 `supported`，`process_count` 为
  `conditional`（依赖 `/bin/sh` 有 `ulimit -u`，dash 没有，缺则 fail-closed）；
  Windows 的 `memory` / `cpu_seconds` / `process_count` 为 `partial`（Job Object 生效但有实测偏差，
  见各条 `Detail`），`open_files` / `file_size` 为 `unsupported`（Job Object 无对应能力），
  `process_group` 为 `conditional`（无 Setsid 等价物，仅当请求了限制、创建了 `KILL_ON_JOB_CLOSE`
  Job Object 时子进程才不会活过守护进程）。`timeout` 全平台 `supported`。
- **声明与行为同源（不是注释）**：per-`Limits` 条目由各平台 `limitSupport()` 表渲染，
  `prepareArgv()` 的拒绝集合由**同一张表**派生的 `unenforceableLimits()` 决定——「声明不支持」与
  「运行时不接受、或走 `WithAllowUnenforcedLimits` 时如实报告为已丢弃」是一个事实。POSIX
  `prepareArgv()` 另加 fail-closed 一致性检查：若某能力被声明 `unsupported` 却仍会被套用，直接拒绝运行。
- **判据**：新增 `TestCapabilityDeclared`（逐平台**字面值**断言十条能力 + JSON 形状可序列化，不拿声明
  自证声明）与 `TestCapabilityDeclarationMatchesRuntime`（逐 `Limits` 字段驱动 `prepareArgv`，对齐声明、
  并校验 opt-in 只降级声明为 `unsupported` 的那一子集）。既有 `TestRun_` 行为用例一条未动。
- **只增不改**：`Run` / `Limits` / `Options` / `Runner` 行为与签名一行未动；Windows 内部函数
  `unenforceableOnWindows` 并入 `unenforceableLimits`（未导出，消费方无感）。导出面基线
  `docs/api-surface.txt` 311 → 330 行（+19）。
- **应发版本**：`v0.8.0`（MINOR）。已于 2026-12-06 发版并 push（annotated tag `56e6ed8` → commit `d9b8a85`）；未改 consumer pin。

## [v0.7.0] - 2026-12-01

### 新增（MINOR：HMM 隐马尔可夫估计与稳定性判定，I-V08.P2/P6）

- **V-08.P2/P6 / E-V08-1、E-V08-2（2026-12-01）**：`statistics/process` 在既有 GBM/OU 之上补 HMM 切片——
  `v2-0-implementation-design.md` §V-08 点名的 kit 侧落点（W4）。**只增不改**：GBM/OU 与诊断一行未动。
  - 新导出：`FitHMM(observations [][]float64, asOf int, HMMOptions) (HMMFit, error)`、
    `(HMMFit).Filter(observations [][]float64) (HMMFilterResult, error)`、
    `HMMRollingStability(observations [][]float64, asOf int, HMMOptions, HMMRollingOptions) (HMMStability, error)`、
    `HMMOptions` / `HMMFit` / `HMMCandidate` / `HMMFilterResult` / `HMMRollingOptions` / `HMMRefit` / `HMMStability`，
    以及哨兵 `ErrNotConverged`（不收敛）。结果全是 `float64` / `int` + JSON tag，不含业务命名。
  - **拟合只用历史窗**：`FitHMM` 只读 `observations[asOf-Window:asOf]`；`Window` **没有默认值**（不写即
    `ErrInvalidInput`），`asOf` 必须显式给——「用到今天为止的数据」是调用方写下来的决定，不是库的隐式行为。
    同 `asOf` 下往序列尾部追加未来观测，拟合结果**逐位不变**（`math.Float64bits` 比对，不是容差比对）。
  - **确定性**：Baum-Welch 用 3 个**固定**初值网格（分位数 / 均值按合并标准差等距铺开），对数域前向-后向递推、
    固定求和顺序、**无随机数、无 map 遍历**；两次拟合、两次滤波、重建模型后滤波都必须逐位一致。
  - **状态数有判据**：对 1..`MaxStates`（默认 5、上限 10）每档做多起点拟合，按
    `BIC = -2·logL + k·ln(n)`（`k = (K-1) + 2·K·d + K·(K-1)`）取最小；未收敛的档 BIC 记 `+Inf` 不参与比较。
    `HMMFit.Selection` 把每档的候选与 BIC 一起返回，报告可直接引用。
  - **失败一律不返回参数**：不收敛 ⇒ `ErrNotConverged`；状态占用低于 `MinOccupancy`（默认 2%）、某维无离散度、
    两状态退化成同一高斯 ⇒ `ErrNotIdentified`；窗口短于 30 或长于 as-of 可见数据 ⇒ `ErrInsufficientData`。
    返回的 `HMMFit` 是零值，不给「看起来合理」的数。
  - **稳定性（防过拟合）**：`HMMRollingStability` 在 `asOf, asOf-Step, …` 上滚动重估，相邻两次比较
    均值漂移（以新窗口合并标准差为单位，默认阈值 0.5）与转移漂移（概率单位，默认阈值 0.5），
    状态数变化直接判不可用；超阈时 `Usable=false`，`Reasons` 写明哪一对窗口、超了多少。
  - **谁该跟着动**：core 的 `I-V08.P3`（`pkg/risk/regime_filter.go` 在线滤波）与 `I-V08.P4`（regime 路由）
    要消费 `FitHMM`，pin 必须 ≥ **`v0.7.0`**；analytics 的 `E-V08-3` 要复跑本仓稳定性判据，也须 ≥ `v0.7.0`。
    只用 GBM/OU 的 `I-V06.P3/P4/P5` 停在 `v0.6.0` 即可；停在 `v0.6.0` 却调 `FitHMM` 会 `go build` 找不到符号。
  - 验收：`go test ./statistics/process -run TestHMMFit -v`（三档真值 -3 / 0 / 3 估回 -2.9603 / -0.0140 / 3.0025，
    标准差 0.4875 / 0.5105 / 0.5078，自转移 0.9845；BIC 在 1..5 中选出 3——1 档 4422.91、2 档 2347.70、3 档 1571.79、
    4 档 1627.48、5 档 1693.09；高斯数据只选出 1 档；未来数据不改历史窗结论；两次滤波逐位一致）；
    `-run TestHMMStability -v`（稳定数据漂移 0.0366 / 0.0441 判可用；均值整体平移后漂移 5.2278 判不可用）。
    本包覆盖 89.7%，全仓 87.5%（门 81%）。
  - 破坏验证（`%TEMP%` 副本内改坏→红→逐字节还原→绿，不在共享工作树）：窗口终点改成 `len(observations)`
    ⇒ 历史窗用例红；滤波改成平滑 ⇒ 逐位一致用例红；丢掉 `converged` 判定 ⇒ 不收敛用例红；漂移阈值恒过 ⇒
    稳定性用例红；状态数判据写死成 2 档 ⇒ 参数恢复用例红。五条全部 KILLED，`hmm.go` 还原后
    SHA256 与基线一致（`72C1392…3A923`）。证据：`reports/v2/E-V08-2/mutation-kit.log`。
  - 稳定性报告：`reports/v2/E-V08-2/stability.md`，由 `go run ./tools/hmm_stability_report` 现场生成
    （数据是固定种子的合成序列——本仓不含行情数据；真实行情校准属 analytics 的 `E-V06-2`），
    报告里写明数据、窗口、判据、阈值与两个场景的判定，并记录重估频率由调用方定（本仓不内置交易日历）。
  - 基线：`docs/api-surface.txt` 随本条 `-update`（300 → 311 行指纹），`docs/SCOPE.md` §3 `statistics` 行、
    `docs/api-schema.md` §1/§2、`docs/ARCHITECTURE.md` §8/§9 同步。
  - 未覆盖（如实登记，落点不在本仓）：`I-V08.P1` 特征与因果标准化在 core `pkg/risk/regime.go`；
    `P3` 在线推断在 core `pkg/risk/regime_filter.go`；`P4` 消费在 core `pkg/risk/{policy,manager}.go`；
    `P5` OOS 验证在 analytics `internal/analysis/regime_study.go`（产物 `reports/v2/E-V08-3/regime-study.md`）。
    四条的重开条件 = 各自仓接入本版 `FitHMM` 并建出门禁（`TestRegimeFeaturesCausal` / `TestHMMFilter` /
    `TestRegimeRouting` / E-V08-3 报告），本仓不为它们预埋代码。

## [v0.6.0] - 2026-12-01

### 新增（MINOR：服务令牌的 capability 声明，I-V02.P1）

- **V-02.P1 / E-V02-1（2026-12-01）**：`auth` 包新增 capability 机制——服务令牌除了「是谁」（role）
  还能声明「能做什么」，这是控制面 / 执行面唯一的权限边界。
  - 新导出：`Capability`（`CapDataRead` / `CapDataWrite` / `CapRunRead` / `CapRunExecute` / `CapAuditWrite`）、
    `Capability.Valid()`、`KnownCapabilities()`、
    `(*TokenService).IssueServiceTokenWithCapabilities(string, string, time.Duration, []Capability) (string, error)`、
    `(*TokenService).ParseServiceToken(string) (*Claims, error)`；
    `Claims` 增 `Capabilities []Capability`（`omitempty`，线形状是 `"capabilities":["run:execute","data:read"]`）。
  - 白名单是**闭集**，逐字匹配：无声明 / 声明为空 / 声明不在白名单 一律拒绝（`ErrMissingCapabilities` /
    `ErrUnknownCapability`），签发与校验两端都拒，绝不默认放行。
  - **破坏性（老令牌 → 新令牌）**：`ParseServiceToken` 拒绝 V-02 之前签发的、不带 `capabilities` claim 的
    服务令牌。`IssueServiceToken` 保留原签名（只用于仍在走通用 `Parse` 的调用方），新代码必须用
    `IssueServiceTokenWithCapabilities` 重新签发。**谁被迫改代码**：core 的 `cmd/analysis` 路由策略与各服务
    的服务账号签发脚本要在升级 kit 后重新签发令牌，否则服务间调用在 `ParseServiceToken` 处 401。
  - 验收：`go test ./auth -run TestServiceToken -v`（8 个子用例：无声明被拒 / 空声明被拒 / 签发端越权被拒 /
    签发端空声明被拒 / 校验端越权被拒 / 合法能力通过 / 白名单精确匹配 / 签名过期 kind 行为不变）。
  - 破坏验证：去掉 `ParseServiceToken` 里「无声明即拒」那一段 ⇒ `TestServiceToken` 红；逐字节还原
    （SHA256 一致）后复绿。基线：`docs/api-surface.txt` 随本条 `-update`（273 → 285 行指纹）。

### 新增（MINOR：随机过程估计器子包 `statistics/process`，I-V06.P1/P2）

- **V-06.P1/P2 / E-V06-1（2026-12-01）**：新增子包 `statistics/process`——GBM 与 OU 的参数估计与诊断，
  是 `v2-0-implementation-design.md` §V-06 点名的 kit 侧落点（W4）。**只增不改**：父包 `statistics` 一行未动。
  - 新导出：`FitGBM(prices []float64, dt float64) (GBMFit, error)`、`FitOU(series []float64, dt float64) (OUFit, error)`、
    `GBMFit` / `OUFit`（`Drift` / `Volatility` / `MeanReversion` / `LongRunMean` / `Dt` / `SampleSize` / `LogLikelihood`）、
    `(*).Residuals()`、`(*).Diagnose() (Diagnostics)`、`Diagnostics`（`Usable` / `Reasons` / `Intervals` / `Autocorrelation` / `Stability`）、
    `ParameterInterval`、`Autocorrelation`、`Stability`，以及哨兵 `ErrInvalidInput` / `ErrInsufficientData` / `ErrNotIdentified`。
  - 估计口径是**闭式**而非迭代：GBM 用对数收益的高斯 MLE（`σ = s/√dt`、`μ = mean/dt + σ²/2`，σ²/2 修正显式保留）；
    OU 用 AR(1) 精确离散化反解（`b = exp(-θ·dt)`、`a = μ(1-b)`、`σ² = 2θ·Var(e)/(1-b²)`）。
    `dt` 由调用方显式传入——不内置年化窗口、交易日历或「一步 = 一天」的约定。
  - 不可识别一律报错：常量序列、`b ≥ 1` 的单位根 / 爆炸序列、`b ≤ 0`、方差不可识别 ⇒ `ErrNotIdentified`，
    不返回看起来合理的参数（SCOPE §3 的禁入项）。
  - `Diagnose()` 给 95% 置信区间（OU 用 AR(1) 的 `(a,b)` 协方差矩阵做 Δ 法传播）、残差 Ljung-Box
    （卡方临界值用 Wilson–Hilferty 近似）、分半稳定性；任一项不过 ⇒ `Usable=false`，`Reasons` 里写清是哪一项、超了多少。
  - **谁该跟着动**：`tellurion-analytics`（`I-V14.P2` GARCH/GJR、`E-V06-2` 校准报告）与 `tellurion` core
    （`I-V06.P3/P4/P5`、`I-V08.P3/P4`）要消费本包，须把 pin 升到 **`v0.6.0` 或更高**——`v0.5.0` 没有这个子包，
    停在 `v0.5.0` 的仓 `go build` 会找不到包。
  - 验收：`go test ./statistics/process -run TestParameterRecovery -v`（GBM：drift 0.4959 / vol 0.99402 对真值 0.5 / 1.0；
    OU：θ 1.9623 / μ 1.00227 / σ 0.49222 对真值 2 / 1 / 0.5，容差按理论标准误定，不是零匹配即绿）、
    `-run TestDiagnostics -v`（5 个子场景：区间覆盖真值 / 把 OU 当 GBM 判不可用 / 前后半段回归速度不同判不稳定 /
    半段压平判稳定性缺失 / 零值拟合不给假可用）。全包覆盖 92.1%。
  - 破坏验证（临时目录副本，不在共享工作树）：删 `σ²/2` 修正 ⇒ drift 恢复红（误差 0.498）；把 OU 方差改成
    `sqrt(Var(e))` ⇒ 波动率红（0.246 对 0.5）；Ljung-Box 恒过 ⇒ 误用用例红；稳定性恒过 ⇒ 突变用例红；逐字节还原后全绿。
  - 基线：`docs/api-surface.txt` 随本条 `-update`（285 → 300 行指纹），`docs/SCOPE.md` §3 `statistics` 行同步子包准入。
  - 未覆盖（如实登记）：`I-V06.P3/P4/P5`（`pkg/risk/regime.go` 接 OU、`pkg/backtest` 的 GBM 基准与版本快照）落点在 core，
    不在本仓；HMM 估计器随 `I-V08.P2`、Hawkes 随 `V-07`（⏸）另做。

## [v0.5.0] - 2026-11-12

### 新增（MINOR：stdlib `net/http` 版 request_id 中间件）

- **KIT-REQUESTID-STDLIB**（2026-11-12，W2-F1 / ODR-069）：新增 `observability.RequestIDHandler(next http.Handler) http.Handler`，
  给用 stdlib `net/http` mux 的服务仓一个装得上的 request_id 中间件。
  - 入站：`X-Request-ID` **有则透传**（上游 token 优先）、无则生成 UUIDv4；
  - 上下文：token 写进 request 的 `context.Context`（`observability.RequestIDKey`），用 `observability.RequestIDFromContext(ctx)` 取回；
  - 响应：回镜像 `X-Request-ID` 头；
  - 出站：下游请求带**同一个 context** 即可，由已有的 `observability.HTTPTransport`（或 `WithRequestIDHeader`）写入 `X-Request-ID`。
  - **只增不改**：gin 版 `RequestIDMiddleware` 一行未动，两者语义逐条一致；消费方不改代码即可继续用 gin 版。
  - 验收：新增 4 条单测（缺失生成 / 入站透传 / 出站传播 / 64 并发不串号），`observability` 全包测试绿；
    `go build ./... && go vet ./... && go test ./... -count=1` 全绿。
  - 破坏验证：临时删掉「读入站 header」那两行 ⇒ `TestRequestIDHandler_PreservesInboundToken` 红
    （expected `upstream-token`，actual 为新生成 UUID）；逐字节还原（SHA256 一致）后复绿。
  - 基线：`docs/api-surface.txt` 随本版 `-update` 增一行 `observability/RequestIDHandler(http.Handler) http.Handler`。

### 工具（护栏，不改导出面）

- **KIT-SURFACE-FREEZE**（2026-11-12）：新增 `tools/check_surface_freeze` + `docs/api-surface.txt` 基线（17 个库包；建基线时 272 行，本版新增 `RequestIDHandler` 后 273 行指纹），
  导出面任何一行增删改都在 CI 变红；基线缺失 / 空基线 / 一个库包都没扫到同样红（拒绝空绿）。
  有意变更的合法路径：先在本节落账（新增包 / 改包边界另改 `docs/SCOPE.md` §3），再 `go run ./tools/check_surface_freeze -update` 把符号写入 `docs/api-surface.txt`，diff 随代码提交。

## [v0.4.0] - 2026-11-12

### 安全（MINOR 级：底座依赖安全 bump + 工具链底线抬到 go 1.26.11）

- **KIT-DEP-SECURITY-BUMP**（2026-11-12，W5-F1 / ODR-072，裁决 D1=b）：把依赖图底座先闭合漏洞，7 个消费仓再跟升 pin。
  - `github.com/jackc/pgx/v5` **v5.7.3 → v5.11.0**（一步到位，不逐档）：GO-2026-5004（pgx SQLi）fixed v5.9.2，
    GO-2026-4771 / GO-2026-4772 fixed v5.9.0。
  - `golang.org/x/net` **v0.55.0 → v0.60.0**（4 条 advisories fixed v0.60.0）。
  - `golang.org/x/text` **v0.38.0 → v0.42.0**（GO-2026-5970 fixed v0.39.0、GO-2026-6629 fixed v0.41.0）。
  - 随 MVS 抬升的传递依赖：`golang.org/x/crypto` v0.53.0 → v0.57.0、`golang.org/x/sys` v0.46.0 → v0.48.0、
    `golang.org/x/sync` v0.21.0 → v0.23.0（由上面的 x/net / pgx 要求拉上来，不是顺手升无关依赖）。
  - **`go` 指令 1.25.0 → 1.26.11**：x/net v0.60.0 要求 `go >= 1.26.0`；stdlib 的 29 条 advisory 只有 1.26.11
    全部修完，所以把 go 指令钉到该补丁版（`govulncheck` 按 go 指令评 stdlib，钉 1.26.0 会留 29 条）。
  - **版本判定：MINOR（不是 PATCH）**。依据 README「版本规则」：PATCH 只收「文档 / 注释 / 无行为修正」，
    而本版把**消费方的最低工具链底线**从 1.25 抬到 1.26.11，并整条改变了 require 图的传递依赖版本 ——
    这是消费方看得见的变化，不能记作 PATCH。**导出 API 与运行语义无变化**（没有删符号 / 改签名 / 改语义），
    所以不构成 MAJOR。0.x 阶段按 README 的「允许 breaking 但必须 bump MINOR + 写账」执行。
  - **破坏性：`go` 指令底线 1.25.0 → 1.26.11**。消费方 go.mod 若仍是 `go 1.25.x`，升 pin 后
    需要 `GOTOOLCHAIN=auto`（默认即 auto，会自动取 1.26.11）或把本机 / CI 工具链升到 ≥ 1.26.11；
    代码一行不用改（kit 的导出面逐字未动）。
  - **已知残留（如实登记，不在本单顺手升）**：`x/net@v0.60.0` 仍有 2 条 advisory（GO-2026-6866 / GO-2026-6860，
    fixed v0.62.0），`x/crypto@v0.57.0` 有 1 条（GO-2026-5932，fixed 于伪版本）；三者均为 **module 级**，
    `govulncheck` 判定本仓代码**不调用**，故 `./...` 判定 0 条 affected。本单版本由裁决指定为
    x/net v0.60.0，不擅自再升。
  - **残留的重开条件（2026-11-12 裁决：接受现状，不再前推到 x/net v0.62.0；本条不是「永久不做」）**：
    出现下列任一情形时，把 x/net / x/crypto 一并升到修好版本（x/net ≥ v0.62.0、x/crypto 取修复后的正式版），
    按版本规则判定 MINOR / PATCH、发新 tag，并同步通知 7 个消费仓二次升 pin：
    ① **x/net 成为下游 MVS 的实际下限** —— 任一消费仓 `go list -m all` 已解析到 ≥ v0.62.0，本仓 pin 变成账实不符；
    ② **下一次安全轮次**（govulncheck 复查 / 季度依赖体检）把这三条重新扫出来，或其中任一条从 module 级升级为符号级（代码开始走到漏洞路径）；
    ③ 上游把 GO-2026-5932 的修复发成**正式版本**（替掉当前的伪版本），可与其他两条合并处理。
    触发前不做任何版本动作：不逐条升、不为清「不可达告警」单独发版。
  - **验收（本机实测，2026-11-12）**：`govulncheck ./...` **EXIT=0**（`No vulnerabilities found`）；
    `go build ./...` / `go vet ./...` / `go test ./... -count=1` 全绿；`go run ./tools/check_scope`、
    `go run ./tools/check_release_matrix` 绿。
  - **破坏验证（真做真还原）**：`golang.org/x/text` 降回 v0.38.0（连带 x/net 被 MVS 压到 v0.56.0）⇒
    `govulncheck ./...` **EXIT=3**，报 6 条符号级命中（含 GO-2026-6629 / GO-2026-6617 / GO-2026-6612 / GO-2026-6611 /
    GO-2026-6603 / GO-2026-5970）；`go.mod` / `go.sum` 逐字节还原（SHA256 一致）后复绿 **EXIT=0**。
    附带取证：单独把 pgx 降回 v5.7.3 只会落到 **package 级**（GO-2026-5004 等 3 条），kit 不调用其漏洞符号，
    `govulncheck` 默认模式仍判 EXIT=0 —— 所以破坏验证选 x/text，不拿 pgx 假装红。

## [v0.3.0] - 2026-11-10

### 新增（MINOR 级：`httpserver.FailCode` 指定错误码）

- **K4 前置**（2026-11-10，裁决 ⑲ / 跨仓派工 K4）：新增
  `httpserver.FailCode(c *gin.Context, status int, code, message string)`——
  与 `Fail` 同形，但 `code` 由调用点给出，不按状态码派生。用途是「`code` 本身
  是契约取值」的少数场景：core 读面的 `run_not_found` / `run_result_incomplete` /
  `run_result_failed` 必须与 analytics 既有三态同名，`codeForStatus` 派生不出这个粒度。
  - **版本判定：MINOR（新增导出符号，非 breaking）**。`Fail` / `Failf` / `Error` /
    `Wrap` / `FailCause` / `ErrorMiddleware` 的签名与行为一字未动。
  - **破坏性：无**。旧调用点不升 pin 也能继续编译与运行。
  - 判据：`httpserver/errors_test.go` 的 `TestFailCode_UsesCallerSuppliedCode`。
  - 使用边界已写进 `docs/api-schema.md` §2：只允许写**已裁决的契约取值**，
    不得当作自由文案出口。

## [v0.2.0] - 2026-11-10

### 新增（MINOR 级：`logging` 可注入 logger）

- **KT-13**（2026-11-07）：新增 `logging.New(level, format string, out io.Writer) zerolog.Logger`——返回独立实例：
  writer 由 `out` 决定、级别用 per-logger `.Level(parseLevel(level))`、格式复用 `newWriter`（`console` 之外仍是原始 JSON），
  **不读也不写**包级 `Logger`、**不调** `zerolog.SetGlobalLevel`。同一进程内两个 logger 可以各写各的 sink、各自过滤。
  - **版本判定：MINOR（非 breaking / 非 MAJOR）**。依据 README「版本规则」：新增导出符号 = MINOR；`Deprecated` 是注释级标注，
    不删符号、不改签名与语义。因此没有 MAJOR 节；**2026-11-10 已按 MINOR 发版 `v0.2.0`**（tag 在 `main` 上并 push），兼容矩阵新增 `v0.2` 行。
  - **破坏性：无**。`Init(level, format)` 与包级 `Logger` 一字未动，旧调用点不升级也能继续编译，级别过滤 / 字段 / 格式 / sink 行为逐字节不变。
  - **迁移指引（下游，可选）**：把 `logging.Init(level, format)` + `logging.Logger` 改为
    `logger := logging.New(level, format, os.Stdout)`，并把 `logger` 显式传给需要日志的组件；
    测试里可把它指向 `io.Writer`（例如 `bytes.Buffer`）以断言输出，无需再动进程全局。`logging.WithContext` 仍读包级全局，迁移期保留。
  - **下一 MAJOR（v1.0.0）**：删除 `Logger` / `Init` 薄壳，并处置 `WithContext` 的全局读点（改为实例方法或另立替身）——
    届时下游必须改用 `New`。
  - 判据：`logging/logger_test.go` 的 `TestNew_WritesToInjectedWriter` / `TestNew_TwoLoggersWriteToTheirOwnSinks` /
    `TestNew_LevelIsScopedToTheInstance` / `TestNew_DoesNotMutatePackageLogger` / `TestInit_PackageLoggerThinShellStillWorks`。
    破坏验证：把 `New` 改成忽略入参并 `return Logger` ⇒ 4 条用例红（exit=1）；逐字节还原（`logging/logger.go` SHA256
    `28E9ABDDE2706D0C69146CCBCD9173B153E65D4E07DB1FE80DC9E3773C49F25C`）后复绿（exit=0）。
  - **下游升级验证：未执行**（本轮不 push、不发版；core / 六服务的升 pin 与调用点改造由协调者另发单）。

## [v0.1.4] - 2026-10-25

### 修复（MINOR 级：service token 的 subject 校验分流）

- **KT-11**（2026-10-25，裁决 ⑯/§五 ⑬「方向 3」）：`auth/httpadapter.Authenticate` 与 `auth.Middleware` 不再把
  **`role=service` 的非数字 subject** 判成 401。破坏性：`sub=service:<repo>` + `role=service` 的 access token
  旧 → 401 `malformed token subject`，新 → 认证通过；**用户 token 的 `int64` 校验一字未改**
  （非 service 角色 + 非数字 subject 仍 401，防止伪造的 user token 搭便车）。
  - `auth/claims.go` 新增导出常量 `ServiceRole = "service"`（注释写明**不是角色枚举**，KT-09 ③-④ 的口径不变；
    只因服务 token 的 subject 非数字才在此命名）。
  - `auth/httpadapter/httpadapter.go`：`authenticate()` 在 `Kind != access` 之后、`UserIDInt64()` 之前分流；
    不伪造 user id（调用方看到的是零值 uid，不是用户 0）。
  - `auth/middleware.go`（gin 变体）：同一条分流；设 `CtxUsername/CtxRole/CtxClaims`，**不设 `CtxUserID`**。
  - 判据（补的正是 KT-09 那条缺口——签发侧与消费侧各自绿、中间那条缝没人测）：
    `auth/httpadapter/httpadapter_test.go` 的 `TestAuthenticate_ServiceTokenFromIssueServiceToken`
    用 `IssueServiceToken("service:risk", ServiceRole, …)` 签一个**真 token** 喂进 `Authenticate`，
    并断言非 service 角色 + 非数字 subject 仍 401。
  - 消费方（risk / data / analytics）升 pin 后才能生效；未升 pin 的部署继续 401，是设定不是缺陷。
  - **验收**：本仓 CI（`gofmt` / `go build` / `go vet` / `check_scope` / `check_release_matrix` / `go test ./... -count=1`，
    `fetch-depth: 0`）在本 PR 上全绿；本机无 Go 工具链，**本地一条都没跑**（如实登记，取证见
    `tellurion:docs/design/qt-decoupling/cross-repo-decision-record-2026-10-25.md` §五 ⑬）。

## [v0.1.3] - 2026-10-25

### 新增（MINOR 级：二期切包前置 —— `statistics` / `httpserver` 补函数）

- **KT-10**（2026-10-25，裁-18）：为 core 二期切 `statistics` / `httpserver` 补齐导出缺口，导出面**只增不改**，无 breaking。
  - `statistics.LogReturns(prices []float64) []float64`：`r[i] = ln(prices[i+1]/prices[i])`，长度 `len(prices)-1`；任一价格为非有限或非正 → 该位 `NaN`；少于 2 个元素 → `nil`。
  - `statistics.AnnualizeVolatility(dailyVol float64, periodsPerYear int) float64`：`periodsPerYear <= 0` 返回 0，否则 `dailyVol * sqrt(periodsPerYear)`。
    两者导出签名与 core `pkg/statistics` **逐字一致**，core 切包时无需改调用点；周期数（252 / 365）与收益约定的选择仍在调用方，本仓不内置年化窗口。
  - `httpserver.IsLoopbackRemoteAddr(remoteAddr string) bool`：只看 `host:port` 文本（`127.0.0.1:5000` / `[::1]:5000` / `localhost:5000` / 无端口形态），空串、解析失败与非回环 IP 一律 false（fail-closed）；**不信 `X-Forwarded-For`**。
  - **`httpserver.LoopbackOnly` 不搬**：403 文案与「容器内 `RemoteAddr` 不是回环」的装配口径属应用层策略，core 保留那层 gin 包装（kit 的依赖白名单虽允许 gin，本单按派发只补切包所需判据）。⚠️ 跨仓腿：core 二期台账需写明此分工——本仓未改 core。
  - 判据：`statistics/returns_test.go`（`TestLogReturnsParity` 11 例 + `TestLogReturnsRandomParity` 3 组 seed=20261025 随机向量 + `TestAnnualizeVolatilityParity` 25 组黄金 bits；有限值比 `math.Float64bits`，NaN 比 `IsNaN`）、`httpserver/loopback_test.go`（14 例）。
  - **破坏验证（真退出码）**：把 `AnnualizeVolatility` 的 `math.Sqrt(float64(periodsPerYear))` 改成 `float64(periodsPerYear)` → `TestAnnualizeVolatilityParity` 红（`vol=0.01 ppy=252` 期望 `0x3fc451c23ca192cc` 实得 `0x400428f5c28f5c29`，另两组同红）；
    逐字节还原（`statistics/regression.go` SHA256 `83C515CB…D4C0` 一致）后 `go test ./statistics/...` exit=0。

## [v0.1.2] - 2026-10-25

### 新增（MINOR 级：`auth` 服务账号 access token 签发）

- **KT-09**（2026-10-25）：新增 `(*TokenService).IssueServiceToken(subject, role string, ttl time.Duration) (string, error)` 与哨兵 `ErrInvalidServiceToken`。
  - 只签 `kind=access`，**不产生 refresh token**；TTL 由调用方显式传入（不读 `Config.AccessTokenTTL`），过期后 `Parse` 报 `ErrInvalidToken`。
  - 拒绝空 / 空白 `subject`、空 / 空白 `role`、`ttl <= 0`（`ErrInvalidServiceToken`）；服务未启用（空 secret）返回 `ErrTokensDisabled`。
  - 角色是调用方传入的**不透明字符串**，本仓不新增角色枚举；`Username` 镜像 `subject`（让审计 actor 非空）。
  - 轮换与分发责任在调用方（core QT-71）：凭证经 env / secret 注入，本仓不落盘、不做吊销列表与服务注册表。导出面只增不改，无 breaking。
  - 判据：`auth/service_token_test.go`（round-trip / 过期 / 6 例非法参数 / disabled）。**破坏验证（真退出码）**：把 `kind` 写成 `refresh` → round-trip 的 `kind==access` 与「无 refresh 半区」两条断言红（exit=1）；逐字节还原后 exit=0。
  - ⚠️ 消费者侧未变：`auth.Middleware` 与 `auth/httpadapter.Authenticate` 仍要求 subject 可解析为 `int64`，`sub=service:<repo>` 会被 401 拒绝；服务间接入前须另行裁决放宽（见 `docs/TASKS.md` KT-09 跨仓前置）。

## [v0.1.1] - 2026-10-25

### 新增（MINOR 级：`auth/httpadapter` —— net/http 适配 + 启动闸）

- **KT-08**（2026-10-25）：新增框架无关子包 `auth/httpadapter`（源码不 import gin；依赖闭包因父包 `auth` 的 gin 中间件仍含 gin，见 ADR 0003），供 risk / analytics / data 等 net/http 服务复用：
  - `Authenticate`：`Authorization: Bearer` → `auth.Parse` → 拒 `kind != access` → 校验 subject；失败一律 `ErrUnauthenticated`（可映射 401）。
  - `Authorize`：Public / AnyAuthenticated / Roles 三档，角色 **any-of**；不足时 `ErrForbidden`（可映射 403）。
  - `Guard`：net/http 中间件；成功时把 claims 挂进 `r.Context()`（`ClaimsFromContext` 读取）。鉴权关闭时 no-op，保持 dev/CI 的 open-access 口径。
  - `DecideStartup`：与 core `bootstrap.DecideAuthStartup` 同语义 —— 无 secret + 非回环且未声明 `loopback-published` → 拒绝启动；无 secret + 回环（或容器声明）→ 显式 open access。
  - `Policy`：route key → Public / AnyAuthenticated / Roles；**未在策略表声明的变更方法路由 fail-closed 403 并点名 route key**（读方法未声明时仍要求有效 access token）。
  - route key 取 `http.Request.Pattern`（net/http 从 `ServeMux` 注册模式填入），因此 `Guard` 按路由挂载：`mux.Handle(pattern, httpadapter.Guard(svc, policy)(h))`；拿不到 pattern 时 fail-closed。
  - 判据：`auth/httpadapter/httpadapter_test.go` 的 `TestDecideStartup`（9 例：secret / 无 secret 拒绝 / 回环放行 / localhost / 非回环拒绝 / 容器豁免 / 拼错豁免）、`TestGuard`（14 例：无 token 401、坏 token 401、refresh 当 access 401、角色不足 403 / 足够放行、Public、any-authenticated、模板路由、未声明变更路由 403）、`TestGuard_UnknownMutatingRouteNamesTheRoute`。
  - **破坏验证（真退出码）**：把「未声明变更路由」改成放行 → 上述 403 用例 2 条红（exit=1）；逐字节还原（`policy.go` SHA256 `2B3233…DCA00` 一致）后 `go test ./auth/httpadapter/` exit=0。
  - 新增同仓内部边 `auth/httpadapter → auth`（理由见 [`docs/adr/0003-auth-net-http-适配子包.md`](docs/adr/0003-auth-net-http-适配子包.md)）；导出面只增不改，无 breaking。

### 修复（PATCH 级：导出行为变化 —— `decimal.Div` 定标路径）

- **KT-06**（2026-10-23）：`Div` 的定标路径改为精确——`shift < 0` 时把 10 的幂乘到**分母侧**（旧实现先逐位截断被除数，舍入前就丢了低位数字：`Div(New(25,1), New(1,0), 0)` `2 → 3`）；`shift > 0` 的越界从「静默 `break` 少乘 10 的幂（商小 10^k 倍，量纲错误）」改为返回 `ErrOverflow`，分母侧越界同样 fail-closed。
  **行为变化**：`resultScale` 小于被除数 scale 的算式结果可能变化（进位到正确值）；原先静默给出错量级结果的溢出算式现在显式报错。口径（half away from zero）不变，KT-03 裁决不动。判据：`decimal/div_rounding_test.go` 的 `TestDiv_ResultScaleBelowDividendScale` / `TestDiv_OverflowFailsClosed`。
  **core 侧处置**：同一份修复已同步 core `pkg/decimal`（core 该副本原还停在「文档写 banker's、实现 tie 向零」的更旧分叉，本次一并对齐 KT-03 口径），同号指针见 `tellurion:docs/TASKS.md` KT-06。

### 修复（PATCH 级：导出行为变化 —— `logging.Init` 的 `level` 生效）

- **KT-07**（2026-10-23）：删除 `Init` 里那次无条件的 `zerolog.SetGlobalLevel(zerolog.DebugLevel)`——`level` 参数从「恒被覆盖为 Debug」变为「按配置生效」（未知值仍回落 info，`parseLevel` 映射不变）。
  **行为变化（破坏性：生产可观测面）**：此前无论配什么都打 Debug 日志；修复后按 `level` 过滤。把日志级别当 Debug 用的调用方要在配置里显式写 `debug`。签名与包级 `Logger` 形状不变。判据：`logging/logger_test.go` 的 `TestInit_LevelArgumentControlsGlobalLevel`（原 `TestInit_LevelIsAlwaysForcedToDebug` 钉的是缺陷行为，随修复改写）。

## [v0.1.0] - 2026-10-23

S1 落码首版（QT-05-B，本仓侧）：**13 个包**全部有实现（`logging` / `errors` / `id` / `decimal` / `statistics` / `httpclient` / `httpserver` / `auth` / `authz` / `observability` / `clock` / `sandbox/{staticcheck,runner}` / `db`）。
0.x 阶段按 README 版本规则允许 breaking，逐条见下（两条 breaking 均已在发版前落码并取证）。

### 变更（breaking：导出面语义 —— `decimal.Div` 的舍入口径）

- **KT-03 ②**（2026-10-23）：`decimal.Div` 的舍入口径改为 **half away from zero（四舍五入）**。
  **破坏性**：余数恰好为半个单位时，结果由「向零截断」变为「向远离零进位」——`Div(1, 2, 0)` `0 → 1`、`Div(-1, 2, 0)` `0 → -1`、`Div(1, 8, 2)` `0.12 → 0.13`、`Div(1, 20, 1)` `0.0 → 0.1`。
  **裁决理由**：① 本包 `Round` 已是 half-away-from-zero，`Div` 与它必须同口径，否则「先除再舍」与「先舍再除」没有成文解释；② 向零截断在金额上系统性少算（正数偏小、负数偏大）；③ banker's rounding 虽无偏，但改它要连带改 `Round`，且与会计直觉相反，属另一张单。
  **使用方影响**：受影响面 = 直接调 `Div` 且商恰好落在半个单位的算式（本仓与 core 今天**零生产调用点**，core `pkg/decimal` 仍标「待采用」）。本仓尚未发版，按 README 的 0.x 规则记 breaking、不 bump 版本号；`v0.1.0` 之前 pin `main` 的使用方需自查。判据：`decimal/div_rounding_test.go` 的 `TestDiv_Rounding`（同表覆盖正负两侧、除数正负、奇偶除数）。
  **core 侧处置**：本次**不改** core `pkg/decimal` 的同一份代码（零生产调用、且 core 切本仓依赖属 QT-05 主单）；处置结论已写入 `tellurion:docs/TASKS.md` 的跨仓索引，同号指针为 KT-03。

### 变更（breaking：导出面语义 —— `httpclient` 的 4xx 返回）

- **KT-04 ③**（2026-10-23）：`httpclient.Client.Do` 把 4xx（429 除外，429 仍走重试）从「`err == nil` 的成功」改为返回 `nil` + `*errors.AppError`。
  **破坏性**：4xx 时 `err` 由 `nil` 变为非 nil、`*Response` 由非 nil 变为 `nil`；原先靠 `resp.StatusCode` 判 4xx、`if err != nil` 只处理传输错误的调用方，要改成按错误处理（`errors.As` 到 `*AppError` 取分类码）。
  错误码映射：400 / 422 / 未映射 4xx → `INVALID_INPUT`，401 / 403 → `PERMISSION`，404 → `NOT_FOUND`，408 → `TIMEOUT`，409 → `CONFLICT`；`message` 以 `unexpected HTTP status <code>` 开头并附上游响应体（截断 200 字），`op` 为 `"<METHOD> <Path>"`。
  **裁决理由**：fail-closed —— `err != nil` 必须是调用方唯一的「没成功」门，否则每个使用方都要各自记得再看 `StatusCode`。详见 [`docs/adr/0002-httpclient-4xx-作为错误.md`](docs/adr/0002-httpclient-4xx-作为错误.md)；由此新增 `kit` 内部边 `httpclient → errors`。
  **④ 非幂等方法**：重试**仍不看方法**（未加开关）；有副作用的调用由调用方用 `New(baseURL, timeout, 0)` 关重试，口径钉在 `docs/api-schema.md` §3。要加「只对幂等方法重试」的开关属新导出面，另立单。
  **使用方影响**：core `pkg/httpclient` 的调用点（`pkg/data/tushare.go`、`pkg/backtest/engine.go`、`pkg/marketdata/http_provider.go`）在切到本仓依赖前**不受影响**（仍用 core 自己的副本）；切换后它们都已先判 `err != nil`，语义只会变严格。本仓尚未发版，按 0.x 规则记 breaking、不 bump 版本号。

### 变更（MINOR 级：新增导出面 —— 13 包落码）

- **QT-05-B**（2026-10-22）：S1 工具层落地。13 个包全部有实现，`go build ./...` / `go vet ./...` / `go test ./...` / `go run ./tools/check_scope` / `go run ./tools/check_release_matrix` 全绿（真退出码 0），单独 checkout 即可自证（R1/R2）。
  - **新增导出面（按包）**：`logging`（logger + 脱敏）· `errors`（`AppError` + 9 个 `ErrCode*` + 包装）· `id`（`JobID` / `SubscriptionID`）· `decimal`（定点运算）· `statistics`（纯数学：均值/方差/相关/分位/回归/排名/z 分数）· `httpclient`（超时 + 重试 + JSON 解码）· `httpserver`（`AppError` → status 映射、CORS、gin 模式）· `auth`（token 签发/解析/刷新、bcrypt、claims、中间件）· `authz`（route key → `Rule` + 执法中间件，未登记变更端点 fail-closed）· `observability`（私有 registry + 两个通用族 + `RegisterCollectors` + `/metrics` handler + request-id 贯穿）· `clock`（`Clock` / `VirtualClock` / `LiveClock`，`ModeDeterministic` / `ModeLive`）· `sandbox/staticcheck` + `sandbox/runner` · **`db`（新建）**：`BuildDSN` + 三个 DSN 哨兵错误、`Connect` / `ConnectRedis`、`Migrate(ctx, Execer, statements)`。
  - **与 core 同名包的形状差异**（切依赖时会咬人的地方，逐条在 `docs/SCOPE.md` §5 有裁决与证据）：`id` 不带 `OrderID`；`statistics` 不带 `LogReturns` / `AnnualizeVolatility`；`auth` **不带任何 SQL 与 pgxpool**（身份回读经 `IdentityLoader` 端口，`PublicPaths` 由调用方传入）；`authz` 的 `Policy` 是机制而非 core 的路由表；`observability` 不带 `BacktestDuration` / `LLMTokens` / `NTCall*`（使用方自建 collector 挂进来）；`clock` 的 `ModeBacktest` 改名 `ModeDeterministic`（**iota 顺序不变**，数值语义不动）；`sandbox/wasm` **不在本仓**（WASM 策略宿主留 core）。
  - **`db` 零表结构**（K 裁决）：不含一条 DDL、不含迁移记录表；DDL 文本的唯一真相仍在 core `pkg/storage/postgres.go`。
  - **新登记的第三方依赖**：`golang.org/x/sys v0.46.0` 由间接转直接（`sandbox/runner` 的 Windows Job Object）；`github.com/redis/go-redis/v9 v9.7.3` 已登记进 `AGENTS.md` §4。版本与 core 当前 `go.mod` 对齐，无大版本分叉。
  - **不在本次范围**：没有 tag（S2 = QT-07）；没有 `replace`；没有 `go.work`；core / agent 改 `require` 本仓属 QT-05 主单 ③-③（core 侧）；`auth` 的审计中间件与 `users` / `audit_logs` SQL 留 core。
  - **顺带登记两条既有缺陷（照搬自 core，本次刻意不改）**：`decimal.Div` 的舍入口径与源码注释不符（注释写 banker's rounding，实现是恰好一半向零截断）→ **KT-03**；`httpclient` 带 body 的请求在第二次及以后的尝试发出**空 body**，且 4xx（429 除外）按成功返回 → **KT-04**（两条都已实测取证）。改口径属 MAJOR 语义变更，不在「不改任何业务逻辑」的 QT-05-B 里顺手做。

### 变更（PATCH 级：文档与仓内自查工具，不改导出面）

- **KT-05**（2026-10-23）：`errors` 与 `logging` 补单测（`errors` 此前**零测试文件**）。导出面零变化。
  `errors` 表驱动覆盖：`Is` 按分类码相等（同码不同 message 为真、不同码为假）、`Wrap` / `Wrapf` 的 `%w` 链可被 stdlib `errors.Is` / `As` 穿透、
  `WithOperation` / `WithCause` 返回同一指针并原地改值、`ToMap` 只出 `code` / `message` / `op`、`Error()` 在有无 `Cause` 两种文案、六个构造器与 nil 语义、`captureStack`。
  `logging` 覆盖：`Init` 的级别与格式解析（把解析与 writer 选择提取为包内 `parseLevel` / `newWriter`，`Init` 行为逐字不变）、`WithContext` 注入字段且不污染基 logger。
  **约束（③ 裁决：文档钉死）**：`Init` 同时写包级 `Logger` 与 zerolog 全局级别，**只能在启动期调一次，测试不得并发调**——口径在 `docs/api-schema.md` §1。
  覆盖率：`errors` **100.0%** / `logging` **100.0%**。
  **取证时发现的既有缺陷（未修，拆单）**：`Init` 的 `level` 参数被无条件 `SetGlobalLevel(DebugLevel)` 覆盖，生产会打印 Debug 全量日志 → **KT-07**。

- **KT-04 ②**（2026-10-23）：`httpclient` 的重试不再丢请求体。原先 `*bytes.Reader` 在重试循环外只建一次，首次尝试读到 EOF 后，第二次及以后的尝试发出**空 body**；现在保留已 marshal 的 `[]byte`，每次尝试新建 reader。导出面零变化（纯缺陷修复）。
  取证与复核：`httpclient/retry_body_test.go` 的 `TestDo_RetriesWithBody_PreservesBodyOnEveryAttempt`（服务端逐次记录收到的 body）——修复前 `attempt 2 body = ""`，修复后两次都是 `{"n":1}`；把「每轮新建 reader」改回「循环外复用」→ 该测试复红。

- **KT-03 ①**（2026-10-23）：`decimal.Div` 的舍入口径取证。新增表驱动测试 `decimal/div_rounding_test.go` 钉住当前行为（恰好一半的正负两侧、除数正负、奇偶除数、`resultScale` 大于/小于被除数 scale），并把源码注释与 `docs/api-schema.md` §1 改成与实现同一句话（当前：余数严格超过半个单位才向远离零进位，恰好一半向零截断）。导出行为零变化。
  取证时另发现两条既有缺陷：`resultScale` 小于被除数 scale 时**先截断被除数再除**（`2.5 / 1` 取整得 `2`），以及 `shift > 0` 溢出时**静默少乘 10 的幂**（错量级）——按「不顺手修未列出语义」拆为 **KT-06**。

- **KT-02**（2026-10-22）：README 补「版本规则表 + 兼容矩阵 + 发版流程 + 拉取前提（`GOPRIVATE`）」；新建本 `CHANGELOG.md`；新建护栏 `tools/check_release_matrix`（矩阵 ↔ CHANGELOG ↔ tag 三件套不一致即红）并接进 CI。导出面零变化 —— 当时本仓没有符号（同日 QT-05-B 落码后已有 13 包，见上节）。
- **KT-01**（2026-10-22）：新建 `docs/SCOPE.md`（13 包逐包准入/禁入 + 业务词表 + 依赖方向 + 九条实测偏差登记）与 `tools/check_scope`（业务词 / 越界 import / 未登记包即红），接进 CI 步骤「包边界核对」。导出面零变化。
