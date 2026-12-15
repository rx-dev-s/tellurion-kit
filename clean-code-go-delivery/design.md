# clean-code-go Skill 设计说明

> 一页设计说明 + tellurion-kit 只读试跑结论。试跑未修改仓库任何文件。
> 交付物：`clean-code-go/SKILL.md` + `references/{go-smells,refactor-playbook,checklist}.md`。

## 1. 目标与非目标

**目标**：把「清理 Go 代码」变成可执行、可验收、可回滚的流程。输入是真实仓库，输出是逐条可复核的 diff、命令证据和报告。

**非目标**：

- 不做读书笔记，不罗列「好代码的十个特征」。
- 不追求「一次清完」；默认只做一轮预算内的低风险项，其余进报告。
- 不改变公开 API、协议、数据形状或性能特征；这些属于功能/设计变更。

## 2. 触发与不适用

触发：用户要求「清理/整理/重构 Go 代码」「函数太长」「消除重复」「降低复杂度」「review 可读性」；或接手包后准备加功能前的低风险整理。

不适用：纯格式化；生成代码/vendor；必须改公开 API 的需求；无测试且无法补特征测试的并发/资金/安全关键路径。

`description` 采用「能力 + 触发词 + 约束」三合一，并把 `gofmt/vet/staticcheck/...` 与「行为不变」写进去，便于人或 Agent 在合适时机自动选中，而不是泛泛的「代码质量」。

## 3. 五阶段流程

| 阶段 | 判据 | 命令（可降级为 `go run pkg@version`） | 产出 / 退出条件 |
|---|---|---|---|
| 1 盘点（只读） | 每条命令有明确结果；候选 ≥ 1 | `gofmt -l .`、`go vet ./...`、`go test ./... -count=1`、`staticcheck ./...`、`deadcode ./...`、`gocyclo -over 15 .`、`ineffassign ./...`、`dupl -threshold 100 .`、覆盖率 | 基线记录（仓库外）+ 候选清单 |
| 2 分级 | 每条候选有 B/R 评分与 P0–P3 | 无命令；用风险×收益矩阵 | 本轮预算（≤ 5 条 P1/P2）；P3 写明不改原因 |
| 3 重构 | 一次一个 S 编号；diff 一句话说清 | `gofmt -l <files>`、`go test ./<pkg>`、`go vet ./<pkg>`、`staticcheck ./<pkg>` | 原子 commit；失败即回滚 |
| 4 验证 | 全绿 + 公开面不变 + 覆盖率不塌 + 热路径不退化 | 全量 test、`-race`、`go doc`/导出面基线、`benchstat` | 验证记录；不达标回滚 |
| 5 报告 | 每条落到 `文件:行`；未处理项有原因 | 无 | 基线/已处理/未处理/指标/回滚五段 |

**分级原则**：P0 机械零语义（格式、死代码、no-op）；P1 单文件有测试（抽函数、guard、重命名）；P2 跨文件/覆盖弱（先补特征测试）；P3 公开 API、热路径、并发、生成代码、无测试且难锁定（只报告）。排序 P0 → P1 →（补测试后）P2，同级按收益/风险降序。

**硬护栏**（写进 SKILL.md，不靠自觉）：先测试基线；无测试先补特征测试；不改公开 API 与行为；不整包重写；小步原子提交；遵守仓内 `AGENTS.md`/导出面/包边界护栏；不引入新依赖；不碰生成代码/vendor/mocks；热路径先 `benchstat`；每步可回滚。

## 4. Clean Code 主张在 Go 里的取舍

