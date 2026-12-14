---
status: active
last-verified: 2026-12-01
verified-by: 2026-12-01 复核（§2 包清单与内部边：新增 `statistics/process` 子包与 `process → statistics` 父子包复用边，实测 grep 复核；§8 增 W4 行；§9 v2.0 目标增量按 `v2-0-implementation-design.md` §V-06 订正为「除外一处无增量」）；此前：2026-11-30 文档复核（新增 v2 目标指针 / 目标增量节与本次治理修复；仅文档复核，未重验代码现状）；KT-08 / KT-09 / KT-10 落地（§8 分期表补 S2.5 / S2.6 / S3 三行；§2 包清单与内部边未变）
---

# 架构 — tellurion-kit

## 1. 定位

横切工具层：**零业务概念**。它是依赖图的底座，被所有仓 `require`，正因为如此，它一旦混进业务概念，就会变成新的耦合中心。

## 2. 分层

```
（依赖图底座：不 import 任何仓外内部模块）

  logging · errors · id · decimal · statistics（含 process 子包）
  httpclient · httpserver · auth/authz · observability · otel
  clock · sandbox(staticcheck/runner) · db(connection/migrate/DSN)
```

十三包 QT-05-B 已全部落地（2026-10-22）；`auth/httpadapter` 子包由 KT-08 增加（2026-10-25）；
`statistics/process` 子包由 v2.0 `I-V06.P1/P2` 增加（2026-12-01，GBM/OU 估计与诊断，随 `v0.6.0` 发版），并由 `I-V08.P2/P6` 追加 HMM 估计与滚动重估（同日子包内扩容，随 `v0.7.0` 发版）；
`otel` 由 ADR-054 D5 增加（2026-12-14，12 仓追踪接线的共享机制，随 `v0.9.0` 发版）；`v0.9.1`（2026-12-15）只修其 base-URL 默认路径，包边界与导出面未动。
包间**只有七条**同仓内部边，实测（`grep -rn "ruoxizhnya/tellurion-kit/" --include="*.go"`，排除测试与 `tools/`）：

```
httpclient → logging · errors      httpserver → errors      authz → auth      auth/httpadapter → auth      statistics/process → statistics      otel → observability
```
（`httpclient → errors` 由 KT-04 增加，理由见 [ADR 0002](adr/0002-httpclient-4xx-作为错误.md)；`auth/httpadapter → auth` 由 KT-08 增加，理由见 [ADR 0003](adr/0003-auth-net-http-适配子包.md)；`statistics/process → statistics` 是**同一顶层包的父子复用**（子包直接调 `LogReturns` 而不是复制一份公式），不新增跨包耦合方向。）

再加一条就是新耦合，要在 ADR 里留账（判据与出处见 [`SCOPE.md`](SCOPE.md) §3 的「kit 内允许依赖」列与 §4）。

## 3. 组件职责

| 包 | 边界 | 反例 |
|---|---|---|
| `logging` | 日志形状与级别 | 不放业务埋点 |
| `errors` | 包装与分类 | 不定义业务错误码语义（那是 contracts） |
| `decimal` | 定点运算 | 不定义费率模型（那是 contracts 的 `fees`） |
| `db` | 连接 / 迁移执行 / DSN | 不含表结构 |
| `sandbox` | 进程隔离与静态检查 | 不加载策略（那是 core 的 WASM host） |

> 这张表是**定位级简表**（5 行示意）。逐包「收什么 / 不收什么」的完整清单、业务词表、允许的 import 面，
> 以及「core 今天的形状与清单有哪些出入」的实测偏差登记，都在 [`SCOPE.md`](SCOPE.md)——那才是 `tools/check_scope` 核对的登记表。
> 两处有出入时以 `SCOPE.md` 与 CI 为准。

## 4. 三份契约（功能的边界就在这三份文件里）

| 维度 | 文件 | 回答什么问题 |
|---|---|---|
| 数据形状 | [`db-schema.md`](db-schema.md) | 本仓拥有哪些表？谁能写？ |
| 接口形状 | [`api-schema.md`](api-schema.md) | 对外暴露什么？错误码与幂等怎么做？ |
| 流向与顺序 | [`dataflow.md`](dataflow.md) | 数据怎么流？哪里 fail-closed？ |

## 5. 依赖方向

```
third-party libs
        ↓
       kit
        ↑
contracts / core / agent / 各服务（都可以直接 require kit）
```

## 6. 关键决策

- [`adr/0001-零业务概念.md`](adr/0001-零业务概念.md)
- [`adr/0002-httpclient-4xx-作为错误.md`](adr/0002-httpclient-4xx-作为错误.md)
- [`adr/0003-auth-net-http-适配子包.md`](adr/0003-auth-net-http-适配子包.md)

## 7. 非目标（明确不做）

- 不做业务抽象（没有"通用 Repository"这种东西）
- 不做 DI / 框架
- 不放任何表结构或迁移 SQL
- 不替代标准库能干净解决的事

## 8. 分期与状态

