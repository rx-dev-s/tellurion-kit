# E-V39-3 · 沙箱能力声明（`SandboxCapabilities`）

- 单号：`AGENT-V2-W5-MCP-SANDBOX-NETWORK-DECLARATION`
- 对应设计：`tellurion-docs:docs/design/v2-0-implementation-design.md` §V-39（`I-V39.P3`）与 §3 `E-V39-3`
- 日期：2026-12-04 ｜ 平台：Windows/amd64，`go1.26.11`
- 应发版本：**`v0.8.0`**（MINOR，只增；本轮未推 tag、未改 consumer pin）

## 1. 结论

沙箱能力从「`runner.go` 威胁模型注释」变成「可被消费方与门禁读取的数据」，且**没有新增任何隔离能力**：

- `network` / `filesystem_chroot` / `syscall_filter` 在**所有平台**声明为 `unsupported`。
  `Detail` 写明原因：分别需要网络命名空间、chroot/CAP_SYS_ADMIN、seccomp-bpf，本包不使用。
  这不是「尚未实现」的占位，是**如实声明**；因此也不靠「声明支持」让任何门禁变绿。
- 已实现的限制按平台如实声明，`partial` / `conditional` 都写明偏差，不把有偏差的能力写成 `supported`。

## 2. 声明表（`SandboxCapabilities()` 的取值）

| capability | POSIX (linux/darwin) | Windows | 依据 |
|---|---|---|---|
| `timeout` | `supported` | `supported` | `context.WithTimeout` + `CommandContext` 杀子进程，全平台 |
| `memory` | `supported` | `partial` | POSIX `RLIMIT_AS`（子进程内 `ulimit -v`）；Windows `JOB_OBJECT_LIMIT_PROCESS_MEMORY`，但 Job 在 `Start` 之后才挂上，微秒级窗口内跑完的子进程未被封顶 |
| `cpu_seconds` | `supported` | `partial` | POSIX `RLIMIT_CPU`；Windows `JOB_OBJECT_LIMIT_PROCESS_TIME` 实测 0.1s/1s/3s 分别在 5.3–7.2s 用户态时间才触发——失控构建的兜底，不是预算 |
| `open_files` | `supported` | `unsupported` | POSIX `RLIMIT_NOFILE`；Job Object **无**句柄计数上限 ⇒ 请求被 `ErrLimitsUnsupported` 拒绝，除非显式 `WithAllowUnenforcedLimits` |
| `file_size` | `supported` | `unsupported` | POSIX `RLIMIT_FSIZE`；Job Object **无**单文件大小上限 ⇒ 同上 |
| `process_count` | `conditional` | `partial` | POSIX `RLIMIT_NPROC` 依赖 `/bin/sh` 有 `ulimit -u`（bash / busybox ash 有，dash 没有；缺则 fail-closed）；Windows `ACTIVE_PROCESS` 只计本 job，口径不同 |
| `process_group` | `supported` | `conditional` | POSIX `Setsid` 独占 session/pgid；Windows 无 Setsid 等价物，只有请求了限制时创建的 `KILL_ON_JOB_CLOSE` Job Object 才保证子进程活不过守护进程 |
| `network` | `unsupported` | `unsupported` | 不套网络命名空间 / 出网规则，子进程继承守护进程网络 |
| `filesystem_chroot` | `unsupported` | `unsupported` | 不做 chroot / mount namespace |
| `syscall_filter` | `unsupported` | `unsupported` | 不做 seccomp-bpf / eBPF |

`Declaration.Platform = runtime.GOOS`；`Support` ∈ `unsupported | supported | partial | conditional`；
`Capability{Name, Support, Detail}` 带 JSON tag。

## 3. 声明与行为同源（不是两份列表）

```
limitSupport()  ──┬──> limitCapabilities() ──> SandboxCapabilities()                 (公开声明)
                  └──> unenforceableLimits() ──> prepareArgv() / attachProcessLimits()  (运行时拒绝)
```