| Clean Code 主张 | 在 Go 里的处理 |
|---|---|
| 每个字段配 getter/setter | **不适用**。导出字段即可；需要方法时叫 `Owner()` 而非 `GetOwner()`（Effective Go「Getters」）。 |
| 函数必须极短、一个函数只做一件事 | **改写**。以「能否一句话命名 + 错误是否就近」为准；Go 的 `if err != nil` 链是惯用法，不为「单一职责」抽回调/框架。60 行/圈复杂度 15 只作预警阈值。 |
| 先设计抽象层/设计模式 | **不适用**。小接口、消费方定义、隐式实现；单实现接口与单调用点工厂默认视为过早抽象。 |
| 受检异常、每类错误一个类型 | **改写**。`error` 值 + `%w` + `errors.Is/As`；错误串小写无句号；库代码不 panic；错误只处理一次。 |
| 注释要详细、每个函数配 javadoc | **改写**。导出符号必须有 doc comment；注释解释「为什么」；删复述代码的注释与被注释掉的代码。 |
| 继承、多态层级 | **不适用**。组合 + 小接口；不模拟继承。 |
| DRY 绝对化 | **改写**。测试用例、不同上下文的错误消息、仅 2 处且可能分叉的代码，允许重复；过早抽象比重复更贵。 |
| 布尔参数一律拆成两个函数 | **改写**。用 options struct 或具名常量；不为单一调用点造结构体。 |
| 统一用值/统一用指针 | **改写**。小不可变值可用值接收者；含锁/需修改必须指针；同类型保持一致。 |

Go 特有条目直接进入判据：MixedCaps 与 initialism（`ID/URL/HTTP`）、包名短小不 stutter、接收者 1–2 字母且不用 `this/self`、`context.Context` 首参、goroutine 必须有退出路径、`defer Close`、nil slice vs empty slice、表驱动测试、`go test -race`。

## 5. 坏味道的可判定化

`references/go-smells.md` 用统一编号 S1–S16，每条包含：判据（工具/阈值/可观察后果）、Before/After Go 片段、**什么情况下不该改**、验证命令。

覆盖：过长函数、深嵌套、重复、死代码/无效分支、命名、参数过多/bool 参数、错误处理、注释、过早抽象、包级可变状态/init、接收者不一致、切片/map 别名与 nil 语义、goroutine/资源泄漏、测试坏味道、魔法字面量、布尔表达式。

「不该改」是刻意设计的一半：性能热路径、生成代码、测试替身、公开 API、错误文本契约、平台专属分支、NaN 语义（`!(x > 0)` ≠ `x <= 0`）都明确列为禁区。没有这一半，skill 会退化成「见啥改啥」。

## 6. 报告契约

固定五段：基线（命令与结果）→ 已处理（位置/类型/为什么/风险/改法/验证）→ 未处理（原因）→ 指标变化（函数长度、gocyclo、重复、覆盖率、公开面）→ 回滚（commit 列表）。

每条「为什么是问题」必须写可观察后果（改一处漏一处、读代码要跨 100 行确认顺序、错误被吞），禁止「不符合最佳实践」。每条「建议改法」必须能让未参与者只按 `文件:行` 执行。

## 7. tellurion-kit 只读试跑

**环境**：`tellurion-kit` @ `109ac4b`，Go 1.26.12，staticcheck 2026.2.2 (0.8.2)，22 个包。工作区原本干净；试跑只新增本交付目录，未改仓库文件。

**基线**：

| 检查 | 结果 |
|---|---|
| `gofmt -l .` | 空（0 文件） |
| `go vet ./...` | exit 0 |
| `staticcheck ./...` | exit 0 |
| `ineffassign ./...` | exit 0 |
| `go test ./...` | 21 个有测试的包全 ok |
| 覆盖率 | 87.3%（仓内门槛 81%） |
| `gocyclo -over 12` | 15 个函数命中；最高 `HMMRollingStability` 36、`FitHMM` 24、`Div` 20、`Runner.Run` 17 |
| `deadcode ./...` | 30+ 条，全部是库包导出符号误报（如 `auth.Config.WithDefaults`） |

**5 条真实发现**：

