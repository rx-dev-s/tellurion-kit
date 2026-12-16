---
status: active
last-verified: 2026-12-16
verified-by: 2026-12-16 §二 跨仓指针订正（只改文档）：`CORE-V2-V06-GBM-BASELINE` 的 core 状态由「⏸」改为实际 **❌ 关闭（不做，退回设计澄清，2026-12-16）**，并写明重开条件 = 设计先补判据。此前：2026-12-16 台账瘦身（docs-governance）：五条 ✅ 单（`KIT-V2-W0-CAPABILITY` / `KIT-V2-W4-PROCESS-ESTIMATOR` / `KIT-V2-W4-HMM-ESTIMATOR` / `AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION` / `X-CI-BASELINE-PIN` kit 腿）原文逐字移入新建的 [`docs/archive/tasks-archive-2026-12.md`](archive/tasks-archive-2026-12.md) 并补检索索引行；活卷只剩「2026-11-30 v2.0 门禁（本仓不新立单）」这条常设口径（非待办）。此前：2026-12-15 `X-CI-BASELINE-PIN` 的 kit 腿收口 ✅——CI 新增 staticcheck 钉版 `v0.8.2` 全包门（`./...`，不缩面、不用 `@latest`），并把原先「全量 `go test`」+「全量 `go test -race`」两次执行合并为一次 `go test ./... -race -count=1 -coverprofile=coverage.out`（KT-12 要求 -race 覆盖全仓，故覆盖率门并入同一次 -race，套件只跑一遍）；存量 4 条 finding 清 3 条（`httpclient/client_test.go` S1039、`otel/otel_test.go` SA1019、`sandbox/staticcheck` U1000 未用字段），`httpclient.New` 读 `logging.Logger` 兼容壳保留行为并用单行 `//lint:ignore SA1019` 记录待 v1.0.0 前补注入点；本地 `staticcheck ./...` EXIT=0、`go build/vet/test` 全 0、总覆盖 87.3%；`-race` 本机无 gcc，以 CI 取证。此前：2026-12-06 v2.0 W5 `AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION` 收口 ✅——`sandbox/runner` 新增机器可读能力声明 `SandboxCapabilities()`（`network` / `filesystem_chroot` / `syscall_filter` 全平台 `unsupported`），声明与运行时拒绝由同一张 `limitSupport()` 表派生，`TestCapabilityDeclared` / `TestCapabilityDeclarationMatchesRuntime` 真跑命中、两刀破坏验证真做真还原；证据 `reports/v2/E-V39-3/`。已发版 **`v0.8.0`**（2026-12-06，annotated tag `56e6ed8` → `d9b8a85`，仓外 `go get` 实测命中）。此前：2026-12-01 v2.0 W4 `KIT-V2-W4-HMM-ESTIMATOR` 收口 ✅——`statistics/process/hmm.go`（`I-V08.P2/P6`：Baum-Welch + BIC 选状态数 + 因果滤波 + 滚动重估）落码，`TestHMMFit` / `TestHMMStability` 真跑命中、本包覆盖 89.7%、五条破坏验证真做真还原（`%TEMP%` 副本）、稳定性报告落 `reports/v2/E-V08-2/`；`I-V08.P1/P3/P4/P5` 落点在 core / analytics 已登记为重开条件。此前：2026-12-01 v2.0 W4 `KIT-V2-W4-PROCESS-ESTIMATOR` 收口 ✅——`statistics/process`（`I-V06.P1/P2`：GBM/OU 闭式估计 + 诊断）落码，`TestParameterRecovery` / `TestDiagnostics` 真跑命中、全包覆盖 92.1%、四条破坏验证真做真还原；`I-V06.P3/P4/P5` 落点在 core 已登记为重开条件；原文与施工记录移入归档。此前：2026-11-13 `KIT-COVERAGE-FLOOR` 收口 ✅——本机全量实测 **86.4%**，CI 门 = 实测 - 5 点 = **81%**（`go tool cover -func` 语句加权）；破坏验证：删 `tools/check_surface_freeze/main_test.go` ⇒ **77%** 门红 EXIT=1，还原 ⇒ 86.4% EXIT=0；`AGENTS.md` §2 已写明阈值与来源；原文与施工记录移入归档。此前：2026-11-13 五角审查档 4 立单（只立单不施工）——新立 `KIT-COVERAGE-FLOOR`；此前：2026-11-12 库存三单全部收口——KIT-DEP-SECURITY-BUMP（govulncheck EXIT=0 / 破坏验证真做真还原 / 发版 `v0.4.0`）、KIT-SURFACE-FREEZE（导出面基线 272 行 / 两向破坏验证 / CI 接线）、KIT-REQUESTID-STDLIB（stdlib 中间件 4 条单测 / 删透传即红 / 发版 `v0.5.0`）；同日台账卫生批次将三条原文逐字移入归档并补检索索引行；此前 2026-11-11 全面审查 W7 台账立单（A5 授权）——新立 3 条六字段单，证据坐标引 ODR-069/072（`tellurion-docs:docs/archive/odr/`）；`KIT-DEP-SECURITY-BUMP` 是 `tellurion:X-DEP-BUMP-CONSUMERS` 的前置
---