- 每个 per-`Limits` 条目由平台 `limitSupport()` 表渲染；`unenforceableLimits()` 读**同一张表**，
  `SupportUnsupported` 的字段进入拒绝集合（POSIX 上恒空，五类都能表达）。
- POSIX `prepareArgv()` 增加 fail-closed 一致性检查：若某能力被声明 `unsupported` 却仍会被套用，
  直接 `ErrLimitsUnsupported` 拒绝运行，而不是发一个与声明矛盾的子进程。
- Windows 原有 `unenforceableOnWindows`（手写 `OpenFiles`/`FileSize` 判定）并入 `unenforceableLimits`，
  删除「第二份真相」；未导出函数，消费方无感。
- `TestCapabilityDeclarationMatchesRuntime` 逐 `Limits` 字段驱动 `prepareArgv()`：
  声明 `unsupported` ⇒ 必须拒绝、且 opt-in 只能降级该子集；声明 `supported`/`partial`/`conditional` ⇒ 必须接受且不报告丢弃。

## 4. 判据

- `TestCapabilityDeclared`：逐平台**字面值**（不拿声明自证声明）断言十条能力，并对
  `network`/`filesystem_chroot`/`syscall_filter` 单独再断言一次；附带 `Get` 未命中语义与 JSON 往返形状。
- `TestCapabilityDeclarationMatchesRuntime`：声明 ↔ `prepareArgv` 行为对齐（见 §3）。
- 既有 `TestRun_` 行为用例（超时、内存、进程数、`ErrLimitsUnsupported` 拒绝、opt-in 降级、
  `ulimit` 透传、父进程 rlimit 不动、wrapper 参数保真）**一条未动**；仅 `limits_windows_test.go` 的用例名
  跟随内部函数改名（`TestUnenforceableOnWindows` → `TestUnenforceableLimitsOnWindows`）。

## 5. 实测（2026-12-04，本机真跑）

| 命令 | 结果 |
|---|---|
| `gofmt -l sandbox/runner` | 无输出（EXIT=0） |
| `go build ./...` | EXIT=0 |
| `go vet ./...` | EXIT=0 |
| `GOOS=linux go build ./sandbox/runner` | EXIT=0（POSIX 文件可编译） |
| `GOOS=darwin go build ./sandbox/runner` | EXIT=0（同上） |
| `go test ./sandbox/runner -run 'TestCapabilityDeclared&#124;TestCapabilityDeclarationMatchesRuntime&#124;TestRun_' -count=1 -v` | 全 PASS，包 4.519s（含 `TestRun_JobObjectCPUTimeLimitIsEnforced` 4.46s） |
| `go test ./... -count=1` | 全 `ok`（20 个包），`sandbox/runner` 6.449s |
| `go test ./... -count=1 -coverprofile=…` + `go tool cover -func` | 总覆盖 **87.5%**（门 81%）；`capability.go`：`SandboxCapabilities` / `limitCapabilities` / `limitValues` / `setLimit` / `unenforceableLimits` 均 100% |
| `go run ./tools/check_scope` | ✅ 17 库包 / 13 包登记 / 业务词零命中 / 无越界 import |
| `go run ./tools/check_surface_freeze`（`-update` 前） | ❌ `0 行消失 + 19 行新增`（正是新增的 19 个导出符号） |
| `go run ./tools/check_surface_freeze -update` | ✅ 基线 `docs/api-surface.txt` 311 → 330 行（19 个库包） |
| `go run ./tools/check_surface_freeze`（`-update` 后） | ✅ 代码 330 行 / 基线 330 行逐行一致 |
| `go run ./tools/check_release_matrix` | ✅ 规则表 3 行 / 矩阵 7 序列 / CHANGELOG 11 节（条目 115）/ tag 11 |

`-race` 依赖 cgo，本机 Windows 无 gcc 跑不动（`go: -race requires cgo`）；按本仓既有口径，这条腿以 CI 输出为准。

## 6. 破坏验证

两刀都真做、真红、逐字节还原后真绿（`%TEMP%` 仓库副本内，共享工作树没被改坏）。
完整输出见 `reports/v2/E-V39-3/mutation.log`。

