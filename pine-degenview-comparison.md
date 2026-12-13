# Pine 引擎对照：OpenBar vs DegenView

日期：2026-12-10，2026-12-11 更新，2026-12-13 在 `feat/pine-own-v18` 上复测　对象：`work/pine`（OpenBar，Go）↔ `degenview/src/pine`（DegenView，Rust，95.7k 行）

## 方法说明（重要）

第一版报告用"正则抓所有带点的字符串"统计，把测试里的假函数名（`nope_member`、`nonexistent`）、
枚举常量（`label.style_x`）都算成了函数，又因为 OpenBar 用 `setters[T]`/`common[T]` 表驱动注册
而漏掉了 `line.set_color` 这类方法，导致得出"绘图 setter 是最大缺口"的错误结论。

**本版按两边官方目录逐项核对**：DegenView 侧取 `compiler/registry.rs`、`outputs/drawings/mod.rs`
的 `LINE_MEMBERS/LABEL_MEMBERS/BOX_MEMBERS/TABLE_MEMBERS`、`builtins/{array,map,matrix,math,strings,ta}`
的 `KNOWN/MEMBERS/NAMES/SUPPORTED`、`strategy/builtins.rs::NAMES`；OpenBar 侧取
`builtinFuncs`/`builtinVars`/`arrOps`/`container` 分派/`objMethods`（含 `setters`/`common` 生成的）。

---

## 1. 结论

**函数面已基本对齐。** 绘图对象、`str`/`math`/`timeframe`/`barstate`/`shape`/`alert`/
`input`/`color`/`currency` 已齐；`matrix`（49 个成员）、`map`、`ta` 的 11 个 Pine 参考实现、
`strategy.risk.*` 与 percent/opentrades/closedtrades 统计、`log.*` 都已补齐。
第二版报告把 `ta.bb` 等判断为缺失，是因为只数了 Go 的 `builtinFuncs` 注册表，漏看了
`decl.go` 的 Pine **prelude** —— 和早先漏掉 `setters[T]` 是同一类错误。
`ta.mfi` 的平窗/零下流量边界按 DegenView 的实测规则修正为 100。

**API 面按编译探针实测已 100% 认识**：从 DegenView 源码抽出的 734 个 `ns.member` 名字里，716 个已知
（其中 14 个数据源字段读 na），18 个是 DegenView 自测的假名、泛型构造的裸形式、前缀片段或字段样例（详见第 3 节）。
原先把 20 个命名空间的未知成员静默当 na 的 `skipped` 表已删除，拼错名字现在与 TradingView 一样是编译错误。

本版数字在 `feat/pine-own-v18`（HEAD `617b246`，自己实现的解释器替换 v0.18 版之后）上重测：
总数从 736 降到 734，是 DegenView 侧源码更新后少了两条测试字面量（`ta.nonexistent`、`ta.percentile_`），
不是我们丢了名字。

当前真正的缺口都是引擎能力，不再是名字：

1. **数据层** — `request.footprint`（从更细周期聚合量价分布）与 `request.currency_rate`；
   `dividends/earnings/splits` 等字段读 na（与 DegenView 一致），不是 API 缺失。
2. **实时回滚** — DegenView 的 checkpoint/rewind 连订单、持仓、成交一起回滚，才是 `varip` 的真语义；
   我们仍把 `varip` 当作 `var`，没有 tick 模型。
3. **调试与分析** — 断点单步/watch、语句与函数级计时，DegenView 有，我们没有。
4. **语义精度长尾** — DegenView 的 `docs/pine-ta-parity.md` 记录了条件调用、空洞、平窗等逐 bar
   实测规则；我们的 prelude 来自 TradingView 参考 Pine，常规路径已对上，但这些长尾边界还没有
   全部用他们的 fixture 双向校验。
`import` 已支持：解析 `user/Library/version [as alias]`，通过 `CompileWithLibraries` 提供的
`LibraryResolver` 注入库源码，导出的函数以 `alias.fn()` 调用；没有 resolver 时明确报错。
内置库目录/磁盘解析仍由宿主提供，我们没有像 DegenView 那样从 Pine Studio 的 `Scripts/` 读取。

---

## 2. 工程面