# TASKS — tellurion-kit 未完成项

> **归档说明（2026-11-11；2026-12-16 续）**：本文件已瘦身为「只装未做的事」。2026-11-10 及以前已收口（✅）的任务原文在 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md)；2026-12 收口的五条（W0 capability / W4 两个估计器 / W5 沙箱能力声明 / X-CI-BASELINE-PIN kit 腿）在 [`docs/archive/tasks-archive-2026-12.md`](archive/tasks-archive-2026-12.md)。两个归档文件顶部各有「检索索引」表（ID / 标题 / 收口日期 / commit / 证据链接）。检索：`grep -n "<任务ID或commit>" docs/archive/tasks-archive-2026-1*.md`。
>
> 状态：`⬜ 待做` / `🔶 进行中` / `⛔ 阻塞（有未解除前置）` / `⏸ 挂起（外部依赖或已裁决暂不实施；**不计入开放项**，重开须另立单并满足该条「重开条件」）` / `✅ 完成（附日期，随即移入归档）`

## 一、未做 / 挂起 / 外部依赖

**活跃层无开放项**。2026-12-16 瘦身：`KIT-V2-W0-CAPABILITY` / `KIT-V2-W4-PROCESS-ESTIMATOR` / `KIT-V2-W4-HMM-ESTIMATOR` / `AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION` / `X-CI-BASELINE-PIN` 五条 ✅ 原文逐字移入 [`docs/archive/tasks-archive-2026-12.md`](archive/tasks-archive-2026-12.md)（索引见该文件顶部表）。此前（2026-11-13：`KIT-COVERAGE-FLOOR` 已收口 ✅，原文与施工记录见 [`docs/archive/tasks-archive-2026-11.md`](archive/tasks-archive-2026-11.md)「2026-11-13 收口」节）；2026-11-12 台账卫生批次的库存三单 `KIT-DEP-SECURITY-BUMP` / `KIT-SURFACE-FREEZE` / `KIT-REQUESTID-STDLIB` 亦在 2026-11 归档。已收口单的正文与施工记录历史部分在归档文件里；新增工作一律另立单。

#### 常设口径（非待办）：2026-11-30 v2.0 门禁 —— 本仓不新立单（附理由）

> 目标 §4 明写 `kit` **无 v2.0 目标增量**。本仓继续零业务概念、不加表结构、不因 v2.0 放宽依赖规则；门禁涉及的工具能力（沙箱、JWT、errors、decimal）只在消费方有真实需求时按痛点改，不预埋。
>
> **2026-12-01 订正**：`v2-0-implementation-design.md` §V-06 把 `I-V06.P1/P2` 的估计器落点定在本仓（W4 关键路径，analytics 两处已按 DAG 挂起等它），与「无 v2.0 增量」的旧口径冲突。以实现设计为准：本条收窄为「**除 §V-06 估计器外**无 v2.0 增量」，`statistics/process` 仍只收纯数值层，不放宽零业务概念与依赖规则。

## 二、跨仓指针（不在本仓，勿双写）