| # | 变异 | 判据用例 | 结果 |
|---|---|---|---|
| 1 | `rlimit_windows.go` 把 `CapabilityNetwork` 的 `Support` 改成 `SupportSupported` | `TestCapabilityDeclared` | **KILLED**（exit 1；map diff `network: "unsupported" → "supported"`，外加 `network is not implemented on any platform; declaring it supported would be a lie`） |
| 2 | `capability.go` 把 `unenforceableLimits()` 改成 `return Limits{}`（断开「声明 → 运行时」派生） | `TestCapabilityDeclarationMatchesRuntime` 等 6 条 | **KILLED**（exit 1；`open_files is declared unsupported, so prepareArgv must refuse to run it`；`TestUnenforceableLimitsOnWindows`、`TestRun_RefusesUnenforceableLimitsOnWindows`、`TestRun_RunnerLevelLimitsAlsoRefuse`、`TestRun_LimitsAreEnforcedOrRefused`、`TestRun_AllowUnenforcedLimitsOptIn` 同时红） |

两刀的关键差别：**刀 2 下 `TestCapabilityDeclared` 仍绿**（声明值没变、变的是「声明是否驱动运行时」），
这正是 `TestCapabilityDeclarationMatchesRuntime` 存在的理由——两条判据覆盖不同的失效模式，缺一条就是假护栏。

还原核对：`rlimit_windows.go` SHA256 `1028CA12…E518F1`、`capability.go` SHA256 `FA695FF8…405F0`，
与基线逐字节一致后 `go test ./sandbox/runner` 复绿（exit 0）。

POSIX 端的等价刀（`limitSupport()` 的 `open_files` 改 `unsupported` 但 `limitScript` 仍发 `ulimit -n`，
并删掉 `prepareArgv` 的一致性检查）会被同两条用例抓住，但**本机不能执行 Linux 二进制**：
`mutation.log` 只登记跨平台可编译（`GOOS=linux/darwin go build` 均 0），Linux 侧红/绿以 CI 为准。

## 7. 版本与基线

- `docs/api-surface.txt`：**+19 行（311 → 330）**，`-update` 实测。
- `CHANGELOG.md`：`## [v0.8.0] - 2026-12-04` 一节（原 `[Unreleased]` 内容已搬入）。
- `README.md`：兼容矩阵新增 `v0.8` 行（明确标注 **tag 未打**）、`v0.8.0` 发版前后置段落。
- `docs/api-schema.md` §1 `sandbox` 行、`docs/TASKS.md`（单号 + 六字段 + 实测 + 破坏验证）。
- `docs/SCOPE.md` **不改**：无新包、包边界未动（符号级登记只落 `api-surface.txt`）。
- 应发 **`v0.8.0`**（MINOR）；**未**改 contracts / core / agent 的 pin。
- 发版：2026-12-06 已 push `main`（`69173c0 → d9b8a85`，含基线整合 commit `d542860`），annotated tag **`v0.8.0`**（tag 对象 `56e6ed8`）打在合并后的 `d9b8a85` 上并 push；
  仓外临时模块 `go get github.com/ruoxizhnya/tellurion-kit@v0.8.0` 后 `go run` 调用 `SandboxCapabilities()` 实测命中（`platform=windows entries=10`，三项 `unsupported` 全部断言通过）。
- 合并后复验（`d9b8a85`）：`gofmt -l` 空、`go build/vet ./...` 0、`go test ./... -count=1` 全 ok、
  跨平台 `GOOS=linux/darwin × GOARCH=amd64/arm64 go build ./...` 全 0、`check_scope` / `check_surface_freeze` / `check_release_matrix` 全 0。

## 8. 前提核实与非目标

- `sandbox/runner/runner.go:53-65` 原文确写三项 ❌，与工单描述一致（2026-12-04 读码核对）。
- `docs/TASKS.md` 此前**没有**本单号；按「没有单号别开工」，本次落码同批补台账条目。
- 不碰 `statistics/process`；不改 `sandbox/runner` 既有隔离语义；不引入新依赖。