| # | 位置 | 类型 | 为什么是问题 | 风险 | 建议改法 | 验证 |
|---|---|---|---|---|---|---|
| F1 | `statistics/process/hmm.go:478-620` | S1 过长函数 | 143 行、圈复杂度 36；校验、窗口构造、重估循环、漂移计算、报告组装混在一起。改一个漂移阈值要跨 140 行确认校验顺序，回归时无法从函数名定位阶段。 | 中：有 `TestHMMStability`/`TestHMMStabilityInputErrors`，但数值断言对重构敏感 | 抽 `normalizeRolling`、`buildRefitEnds`、`driftBetween`；保持 refit 顺序与错误文本 | `go test ./statistics/process -run TestHMMStability -count=1` + 全量 |
| F2 | `decimal/decimal.go:134-136,146` | S4 死代码 | `if fracPart == "" { fracPart = "" }` 是自赋值；归一化后 `intPart` 不可能为空，`intPart == ""` 永远为假。静态检查未报，但读者会以为这里还有一条分支。 | 低：纯删除，`.5`/`1.`/`+1.0` 已有测试 | 删自赋值，删恒假析取项 | `go test ./decimal -count=1` |
| F3 | `statistics/process/hmm.go:589` | S5 命名/遮蔽 | 内层 `for i := 0` 遮蔽外层 `for i := 1`（fits 索引）；同一屏里两个 `i` 指不同东西，读代码必须回看作用域。 | 低 | 内层改 `from`（或 `state`） | `go test ./statistics/process -count=1` |
| F4 | `statistics/process/hmm.go:295-306` vs `483-497` | S3 重复 | 两个入口各自重复 as-of 边界与最小窗口校验；修一处漏一处会让 `FitHMM` 与 `HMMRollingStability` 语义分叉。 | 中：两处错误文本略有差异，强行合并会改契约 | 只抽纯谓词（as-of 范围、窗口下限），错误消息留在调用点 | `TestHMMFitErrors`、`TestHMMStabilityInputErrors` |
| F5 | `sandbox/runner/runner.go:351-467` | S1 + S7 | `Run` 117 行、圈复杂度 17；进程构建、平台 attach、错误分类耦合。新增一种失败类型要在 100 行函数里找插入点。 | 高：OS 专属分支与资源生命周期；Windows 分支本地不可验证 | 只抽纯函数 `classifyRunError`，生命周期顺序不动 | `go test ./sandbox/runner -count=1`；Windows 以 CI 为准 |

**试跑结论**：

1. **判据不是空话**：5 条都能落到 `文件:行`；`gofmt`/`vet`/`staticcheck`/`ineffassign` 全绿，F2/F3/F4 没有被任何已跑工具点名，F1/F5 仅由 `gocyclo` 给出复杂度数字，「职责混在一起」仍靠人工判断。全绿仓库仍有真实可读性问题。
2. **工具边界要写死**：`deadcode` 对库包把导出符号全报成 unreachable，必须限定 main 包；`ineffassign` 没抓到 F2 的自赋值恒假组合，说明「工具绿」不能替代 S4 的人工不可达分析。
3. **「不该改」分支真实存在**：F4 的错误文本差异、F5 的平台风险，都触发 P3/降级处理；试跑中选择不合并、只抽纯函数。F1 因数值断言敏感，必须先锁定特征测试再动。
4. **试跑成本可控**：基线命令全量跑完在分钟级；候选筛选靠 `gocyclo` + 行数脚本即可，不需要先读完整仓。
5. **只读约束成立**：未改任何仓库文件；基线产物写在仓库外；`git status` 仅显示新增的交付目录。

## 8. 已知限制

- 工具版本与可用性因仓而异；SKILL.md 已给出 `go run pkg@version` 与降级判据，报告必须注明实际用了什么。
- 覆盖率、`-race`、Windows 分支等结论以 CI 为准，不拿本地绿当跨平台证据。
- 本 skill 不判断业务正确性，只判断可读性/可维护性；发现逻辑 bug 应另开单，不混入重构。
- 报告质量依赖「可观察后果」的写作纪律；`references/checklist.md` 第 D 节用替换测试兜底。

## 9. 依据

- Clean Code（Robert C. Martin）：命名、函数、参数、错误处理、边界、注释、重复、测试。
- Effective Go（go.dev/doc/effective_go）：Getters、Names、Errors、Interfaces、Concurrency。
- Go Code Review Comments（go.dev/wiki/CodeReviewComments）：Indent Error Flow、Error Strings、Interfaces、Receiver Type、Pass Values。
- Google Go Style Guide（google.github.io/styleguide/go）：命名、文档、错误、测试。
- Uber Go Style Guide（github.com/uber-go/guide）：Error Wrapping、Handle Errors Once、Nil Slices、Goroutine Lifetimes、Table Tests。
