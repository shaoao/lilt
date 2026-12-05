# Lilt

一个用 **纯 Go + MyGo + Lobe MyGo** 写的英语学习应用：没有网页、没有 WebView、没有 JavaScript，窗口、文字、弹簧动画和墨色全部是 Go，由 Metal 直接画在 GPU 上。

课程从最简单的词开始，一节课 5 个词，八种题型轮换，间隔重复由 FSRS-4.5 调度。设计目标只有一句：**行云流水，但一屏只讲一件事。**

## 运行

```sh
go run .
```

需要 Go 1.27+ 与 macOS（Metal）。Windows 走 D3D11、Linux 走 OpenGL，两边的入口已经在 `internal/speech` 留了同名空实现，补平台文件即可。

## 打包成 .app

```sh
./scripts/bundle.sh            # → dist/Lilt.app
./scripts/bundle.sh --install  # 顺带拷进 /Applications
```

生成的是 Intel + Apple silicon 的通用二进制。本地做了 ad-hoc 签名，第一次打开若被拦，右键 → 打开。

## 数据

学习记录是一个 JSON 文件，原子写入（先写临时文件再改名），损坏时自动改名 `.corrupt` 后重新开始，不会因为一次断电丢掉整年。

- 默认位置：`~/Library/Application Support/Lilt/progress.json`
- 环境变量 `LILT_DATA=/some/dir` 可改目录，截图与测试都靠它避免碰到真实记录。

## 结构

| 目录 | 职责 |
| --- | --- |
| `internal/domain` | 词库、课时、题型、会话状态机、FSRS-4.5、等级与成就、存档。没有一行 UI。 |
| `internal/design` | 两套调色板、字号与行高、弹簧曲线。 |
| `internal/views` | 五个页面（学习 / 复习 / 统计 / 我的 / 设置）+ 课时 + 结果页，全部是 MyGo 元素。 |
| `internal/speech` | 语音。macOS 调用系统 `say`（与系统 App 同一个合成器），其他平台空实现。 |

分层只有一条规则：**domain 不知道 views 存在**，所以难度、调度、判分都可以脱离界面测试。

## 题目与难度

八种题型：认词（看英文选中文）、反向认词、听音选词、听音拼写、句中填空、造句排序、配对、首见介绍卡。

难度不是靠"更多题"，而是按每个词自己的记忆强度分档出题：

- tier 0（刚见）→ 认词、听音
- tier 1 → 反向认词、填空
- tier 2 → 填空、拼写
- tier 3（稳固）→ 拼写、造句

题目按词分组后**轮转展开**：先把整组词各问一遍，再回到任何一个词。相邻重复会让人觉得"我记住了"，而那只是短时记忆。

配对题保留双向：先点单词或先点中文都能成立，右列只是行序被打乱，配对身份不变——棋盘上永远存在解（`domain.SolveMatch` 与 `TestMatchIsSolvableRowByRow` 一起保证这件事）。

## 复习

`internal/domain/card.go` 是 FSRS-4.5 的十七个参数模型，遗忘曲线 `R = (1 + 19/81 · t/S)^-0.5`，S 天后保留率 90%。答错不扣分，只是把这道题重排到 4 题之后（有次数上限，避免死循环），并把难度推高。

新手前四次的间隔被显式封顶在 1 / 3 / 7 / 16 天——模型的纯数学答案对刚学的词太激进。

## 等级、目标与成就

一节课 20 经验，等级的成本是 `60 + 40 × (等级 − 1)`：头几级两节课就到，二十级要一个季节。等级只说明走了多远，不能购买、不会失去。

- 结算页只在**跨级的那一课**用一条绿色条带播报新等级；其余时候只说"还差多少经验到下一级"。等级是在本课经验入账之后读的，否则永远晚一课。
- 「我的」页有今日目标（轻松 / 常规 / 认真 / 疯狂 = 10 / 20 / 30 / 50 经验）、等级环与十二个成就徽章；未获得的徽章带进度数字，锁着但不空洞。
- 学习路径按单元折叠：只展开学习者当前所在的那一个单元，之前的单元收成一行"查看前面 N 个单元"，483 节课也不会一次画出来（首页帧耗时因此从 27.9 ms 降到 4.7 ms）。