| 维度 | OpenBar (`work/pine`) | DegenView (`src/pine`) |
|---|---|---|
| 语言 / 规模 | Go，14.6k 行（含测试 18.7k） | Rust，95.7k 行 |
| 管线 | lex → parse → compile（边编译边闭包化）→ Machine 逐 bar 跑 | lex → parse → compile → `CompiledProgram` → `Session` |
| 实时回滚 | 无 tick 模型，`varip` 等价 `var` | checkpoint / `rewind`，订单、持仓、成交一起回滚 |
| 容器 GC | 每 bar mark & sweep | `runtime::reclaim`，按分配量与 bar 数双阈值调度 |
| 库 `import` | 支持语法与 alias 调用，源码由宿主 `LibraryResolver` 提供 | `LibraryRegistry`，从 Pine Studio 的 `Scripts/` 解析 |
| 命名空间封闭性 | 拼错即编译错误（`skipped` 表已删） | `registry::CLOSED`：拼错即编译错误 |
| 调试器 / 分析器 | 无 | 断点单步 / watch / 条件；语句与函数级计时 |
| 真实语料回归 | `cmd/pinecorpus` 跑同一批合成 K 线与同一 FNV checksum；本地 25 个已抓取脚本 19 个逐位一致 | `tools/pine-corpus`，295 个热门 v6 脚本 + `expectations.json` |
| 量价分布 | 无 | `request.footprint` 从更细周期聚合 |

---

## 3. API 面实测覆盖（编译探针）

**方法**：从 `degenview/src/pine` 的全部 `*.rs`（排除 `*test*`）里抽 `"ns.member"` 字符串字面量，
按命名空间白名单过滤，得到 **734 个名字**；再对 OpenBar 逐个做**编译探针**：`x = name()` 与
`x = name`（必要时带接收者 `r = array.new_float(1,0); r.member()`），报「不认识」即缺失。
判定还先查 `builtinVars`/`builtinFuncs`/`arrOps`/`objMethods`/container 分派，避免表驱动注册被误判。

DegenView 的 registry 自述「对照 v6 reference 双向校验」，所以这 734 个名字就是可用的官方 API 代理面
（本机访问 tradingview.com 被网络策略拒绝，无法直取 reference 原文）。

**结果：734 个名字中 716 个已知（97.5%）；18 个不是 API。**
数据源字段（`dividends`/`earnings`/`splits` 共 14 个）也是已知名字，只是读 na。

其中 3 个泛型构造（`array.new`/`map.new`/`matrix.new`）单测裸形式 `name()` 会失败，
因为 Pine 的真实写法是 `array.new<float>()`；用真实写法跑 `cmd/pinecheck` 三个都是 `Status: OK`。

| namespace | 总数 | 已知 | 缺失 |
|---|---|---|---|
| ta | 68 | 67 | 1（nope） |
| currency | 58 | 58 | 0 |
| array | 53 | 50 | 3（new、new_、nope） |
| strategy | 50 | 48 | 2（convert_、nope） |
| label | 44 | 44 | 0 |
| matrix | 43 | 40 | 3（is_、new、nope） |
| syminfo | 41 | 40 | 1（nope） |
| box | 30 | 30 | 0 |
| math | 29 | 28 | 1（nope） |
| line | 28 | 28 | 0 |
| color | 24 | 24 | 0 |
| table | 24 | 24 | 0 |
| str | 19 | 18 | 1（nope） |
| timeframe | 15 | 14 | 1（nope） |
| plot | 14 | 14 | 0 |
| input | 13 | 13 | 0 |
| chart | 12 | 12 | 0 |
| map | 12 | 10 | 2（new、nope） |
| request | 12 | 12 | 0 |
| shape | 12 | 12 | 0 |
| position | 10 | 9 | 1（entryPrice） |
| text | 10 | 10 | 0 |
| session | 9 | 9 | 0 |
| ticker | 9 | 9 | 0 |
| barstate | 8 | 7 | 1（nope） |
| dayofweek | 7 | 7 | 0 |
| display | 7 | 7 | 0 |
| earnings | 7 | 7 | 0 |
| linefill | 6 | 6 | 0 |
| size | 6 | 6 | 0 |
| dividends | 5 | 5 | 0 |
| format | 5 | 5 | 0 |
| location | 5 | 5 | 0 |
| alert | 4 | 3 | 1（freq_nope） |
| barmerge | 4 | 4 | 0 |
| extend | 4 | 4 | 0 |
| adjustment | 3 | 3 | 0 |
| hline | 3 | 3 | 0 |
| log | 3 | 3 | 0 |
| polyline | 3 | 3 | 0 |
| scale | 3 | 3 | 0 |
| yloc | 3 | 3 | 0 |
| font | 2 | 2 | 0 |
| order | 2 | 2 | 0 |
| splits | 2 | 2 | 0 |
| xloc | 2 | 2 | 0 |
| runtime | 1 | 1 | 0 |

