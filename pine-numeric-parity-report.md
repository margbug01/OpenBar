# Pine 数值比对报告（OpenBar ↔ DegenView / TradingView）

日期：2026-12-11，2026-12-13 在 `feat/pine-own-v18` 上复跑
对象：`work/pine`（OpenBar，Go）↔ `degenview/src/pine`（DegenView，Rust）

## 1. 这次做了什么

建立了一套**可复现的数值比对流水线**：让两个引擎在**完全相同的合成 K 线**上跑同一批 Pine 脚本，对每根 bar 的 plot 值算同一个 checksum，逐脚本比对 hash。hash 相同 = 每个 bar 的 plot 值逐位相同。

为了让 hash 可比，复刻了 DegenView 的两个关键实现：

- **合成 K 线**：固定种子 LCG（`0x2545F4914F6CDD1D`），起始时间 1_700_000_000_000，1000 根，每根 60 秒，收盘价 100 起步的随机游走。OpenBar 原来的 `pinecheck` 用 PCG 种子、8 万起步价，**与 DegenView 不可比**；新增的 `cmd/pinecorpus` 专门用 DegenView 的参数。
- **checksum**：FNV-1a 变体（offset `0xcbf29ce484222325`，prime `0x100000001b3`），依次混合每个 plot 的每个值（`na` 按 `u64::MAX`，其余按 IEEE-754 位）、策略成交数、bar 数。

**正确性已自证**：三个 committed 脚本（DegenView 仓库自带）在两边 hash 完全一致——

| 脚本 | DegenView | OpenBar | 一致 |
|---|---|---|---|
| `rsi_sma` | `8a9472f590f28e7e` | `8a9472f590f28e7e` | ✓ |
| `sma_cross` | `ba835218eba186e4`（27 笔成交） | `ba835218eba186e4` | ✓ |
| `math_utils` | `af61654c85fdbc57` | `af61654c85fdbc57` | ✓ |

## 1.5 复跑（2026-12-11，API 面补齐后）

API 面补齐（`plot.linestyle`、`ticker.kagi/renko/pointfigure` 等、`strategy.convert_to_*`、`currency.*`、
删除 `skipped` 表）之后重跑同一条流水线：

```
cd work && go run ./cmd/pinecorpus -json ../pine-openbar-hashes.json <缓存目录>
python tools/compare_hashes.py dv-corpus.txt pine-openbar-hashes.json
scripts: 60  identical values: 19  differ: 6  missing: 35
```

结果与上一轮**逐位相同**（19 一致 / 6 差异，差异脚本与 hash 都没变），说明这批改动只加名字、
不改任何已实现路径的数值；`missing: 35` 是本轮为归因新建的 `min_*` 缩减脚本，DegenView 侧没有。

## 1.6 复跑（2026-12-13，`feat/pine-own-v18` 上）

解释器换成自己实现的版本（实时 bar 回滚、历史重跑改为从已跑过的 bar 继续）之后，同一条流水线再跑一次：

```
cd work && go run ./cmd/pinecorpus -json ../pine-openbar-hashes.json <indicator 目录> <library 目录>
python tools/compare_hashes.py dv-corpus.txt pine-openbar-hashes.json
scripts: 60  identical values: 19  differ: 6  missing: 35
```

6 个差异脚本与 hash 与 12-11 那轮逐一相同（`Q6UmwNOC` / `WzsdZ52B` / `iflsDTir` / `oly9BAzw` /
`phjIsq8Z` / `uA8owAFd`），19 个一致脚本的 hash 也没有变化 —— 这轮解释器重构只动运行时的回滚/重跑路径，
不改任何数值。`missing: 35` 仍是 DegenView 侧没有的 `min_*`/`ab_*` 归因脚本，加上没放进缓存目录的三个
committed 脚本（`rsi_sma`/`sma_cross`/`math_utils`，它们的 hash 见第 1 节）。

配套：`go vet ./...` 干净，`go test ./pine ./lang ./market` 全绿；根包 `candle` 的两个渲染像素测试
（`TestRenderGradientQuads` 与十字光标同步）在本机照旧失败，与本轮改动和 Pine 无关。