## 语音

默认挑一个英文音色（Samantha / Ava / Allison / Alex），而不是"系统默认"：中文系统上的默认音色会用中文腔读英文。语速 90–240 wpm。朗读前会清掉音标、下划线占位和控制字符。

## 词库

`internal/domain/vocab.json` 内嵌 **2400 个词**（总计 2415 个词位、483 节课、100 个单元），按中考 / 高考 / 四级 / 六级 / 考研 / 进阶六段排序，每个词带 IPA 音标、词性、中文释义：

| 段 | 词数 |
| --- | --- |
| 1 中考核心 | 1046 |
| 2 高考核心 | 778 |
| 3 四级核心 | 439 |
| 4 六级核心 | 77 |
| 5 考研核心 | 17 |
| 6 进阶拓展 | 43 |

词表由 `scripts/vocab/build.py` 从 **ECDICT（MIT 许可，https://github.com/skywind3000/ECDICT）** 生成：只留纯小写词形、有音标、有释义、有考试标签且有词频的词；剔除 the / of / a 这类闭类虚词；中文释义取首个非义项标记行、拆到第一个顿号；音标从 ECDICT 的重音记法转成 IPA（`ei→eɪ`、`ai→aɪ`、`əu→oʊ`、`ɔi→ɔɪ`、`au→aʊ`，`'→ˈ`、`,→ˌ`、`:→ː`、`ә→ə`，多主重音降为次重音），并按字符集校验，不合格的整词丢弃而不是留脏数据。重新生成：

```sh
python3 scripts/vocab/build.py /path/to/ecdict.csv internal/domain/vocab.json
```

手写的 120 个词（前 6 个单元）优先，与词表同名时不覆盖。

## 测试

```sh
go test ./...
go vet ./...
```

- `domain`：稳定性即间隔、间隔递增、新手爬坡、遗忘保留历史、每个课时可玩且无相邻重复词、满分跑通、答错重排、到期跟随时钟、连续天数、配对逐行可解、配对任一侧先点、等级阈值与只升不降、成就计数、目标文案。
- `views`：用 `ui.Tester` 在无窗口下把五个页面在明暗两套主题里各画一遍，再把一整节课跑到结果页，验证点击落点、关闭课时后安全回到路径、个人页数字、跨级时的播报。
- `speech`：音色枚举、`say -v ?` 解析、朗读前清洗、语速上下限。

## 截图核验

真实窗口截图，全部通过环境变量驱动，正常运行时不生效：

```sh
LILT_SEED=1 LILT_APPEARANCE=light LILT_SCREEN=profile LILT_CAPTURE=/tmp/shot.png go run .
```

| 变量 | 作用 |
| --- | --- |
| `LILT_DATA` | 换数据目录 |
| `LILT_SEED` | 造三周练习历史（连击、热力图、已完成课时） |
| `LILT_KNOWN` | 把所有词标成已稳固，用来看高阶题型 |
| `LILT_XP` | 设定总经验，用来看等级与升级播报（跨 700 即 5→6 级） |
| `LILT_APPEARANCE` | `light` / `dark` / `system` |
| `LILT_SCREEN` | `home` `review` `stats` `profile` `settings` `lesson` `review-run` `result` |
| `LILT_EX` | 跳到某题型：`intro` `choose-zh` `choose-en` `listen` `type` `fill` `build` `match` |
| `LILT_WRONG` | 让当前题答错，看判定条 |
| `LILT_MATCHMISS` | 在配对题里错配一次，看红色闪动 |
| `LILT_CAPTURE` / `LILT_CAPTURE_MS` | 输出 PNG 及延迟毫秒数（默认 900） |

## 许可

- 应用代码：MIT。
- 词表数据来自 [ECDICT](https://github.com/skywind3000/ECDICT)，MIT 许可，其版权归原作者 skywind3000 所有；`vocab.json` 与 `scripts/vocab/build.py` 是该数据集的衍生，保留同样的许可与署名。