| 事项 | 去哪 |
|---|---|
| 契约形状与版本纪律 | `tellurion-contracts:docs/TASKS.md` |
| core 侧装配与鉴权消费 | `tellurion:docs/TASKS.md` |
| `I-V06.P3/P5` 消费点（OU 接 `pkg/risk/regime.go`：均值回归过滤 + 失败标「不可用」，不得沿用旧值） | **落点在 core，不在本仓**：`tellurion:pkg/risk/{regime.go,regime_filter.go}`。**core 已收口**：`CORE-V2-V06-OU-CONSUMPTION` ✅ 2026-12-01（消费本仓 `statistics/process.FitOU`，不可用显式标 `unavailable` 且不沿用旧值），core `go.mod` 现 require 本仓 `v0.9.1`（≥ `v0.6.0`）；本仓指针保留。退出信号：core 把 pin 降回 < `v0.6.0`，或消费点被删 / 改为自写估计器 ⇒ 回本仓重开指针。**P3 未收的另一半**：GBM 基准腿在 core `CORE-V2-V06-GBM-BASELINE` **❌ 已于 2026-12-16 关闭（不做，退回设计澄清）**；重开条件 = 设计先补判据（`factor_derive` 的比较对象与判定口径落到可执行），本仓不代判、不预埋估计器用途 |
| `I-V06.P4` 版本与快照（`pkg/backtest/provenance.go` 增估计器版本 / 窗口 / 参数） | **落点在 core，不在本仓**：`tellurion:pkg/backtest/provenance.go`。**core 已收口**：`CORE-V2-V06-PROCESS-PROVENANCE` ✅ 2026-12-01（快照携估计器 `Method` / `Version` / `Window` / `AsOf`，缺版本即拒绝晋级），core pin 现 `v0.9.1`；本仓指针保留。退出信号：估计器身份字段被删、或快照不再要求版本 ⇒ 回本仓重开指针；本仓只承诺估计器输出可被原样写进快照 |
| `E-V06-2` 真实数据校准报告 | **落点在 analytics，不在本仓**：`tellurion-analytics:internal/analysis/process_calibration.go` + `reports/v2/E-V06-2/calibration.md`。**analytics 已收口**：`ANALYTICS-V2-W4-CALIBRATION` ✅ 2026-12-01（commit `475be84`，独立 data 实例取真实 1d/qfq 快照，消费本仓 GBM/OU 与诊断）；本仓指针保留。退出信号：本仓估计器 / 诊断导出面变更或删除 ⇒ analytics 须重跑校准并对表 |
| `I-V08.P1` 特征与因果标准化（`pkg/risk/regime.go` 特征改由 `pkg/feature` 提供，历史窗拟合） | **落点在 core，不在本仓**：`tellurion:pkg/risk/regime.go`。**core 部分收口**（2026-12-16 复核）：因果两维随 `CORE-V2-V08-HMM-CONSUMPTION` ✅ 2026-12-15 落地（`regime_filter.go` 的 `RegimeObservationsFromBars`：截面等权对数收益 + 5 日已实现波动，只用历史值、缺失跳过不补 0；门禁 `go test ./pkg/risk -run 'TestHMMObservationsCausal' -count=1` 已建），设计表更宽的 Feature 集合（换手 / 宽度 / 流动性 / 价差）**未交付**且 core 无对应单；本仓指针保留。退出信号：core 补更宽特征面时须按同一因果口径过同一门禁 |
| `I-V08.P3` 在线推断（`pkg/risk/regime_filter.go` 新增文件，概率缺失回退规则基线） | **落点在 core，不在本仓**：`tellurion:pkg/risk/regime_filter.go`。**core 已收口**：`CORE-V2-V08-HMM-CONSUMPTION` ✅ 2026-12-15（`RegimeFilter` / `RegimeHMMSession` 真调 `process.FitHMM` 做因果前向，日循环与 run 读面均有消费），core pin 现 `v0.9.1`（≥ `v0.7.0`）；本仓指针保留。退出信号：pin 降回 < `v0.7.0`，或 `FitHMM` / `Filter` 导出面变更 ⇒ 本仓先发版、core 重升 pin；本仓只提供 `(HMMFit).Filter` 的因果前向结果，不做业务侧回退 |
| `I-V08.P4` 消费（`pkg/risk/{policy,manager}.go` 接 regime → 参数包路由） | **落点在 core，不在本仓**：`tellurion:pkg/risk/{policy,manager}.go`。**core 部分收口**：判据与来源面已落（`CORE-V2-V08-P4-PACK-PROVENANCE` ✅ 2026-12-01 + `regime_pack_provenance.go` / `regime_routing.go`，路由结果必带 `pack_version` / `pack_source` / `fallback_reason`），但「把 `RegimeRoutingTable` 装配进 `Policy` / `manager` 并写进 run provenance」仍挂起（core 台账登记为 `CORE-V2-V08-HMM-CONSUMPTION` 的重开条件，「参数包来源未裁决」）；本仓指针保留。退出信号：core 给出包来源并完成接线；路由失败默认防守包由 core 定 |
| `I-V08.P5` OOS 验证（`internal/analysis/regime_study.go` 稳定性 / OOS 增量） | **落点在 analytics，不在本仓**：`tellurion-analytics:internal/analysis/regime_study.go` + `reports/v2/E-V08-3/regime-study.md`。**analytics 已收口**：`I-V08.P5`（与 `I-V38.P3` 同批）✅ 2026-12-01（commit `1c03105`，`HMMRollingStability` 已消费，产物 `reports/v2/E-V08-3/{regime-study.md,metrics.json,mutation.log}`）；本仓指针保留。退出信号：本仓 `HMMRollingStability` 导出面变更 / 删除 ⇒ analytics 须重跑；无增益须记录并保留规则基线 |

## 维护本文件

- **新增单**：写全六字段；六字段里必须显式引用**冻结契约的路径与节号**（契约仓的包路径、设计文档的节号），不许写"参考相关实现"。
- **派工前先证伪前提**：读码核对工单写的前提；不符就停下回报 + 给拆法，不硬做、不扩范围。
- **跨仓引用写 `repo:path`**（如 `tellurion:docs/TASKS.md`），不做可点击相对链接。
- **顺序纪律**：同一波次内撞同一批文件的单按单号串行，一单一 commit。