- **18 个「缺失」全部不是 API**，分四类：
  1. 11 个自测负例假名：`ta.nope`、`math.nope`、`str.nope`、`array.nope`、`map.nope`、
     `matrix.nope`、`syminfo.nope`、`timeframe.nope`、`barstate.nope`、`strategy.nope`、`alert.freq_nope`；
  2. 3 个前缀片段：`array.new_`（`array.new_float` 等的前缀）、`matrix.is_`（`matrix.is_square` 等的前缀）、
     `strategy.convert_`（`convert_to_account`/`convert_to_symbol` 的前缀），对应的真实成员都已实现；
  3. 3 个泛型构造的裸形式 `array.new`/`map.new`/`matrix.new`（真实写法带 `<type>`，已实测通过）；
  4. `position.entryPrice` 是 DegenView 调试器「任意表达式」用例里的字段访问样例。
- **14 个数据源字段**（`dividends` 5、`earnings` 7、`splits` 2）是已知名字，读 na，因为没有这些 feed。

**结论：DegenView registry 列的 v6 名字，OpenBar 已全部认识（除数据源字段）。**

复现方式：在 `degenview/src/pine` 用 `rg` 抽 `"ns.member"` 字面量并按命名空间白名单过滤得到名字清单，
再在 `work/pine` 用临时测试（读 `PINE_PROBE=<清单文件>`，逐个 `pine.Compile` 并分类 func/value/missing）
跑一遍，跑完删除该文件。这一轮在 `feat/pine-own-v18` 的 HEAD `617b246` 上重跑，数字如上。

### 本轮补齐的名字

| 名字 | 说明 |
|---|---|
| `plot.linestyle_solid/dashed/dotted` 与 `plot(…, linestyle=…)` | 常量与参数都收；线型记录在 `Plot.LineStyle`，绘制仍画实线（DegenView 同此口径） |
| `ticker.kagi / linebreak / renko / pointfigure / inherit` | 没有其它图型的 bar，返回原 ticker id（与 `ticker.modify` 一致） |
| `strategy.convert_to_account / convert_to_symbol` | 没有汇率，金额原样返回（DegenView 同此口径） |
| `strategy.default_entry_qty(fill_price)` | 按 `default_qty_type/value` 与当前 equity 计算 |
| `strategy.eventrades`、`avg_winning_trade`、`avg_losing_trade`、`percent_profitable` | 统计名 |
| `syminfo.employees/mincontract/shares_outstanding_*/recommendations_*/target_price_*`、`syminfo.main_tickerid` | 基本面读 na，`main_tickerid` 给当前 ticker |
| `currency.*` 全部 58 个货币码 | 已有配色的保持，其余给统一色（表格单元格不再 na） |
| `text.format_bold/italic`、`text.wrap_auto/none`、`font.family_default/monospace`、`scale.left/none/right`、`session.regular/extended`、`adjustment.none/splits/dividends` | 之前缺的常量 |

**命名空间封闭性已对齐**：`decl.go` 里那份「跳过常量」的 `skipped` 表已经删掉，
现在 `label.nope`、`strategy.nope` 这类拼错与 TradingView 一样是**编译错误**，不再静默变 na。
（原先 `skipped` 把 20 个命名空间的未知成员都当 na，是「未知名多数运行期 na」这一差距的根源。）

---

## 4. 真正的缺口

API 面已齐，剩下的都是**引擎能力**而非名字：

| 类别 | 内容 |
|---|---|
| 数据层 | `request.footprint`（细周期聚合量价分布）、`request.currency_rate`；`dividends/earnings/splits` 等字段读 na（两边一致） |
| 实时回滚 | DegenView 的 checkpoint/rewind 连订单、持仓、成交一起回滚，才是 `varip` 的真语义；我们仍把 `varip` 当作 `var`，没有 tick 模型 |
| 调试与分析 | 断点单步/watch、语句与函数级计时，DegenView 有，我们没有 |
| 语义长尾 | DegenView 的 `docs/pine-ta-parity.md` 记录了条件调用、空洞、平窗等逐 bar 规则；我们的 prelude 来自 TradingView 参考 Pine，常规路径已对上，这些边界还没用他们的 fixture 全量双向校验 |

---

## 5. 下一步（按性价比重排）

1. **语义精度** — 照 DegenView 的 `pine-ta-parity.md` 与其 fixture 建边界用例集，逐个对齐条件调用、空洞和平窗（已修 `ta.mfi` 的零下流量）。
2. **`request.footprint` / `currency_rate`** — 依赖细周期数据，归到数据层单独做。
3. **`syminfo` 基本面字段与 `runtime.*`** — 需要feed 与运行时状态支持。
4. **真实语料回归** — 本地 25 个已抓取脚本已 25/25 通过；继续抓满 295 个，按失败原因聚类并沉淀为常驻套件。
5. **架构型** — 实时回滚、调试器、语句级分析器，各自单独立项。`import` 已具备语法与 resolver 接口，下一步是内置库目录。

用 DegenView 的 295 脚本语料跑我们的 `pinecheck` 按失败原因聚类，仍是验证优先级的最客观手段。
语料是第三方源码、gitignore 的，只能本地跑，别提交。
