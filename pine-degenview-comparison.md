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

**API 面按官方 v6 reference 实测已 100% 认识**：系统代理取到 reference 页面，948 个条目拆出
**866 个 API 名字**（函数 475、变量 163、常量 243 去重后），编译探针逐个验证，**866 个全部认识、0 缺失**；
其中 34 个是本地没有的 feed（`dividends/earnings/splits` 14 个、`bid`/`ask`/`aggressor_side`、
`footprint.*` 9 个、`volume_row.*` 8 个），读 na（详见第 3 节）。

原先把 20 个命名空间的未知成员静默当 na 的 `skipped` 表已删除，拼错名字现在与 TradingView 一样是编译错误。
上一版用的是 DegenView registry 的字面量代理名单（734 个带点名字），官方 reference 到手后已改为官方口径；
两者差异见 3.1。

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

## 3. API 面实测覆盖（官方 v6 reference + 编译探针）

**官方 reference 已取到**：TradingView 页面本机直连被拒，但**系统代理**（`http://127.0.0.1:7890`）通；
打开 `https://www.tradingview.com/pine-script-reference/v6/` 后页面渲染出 **948 个条目**。按条目
`data-id` 的前缀取 API 名字：`fun_` 475 个函数、`var_` 163 个变量、`const_` 243 个常量；
`type_` 20、`kw_` 16、`op_` 21、`an_` 10 分别是类型、语法关键字、运算符和注解，不算 API 名字。
去重后得到 **866 个名字**，这就是 v6 的 API 面。

**方法**：在 `work/pine` 用临时测试（读 `PINE_PROBE=<清单文件>`）逐个 `pine.Compile`：
`x = name()`、`x = name`，容器与绘图对象的成员再补 `ns.member(r)` 与 `r.member()` 两种形式
（Pine 的 `map.get(m, k)` 与 `m.get(k)` 都合法，只测零参数会把前者误判成缺失）。报「不认识」才算缺失，
缺参数、类型不符这类错误说明名字已经认识。

**结果：866 个名字全部认识，0 缺失。**

其中 20 个名字对应本地没有的 feed，读 na：
`bid`、`ask`、`aggressor_side`，`footprint.*` 9 个（`buy_volume`、`sell_volume`、`delta`、
`total_volume`、`poc`、`vah`、`val`、`rows`、`get_row_by_price`），`volume_row.*` 8 个
（`buy_volume`、`sell_volume`、`delta`、`total_volume`、`up_price`、`down_price`、
`has_buy_imbalance`、`has_sell_imbalance`）。`dividends`/`earnings`/`splits` 的 14 个字段同样读 na。

| namespace | 名字数 | 已知 | namespace | 名字数 | 已知 |
|---|---|---|---|---|---|
| strategy | 96 | 96 | text | 10 | 10 |
| ta | 67 | 67 | footprint | 9 | 9 |
| （全局） | 60 | 60 | position | 9 | 9 |
| currency | 56 | 56 | session | 9 | 9 |
| array | 55 | 55 | ticker | 9 | 9 |
| matrix | 49 | 49 | volume_row | 8 | 8 |
| label | 43 | 43 | barstate | 7 | 7 |
| syminfo | 40 | 40 | dayofweek | 7 | 7 |
| box | 30 | 30 | display | 7 | 7 |
| line | 28 | 28 | earnings | 7 | 7 |
| math | 28 | 28 | linefill | 6 | 6 |
| color | 24 | 24 | size | 6 | 6 |
| table | 23 | 23 | dividends | 5 | 5 |
| str | 18 | 18 | format | 5 | 5 |
| chart | 16 | 16 | location | 5 | 5 |
| plot | 14 | 14 | barmerge | 4 | 4 |
| timeframe | 14 | 14 | extend | 4 | 4 |
| input | 13 | 13 | runtime | 4 | 4 |
| shape | 12 | 12 | adjustment / alert / backadjustment / hline / log / polyline / scale / settlement_as_close / yloc | 各 3 | 3 |
| map | 11 | 11 | aggressor / font / order / splits / xloc | 各 2 | 2 |
| request | 11 | 11 | | | |

（`array.new<type>`、`map.new<type,type>`、`matrix.new<type>` 三个泛型构造在 reference 里带
`<type>` 后缀，探针按真实写法 `array.new<float>()` 验证通过。）

### 与上一版（DegenView 代理名单）的差异

上一版用 `rg` 抽 `degenview/src/pine` 的字面量，得到 734 个带点名字、716 已知、18 个非 API。
拿到官方 reference 后口径更清了，两者的差不是「谁漏了名字」，而是名单来源不同：

- 官方面有 **60 个不带点的全局名字**（`open`、`plot`、`indicator`、`na`、`nz`、`timestamp`、
  `strategy`、`line`…），DegenView 的字面量抽取只取带点形式，天然没有；
- DegenView 大量名字是 `format!`/前缀拼出来的（`strategy.closedtrades.*`、`strategy.opentrades.*`、
  `strategy.risk.*`、`matrix.is_*`、`array.new_*`），字面量抽取抓不到，**97 个带点名字**因此缺席；
- DegenView 引擎没有 v6 新增的 `footprint.*`、`volume_row.*`、`bid`/`ask`、`aggressor_side`、
  `backadjustment.*`、`settlement_as_close.*`、`runtime.calculation.mode.*`，所以它也不是完整的
  v6 参考面。

上一版把那 18 个「非 API」也解释过了：11 个 `*.nope` 自测负例、3 个前缀片段、3 个泛型裸形式、
1 个调试器字段样例。官方 reference 里一个都没有，佐证它们确实不是 API。

```
# 复现：页面取名字
# 系统代理打开 v6 reference，取 .tv-pine-reference-item[data-id] 的 948 个 id
# 再去掉 type_/kw_/op_/an_ 前缀、去掉 fun_/var_/const_，去重 → 866
# 复现：编译探针
cd work && PINE_PROBE=../pine-v6-names.txt go test ./pine -run TestProbe
```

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
| `aggressor.buy/sell`（1/2）、`aggressor_side`（na）、`backadjustment.*`、`settlement_as_close.*` | v6 新增的成交方向与复权枚举 |
| `runtime.calculation.mode` 与 `.chart`/`.alert` | 图表跑与告警跑的不同模式 |
| `bid`、`ask` | 报价 feed 没有，读 na |
| `footprint.*` 9 个、`volume_row.*` 8 个 | 量价分布 feed 没有，读 na |
| `string(x)` | 类型转换，等同 `str.tostring` |

**命名空间封闭性已对齐**：`decl.go` 里那份「跳过常量」的 `skipped` 表已经删掉，
现在 `label.nope`、`strategy.nope` 这类拼错与 TradingView 一样是**编译错误**，不再静默变 na。
（原先 `skipped` 把 20 个命名空间的未知成员都当 na，是「未知名多数运行期 na」这一差距的根源。）

---

## 4. 真正的缺口

API 面已齐，剩下的都是**引擎能力**而非名字：

| 类别 | 内容 |
|---|---|
| 数据层 | 量价分布（`footprint.*`/`volume_row.*`/`request.footprint`）、报价（`bid`/`ask`/`aggressor_side`）、汇率（`request.currency_rate`）、基本面与分红（`dividends/earnings/splits` 14 个字段）都没有来源，名字认识、读 na |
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