| 阶段 | 内容 | 状态 |
|---|---|---|
| S1（QT-05） | 迁 12 个横切包 + 新增 `db` | ✅ 本仓腿 **QT-05-B** 完成（2026-10-22）：13 包全部有实现；contracts 腿与 core/agent 依赖切换仍在主单 QT-05 |
| S2（QT-07） | 打 `v0.1.0` | ✅ 已发版（2026-10-23） |
| S2.5（KT-08） | `auth` 的 net/http 适配 + 启动闸，打 `v0.1.1` | ✅ 本仓完成（2026-10-25） |
| S2.6（KT-09） | `auth.IssueServiceToken` 服务账号 access token，打 `v0.1.2` | ✅ 本仓完成（2026-10-25） |
| S3（KT-10） | 二期切包前置：`statistics.LogReturns` / `AnnualizeVolatility`、`httpserver.IsLoopbackRemoteAddr`，打 `v0.1.3` | ✅ 本仓完成（2026-10-25）；`LoopbackOnly` gin 中间件留 core |
| W4（v2.0） | `statistics/process` 子包：GBM/OU 闭式估计 + 诊断（`I-V06.P1/P2`）；HMM 离线估计 + 滚动重估（`I-V08.P2/P6`） | ✅ 落码：GBM/OU 随 `v0.6.0`、HMM 随 `v0.7.0` 发版（2026-12-01）；`I-V06.P3/P4/P5`、`I-V08.P1/P3/P4/P5` 落点在 core / analytics，不在本仓 |
| QT-17 | agent 用 `kit/db` 自建 `ai.*` | ⬜ |

## 9. v2.0 目标增量（目标，非现状）

> 本节只记**本仓在 v2.0 中会多做什么**，是目标而非现状；现行行为以上文与三份契约为准。v2.0 的唯一目标真相在 `tellurion-docs:docs/design/v2-0-target-architecture.md`，本仓不复制其正文；施工只认 `tellurion:docs/TASKS.md` 的工单，所需 ADR 未 `Accepted` 前不得当成已批准，未触发不建设。（2026-11-30 首增；2026-12-01 下推补齐「位置 / 契约边界 / 依赖方向 / 验收指向」四要素）

- **位置（v2 目标）**：横切工具层，依赖图的底座。v2.0 里本仓承担 5 组 `V-`（V-02 / V-06 / V-07 / V-08 / V-39）的 7 个 `I-` 点，全部是**纯数值与纯机制**：进程参数估计（GBM/OU、HMM）、沙箱运行器能力声明。业务概念一律不属于本仓。
- **本仓增量**：**两处**——`statistics/process`（GBM/OU 闭式估计 + 诊断，见 §8 的 W4 行，2026-12-01 补记），
  以及同子包的 HMM 切片（`FitHMM` / `Filter` / `HMMRollingStability`，`I-V08.P2/P6`，2026-12-01 补记）。
  订正说明：`v2-0-target-architecture.md` §4 的「kit 无 v2.0 目标增量」写于实现设计定稿之前；后续
  `v2-0-implementation-design.md` §V-06 / §V-08 把估计器腿明确定在本仓，故以实现设计为准。两条都仍是纯数值层，
  不含任何业务概念：状态、均值、方差、转移概率是统计量，不是业务对象。
- **对外契约边界**：本仓**没有**跨仓业务形状——对外就是可被 `require` 的包路径与函数签名（`auth` / `authz` / `sandbox/runner` / `statistics/*`）。v2 目标不新增业务类型、不加表结构；`statistics/process` 的 `GBM` / `OU` / `HMM` 是统计量，不是业务对象。
- **依赖方向**：上游只有第三方库；被所有仓 `require`。v2 不改变——正因为是底座，一旦混进业务概念就会变成新的耦合中心。
- **验收判据指向**：5 组 `V-` / 7 个 `I-` 点 / 7 条 `E-`，逐条见 §9.1。其中 `E-V39-3` 的 `network=unsupported` 声明已随 `v0.8.0` 落地（`SandboxCapabilities()` + `TestCapabilityDeclared`；声明与运行时拒绝同源于 `limitSupport()`，判据是「如实声明不支持」，不是「支持了网络隔离」）；`E-V06-2` 的落点在 analytics，本仓只交估计器与诊断。
- **门禁关联**：`E-V06-1`（参数恢复，`go test ./statistics/process -run TestParameterRecovery -v`）；
  `E-V06-2`（真实数据校准报告）的落点在 analytics，本仓只提供被校准的估计器与诊断输出；
  `E-V08-1` 的滤波复现（`-run TestHMMFit -v`）与 `E-V08-2` 的稳定性（`-run TestHMMStability -v`）在本仓有判据测试，
  报告产物是 `reports/v2/E-V08-2/stability.md`（`go run ./tools/hmm_stability_report` 重跑）；
  core 侧的 `TestRegimeFeaturesCausal` / `TestHMMFilter` 与 analytics 的 OOS 报告不在本仓，未建前不声称通过。
- **不变边界**：不加业务概念、不加表结构，不因 v2.0 放宽依赖规则。

### 9.1 本仓承担的 `V-` 与验收判据指向（指针，2026-12-01 下推）

> 只列 **ID 与落点**，不复述判据正文：判据原文 / 失败条件 / 命令以 `tellurion-docs:docs/design/v2-0-implementation-design.md` §3 为准，落地状态以 `tellurion-docs:docs/design/v2-0-landing-rate.md` 为准。`E-` 取自该点 `验收` 列与 §3 矩阵 `绑定 I-` 列的并集。

| V | 本仓 `I-` 点 | 验收 `E-` |
|---|---|---|
| V-02 | I-V02.P1 | E-V02-1 |
| V-06 | I-V06.P1、P2 | E-V06-1 |
| V-07 | I-V07.P2 | E-V07-1 |
| V-08 | I-V08.P2、P6 | E-V08-1、E-V08-2 |
| V-39 | I-V39.P4 | E-V39-3、E-V39-5 |