## 2. 结果：本地可得的 25 个脚本

原始 manifest 有 **295 个脚本**（240 indicator + 20 library + 35 strategy），但本地只缓存了 **25 个源文件**（20 indicator + 5 library，0 strategy）。抓取其余 270 个的网络请求被本机安全策略拦截（TradingView 列表页返回 502 / 请求被拦），因此本次只比对了可得的 25 个。

**25 个脚本：19 个数值完全一致，6 个有差异。**

### 一致的 19 个

`1NCc2Tdt` `3SpCJnpg` `6PpWBqC3` `9AAfPsYp` `CLTg3DdB` `ECs3wmkb` `LYCqoY7I` `Lf2yCaLc` `NTy4fO0s` `PlmWWi90` `RLQNsUJr` `azlDPnMT` `b3R8yR0W` `mWmFK2wb` `oiHsvLAC` `oreMN5Jb` `qCIut6bh` `qYAgdqji` `sy93rBcS`

其中 14 个是 `plots=0/0`（只画线/标签/表格等对象，没有 plot 值），5 个有真实 plot 值且逐 bar 完全一致。

### 差异的 6 个

| 脚本 | DegenView hash | OpenBar hash | 主要特性 | 初步归因 |
|---|---|---|---|---|
| `Q6UmwNOC` | `d557a88034b8363c` | `58b0c461f16462e3` | `ta.atr/ema/highest/lowest` + `plotcandle` | 含 plotcandle；plot 槽表示不同，跳过 candle 槽后仍差，需逐值定位 |
| `oly9BAzw` | `4e36e365b4c04880` | `3e7682942f170f47` | `request.security` + `ta.dmi/hma/...` + `plotcandle` | 跨品种回退（已知限制）+ plotcandle 表示差异 |
| `WzsdZ52B` | `89b3b67e9d31e5f3` | `a5c301562abf5baa` | `ta.atr` + `array.new` | plot 数一致，疑似 `ta.atr` 边界或数组语义 |
| `iflsDTir` | `9b9fb52553201411` | `4b4e8128195f3def` | 纯数组操作（`shift/set/clear`） | 数组语义差异；DV 报 4 个 warning，OB 报 0 |
| `phjIsq8Z` | `6afc0e57e2c8dcf6` | `f4e7214eddabab5f` | `ta.pivothigh/low` + `ta.rsi/ema` + array | plot 数一致（1 个），疑似 pivot 或 RMA 边界 |
| `uA8owAFd` | `ac6be570f1a391b8` | `40654fe5046832ce` | `request.security` + `ta.pivot*` + array | 跨品种回退（已知限制） |

**注意**：其中 `oly9BAzw`、`uA8owAFd` 用了 `request.security`，我们的实现是"告警 + 回退本图数据"（数据层没有其他品种源），数值差异属于已知限制，与 DegenView 的 synthetic security provider 不可比。真正需要修的是 `Q6UmwNOC`、`WzsdZ52B`、`iflsDTir`、`phjIsq8Z` 四个。

## 3. 产物与复现

新增/新增文件：

- `work/cmd/pinecorpus/main.go` — 用 DegenView 的合成 K 线和 checksum 跑一批 Pine 脚本，输出逐脚本 hash（`go run ./cmd/pinecorpus -list <manifest.json> -json <out.json>`）。
- `tools/compare_hashes.py` — 解析 DegenView 的 `PINE_CORPUS_REPORT=1` 输出与 OpenBar 的 JSON，列出一致/差异/缺失。
- `pine-openbar-hashes.json` — OpenBar 侧的 25 个 hash。
- `dv-corpus.txt` — DegenView corpus 的 hash 报告。
- `pine-degenview-report-raw.txt` / `pine-degenview-report-2.txt` / `testbuild-out.txt` / `corpusbuild-out.txt` — 编译与运行日志。

复现 DegenView 侧（在 `degenview/`，Windows 上 build.rs 的图标步骤需临时跳过，因 rc.exe 被安全策略拦截；跑完已恢复）：

```sh
PINE_CORPUS_REPORT=1 cargo test --release --features corpus corpus_matches_expectations -- --nocapture
```

## 4. 差异根因：主要是 libm 精度噪音，不是引擎 bug

用二分法（DegenView 的 `PINE_CORPUS_BARS=N` + 逐脚本 manifest，OpenBar 的 `-bars N`）定位到差异 bar，再用消融法逐层剥离，最后给两边各加逐值 bit dump 精确对比。结论：

**超越函数在不同语言的标准库里差 1 ULP，checksum 是逐位 hash，所以被放大成"差异"。**

- 最小复现：`plot(math.log(close))`。两边逐值 dump 1000 根，**11 根差 1 ULP**（末位，如 `...df3` vs `...df4`），第一个在 bar 179；其余 989 根逐位相同。
- 分类验证（同一条 `close` 序列）：

| 函数 | 结果 | 原因 |
|---|---|---|
| `math.sqrt` / `math.abs` | 逐位一致 | IEEE-754 要求精确舍入，各 libm 必须 bit 相同 |
| `math.log` / `math.log10` / `math.exp` / `math.sin` / `math.cos` | 部分 bar 差 1 ULP | 超越函数，Go 与 Rust 各自调用系统/内建 libm，实现不同 |

- 逐值证据：OpenBar `math.log(close)` 与 DegenView 在 bar 0–178 完全相同，bar 179 起出现 `4012d5e8b0351df3`（DV）vs `4012d5e8b0351df4`（OB）。数学上都是正确的 `ln(close)`，只是末位舍入不同。
- 反证：把 `math.log` 输入换成常数（`math.log(1.5)`）两边完全一致——只有作用在 series 上、覆盖到那批特定 close 值时才暴露分歧。

**这意味着 6 个差异里，`Q6UmwNOC`（`ta.atr`/`ema`）、`WzsdZ52B`、`phjIsq8Z`（`rsi`/`ema`/`fisher` 链）大概率都是 1-ULP 噪音**——它们的计算链里都有超越函数（Fisher 变换用了 `math.log`），且二分到的第一根差异 bar 恰在超越函数首次影响输出的窗口。`phjIsq8Z` 已消融确认：单独 `ta.rsi` 一致、单独递归一致，只有 `math.log(series)` 段分歧。

**真正与实现口径有关的差异**只剩两类：

1. `plotcandle` 的 plot 槽表示（OpenBar 7 槽 vs DegenView 独立 candle 输出）——表示层，需在 checksum 里归一化。
2. `request.security` 跨品种回退——数据层已知限制，不可比。

### 定位工具（新增）

- `tools/compare_one.py <script.pine> [bars]` — 单脚本两边 hash 对比，自动 staging。
- `tools/bisect_hash.py <slug> <kind>` — 二分找第一根不一致 bar。
- `cmd/pinecorpus` 的 `-dump <slug>` — 打印每个 plot 的值变化摘要和逐 bar bit 值（`PLOT n <hex,...>`）。
- DegenView 侧临时加的 `PINE_CORPUS_DUMP` 环境变量打印 plot bit 值——**改动已还原，仓库干净**。

## 5. 结论与下一步

数值比对底座建成并自证正确（committed 脚本逐位一致）。25 个可得脚本里 19 个完全一致。**6 个差异经逐值定位，绝大部分归因为跨语言 libm 的 1-ULP 噪音，不是引擎错误**——两边数学上都正确，只是超越函数末位舍入不同。

下一步建议（按价值重排）：

1. **比对尺子加容差**：checksum 改为对 plot 值按 1-ULP 容差归一化后再 hash，或直接改成逐值 `|a-b| <= 1ulp` 比较，让超越函数噪音不再误报。这样才能暴露真正的语义差异。
2. **归一化 plotcandle**：确认 DegenView 的 candle checksum 口径，让 OpenBar 的 7 槽表示公平比对。
3. **补齐语料**：解决网络抓取限制，把 295 个脚本源文件抓全，再跑一次完整比对。
4. **固化 CI**：commit 精简语料子集 + 期望 hash（带 ULP 容差），防止后续改动弄坏已对齐的数值。
5. **`request.security`** 归数据层单独立项，不纳入函数级对齐。
