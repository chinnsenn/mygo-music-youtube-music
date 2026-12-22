# 插件登录契约：前置红证据与切换绿证据

## 1. 前置红阶段边界与运行环境

以下第1–8节记录此前JS测试准备阶段；当前业务切换与绿证据见第9节。前置阶段只创建真实Node子进程fixture、隔离host/fetch和未来登录契约测试，当时未切换index.js或修改manifest/README。此前fixture绿灯不冒充Go读取器或原版App验收；主控随后接受的真实Go协议门槛见helper-evidence.md第8节。

被测业务为当前原版 `index.js` 的真实 `signIn`、`account`、`signOut` 导出；通过 `vm.SourceTextModule` 原样加载，无源码替换、私有函数导出或源码字符串断言。基线为 PLAN.md 中的插件 0.1.1。测试执行环境实测 Node `v26.12.1`：不带 flag 时 `vm.SourceTextModule` 为 undefined，带 `--experimental-vm-modules` 后可用。运行会出现 Node 的 VM Modules ExperimentalWarning；这不是测试失败。

### 本次新增文件

| 文件 | 职责 |
| --- | --- |
| `tests/fixtures/browser-session.cjs` | 真实 Node 子进程，读取 stdin 到 EOF，校验合成请求，写 stdout/stderr 并真实退出；提供 IPC 窗口动作/时钟控制 |
| `tests/support/harness.mjs` | 独立 VM、内存 storage、离线账号 fetch、真实管道 proc adapter、可控时间、共享合成数据 |
| `tests/fixture.test.mjs` | fixture 管道/退出/超时/kill 与真实导出集成的自校验，排除 fixture 造成的伪红 |
| `tests/login.test.mjs` | 未来登录事务、取消、协议、安全边界和账号回传行为契约 |
| `package.json` | 仅 `type: module` 和三个 test scripts，无依赖 |
| `docs/plugin-test-evidence.md` | 本报告 |

没有新增 GEB、依赖、package-lock、全局配置或提交。仅使用硬编码 `fixture-*` 等非凭据合成值；不读取浏览器目录、真实 Cookie、账号、宿主 storage 或环境中的登录凭据。fixture 子进程环境只携带其合成配置，不继承用户环境。

## 2. 可执行命令与有效结果

先验证 fixture，再采集业务契约的红证据：

```sh
node --experimental-vm-modules --test tests/fixture.test.mjs
node --experimental-vm-modules --test tests/login.test.mjs
```

package.json 也提供等价的 `npm run test:fixtures`、`npm run test:login`、`npm test`；此次实际执行的是上面的直接 Node 命令，没有运行 npm 安装。本轮精确协议修正后，两条命令各执行一次，没有额外套件或重试。

| 有效运行 | tests | pass | fail | cancelled | skipped | 退出码 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| fixture + VM + 导出集成 | 21 | 21 | 0 | 0 | 0 | 0 |
| 原版登录契约 | 59 | 2 | 57 | 0 | 0 | 1 |

有效 fixture 运行耗时 `889.91375ms`；有效登录契约运行耗时 `894.630333ms`。**57 项失败均为断言失败，不是测试 runner 超时、取消或 fixture 管道失败。** 2 项通过是普通 `account()` 未登录返回 null，以及普通当前会话 401 结束当前会话；没有把原有合法退出行为改成保留失效会话。

测试保持红色是本阶段交付目标；不改弱断言，不把未来契约失败标 skip/todo，不为了绿灯修改业务代码。默认 `npm test` 因原版登录未迁移而应退出 1。

### 一次被排除的初始运行

初始 fixture 测试 13/13 通过，但事务取证桥在启动真实子进程后漏发 stdin JSON 请求，导致 17 个事务测试被 runner 按 5000ms 取消。该轮不作为原版业务失败证据。

当时的修复只发生在 `tests/support/harness.mjs`：取证桥补发固定 JSON 请求并关闭 stdin，新增 `export/fixture integration reaches the synthesized account response` 校验。该轮为14/14 fixture通过、46个业务断言失败；它是本轮精确协议修正之前的历史记录，不代替上表最新统计。记录这个测试桥错误，不把它包装成原版超时或 helper 失败。

### 本轮精确协议修正

按 [helper-contract.md §5](helper-contract.md#5-stdinstdout-protocol1-精确建议) 修正合成来源ID与状态/退出码，不改弱既有消费者断言。新增非hex、63/65位、全大写ID与未知browser负例；未知字段、重复键及513-byte error.message直接以raw JSON送入真实子进程输出。64KiB正例使用合法success对象加同一行尾部JSON空格，不再构造超长profile。request Promise rejection记录transportError，不使用空catch吞掉。


## 3. 测试入口、真实进程与取证方法

### 系统边界

- VM 里的对象仅提供已核对的 host 能力；没有 `onDisable`、`dispose`、`onQuit`、新 spawn options 或宿主登录取消事件。
- `host.storage` 为每次测试独立的内存 Map；fetch 只接受账号接口 `/youtubei/v1/account/account_menu`，返回 `Response` 或由测试控制的 pending response；没有实站请求。
- `host.spawn` 按虚拟 `host.dir` 解析当前平台固定路径，再映射到 `fork(process.execPath, fixture)` 的真实 Node 进程。JS 看到的 `pid/write/closeStdin/readLine/wait/kill/errorOutput` 均连接真实进程/管道。
- proc 的 stdout 会真实到 EOF，非零退出/被 kill 的退出码来自子进程事件；stderr 保留末尾 8KiB。adapter 故意让二次 `wait()` 得到 0，避免把上游单消费退出结果误模拟成可反复查询的缓存；登录用例要求每个进程只调用一次 wait。
- adapter 只模拟此次 seam 的可观察语义，不声称复刻 Go Scanner 的 64MiB内部限制、256行背压、阻塞写语义、OS权限提示或完整VM销毁实现。

### 已删除的前置 `legacyProbe` 取证桥

前置红阶段曾通过仅测试边界的legacyProbe向原版WebView入口提供真实fixture候选，以揭示先写storage再验证的事务问题；协议测试则用LEGACY_WEBVIEW标记拒绝旧路由。其历史红结果保留，不重跑确认。

本次迁移已删除该成功取证桥及所有legacyProbe配置。测试host只保留拒绝旧WebView调用的sentinel，不提供兼容返回值；真实导出集成测试现在要求host.spawn、一次wait和零WebView调用。不存在production兼容分支。

## 4. 固定协议与时间契约

| 边界 | 测试约定 |
| --- | --- |
| 请求 | 一个 stdin JSON 请求并关闭 stdin：`{"protocol":1,"operation":"signIn","language":"en"}`；不在 argv 传凭据 |
| 输出 | 恰好一条 JSON+LF+EOF；stdout 总上限65536 bytes，含末尾LF；允许同一行JSON尾部空格，不允许额外行/空行；未知字段、重复键、坏JSON、状态/退出码不匹配拒绝 |
| 状态与退出码 | protocol 1，只接受 `ok/cancelled/error`；ok/cancelled退出0，完整error退出1；error+0等其他组合拒绝；取消仅protocol/status，错误仅protocol/status/code/message |
| 成功字段 | 仅protocol/status/cookie/browser/profile；browser固定slug为chrome/chromium/edge/brave/arc/vivaldi/opera/firefox/safari；profile精确匹配64位小写hex `[0-9a-f]{64}` |
| Cookie | 最大32768 bytes；仅 PLAN.md 名称白名单；控制字符拒绝，包括 NUL、TAB、LF、CR、DEL、C1 U+0085 |
| error字段 | code使用helper-contract §5固定enum；message为安全文本且≤512 UTF-8 bytes；513-byte多字节message拒绝，不以JS字符数代替byte数 |
| helper 期限 | 240000ms；期限前仍等待，到期限输出真实timeout error结果并以1退出；invalidRequest/inputClosed等完整error同样退出1 |
| 插件总期限 | 270000ms，包含账号 fetch；269999ms仍可等待，到270000ms必须拒绝，迟到 fetch 不得提交 |
| 平台路径 | darwin `.app/Contents/MacOS/browser-session`、linux `bin/browser-session`、windows `bin/browser-session.exe`；允许 host.dir 解析后的同一路径，参数为空数组，不探测PATH |

64KiB/32KiB为包含上限；Cookie正例仍为32768 bytes。stdout正例保持合法的64位hex profile，在序列化success之后追加JSON空格，使该行加LF恰好65536 bytes；超限反例使用同样合法对象与空格形成65537 bytes。Cookie超限与message超限使用UTF-8多字节值，避免以JS字符长度冒充byte上限。raw transport自校验要求输出逐字节保留，特别是重复键不得先经JSON.parse/stringify消失。

时间不是让测试睡240/270秒：VM Date/setTimeout使用可推进时钟；fixture进程内部240秒期限既有真实timer，也可由独立IPC推进其合成时钟。IPC只用于测试「窗口释放」「时间推进」，不是 stdin/stdout协议，也不暴露为host接口。真实子进程/管道与虚拟时间同时使用，证据应归类为**合成**。

`error` 的展示和取消通过安全Error断言，不允许 `signIn`返回null、undefined或假Account。未获程序授权须引导设置（`setup`），缺helper须解释安装不完整且不能伪装为未获授权；两者不得转WebView或探测其他程序。

## 5. 行为覆盖与当前红原因

| 场景 | 当前实际失败 / 后续断言目标 |
| --- | --- |
| 三平台成功登录与验证中storage不变 | 账号fetch进入时storage已经是新候选；验证成功前不得提交 |
| 账号头缺失、候选401/500、网络失败 | 头缺失/401删除了旧会话；500/网络失败保留的是新候选而不是旧会话 |
| 候选SAPISID及secure-cookie优先级 | header/hash断言已经到达原版代码；失败在验证前storage被覆盖，而不是hash算法或fixture错误 |
| signOut期间helper/fetch迟到 | 原版仍以fulfilled返回迟到账号，未来必须拒绝失效结果 |
| 重复登录期间helper/fetch迟到 | 第一次仍fulfilled，未来必须停止旧helper并拒绝旧验证结果 |
| helper240秒与插件270秒 | fixture240秒实际产生timeout结果，当前业务仍进入WebView路由；账号fetch在总期限270秒仍pending |
| EOF、额外行、JSON、状态/退出码组合、ID/browser、未知字段/重复键、message/Cookie边界 | 当前在 `LEGACY_WEBVIEW` 路由门槛失败；raw反例传输由独立fixture测试验证，不声称已证明原版解析这些helper输出 |
| 用户取消、helper权限拒绝、未授权、缺helper | 当前仍走WebView；未来需安全拒绝并保留旧账号，区分各错误 |
| 32KiB Cookie / 64KiB stdout精确边界正例 | 当前被旧路由拒绝；未来合法边界不能被误判超限 |
| 普通旧请求迟到401 | 新登录后旧请求401删除了替换会话，未来只失效对应旧会话 |
| 普通account未登录、普通当前会话401 | 当前通过，保留这两个原有契约 |

上表区分**到达并观测到的原版事务问题**与**尚未到达的未来helper协议分支**；不会将旧路由失败冒称各个协议解析分支都已经执行。

### 代表性失败摘要（仅合成值的角色名，不抄Cookie内容）

```text
Candidate must not replace storage before account validation
  actual: <synthetic candidate session>
  expected: <synthetic old session>

Failed candidate must not clear or overwrite the old session
  actual: undefined                 [candidate 401 / missing header]
  expected: <synthetic old session>

Late helper success after signOut must be invalidated
  actual: fulfilled
  expected: rejected

Pending fetch must not outlive the entire login transaction
  actual: pending                   [virtual elapsed 270000ms]
  expected: rejected

Original login still routes to the forbidden WebView
  actual error.code: LEGACY_WEBVIEW
```

有效运行另外观测到 `An old-session 401 must not clear the replacement session` 的actual为undefined。完整断言和场景输入在测试文件；本报告不包含真实会话内容。

## 6. 可复用的账号验证场景

不修改或导出私有方法；用这些现有系统边界验证后续内部改动：

| 内部业务职责 | 测试公共入口 / 复用场景 |
| --- | --- |
| `cookieValue` | `signIn()`候选含SAPISID；同时含SAPISID与 `__Secure-3PAPISID`时由fake fetch观察secure值优先 |
| `authHeaders` | 观察真实export发出的Cookie/SAPISIDHASH/x-goog-authuser；hash期望用独立Node crypto生成，不调用插件私有sha1 |
| `call` | `response(body,status)`、pending fetch gate和network reject，覆盖候选401与普通/迟到401；直接观察store和导出结果 |
| `account` | `accountBody(id)`生成合成真实API形状，覆盖account/name/imageUrl回传及空header；成功/失败后用 `account()`观察有效账号 |

`success(cookie)`、`accountBody(id)`、`response(body,status)`及 `h.hold()` 可供下一阶段追加业务场景；无播放模块依赖。

## 7. 生命周期证据的准确边界

`synthetic host disable kills the actual waiting child, without onDisable` 通过：adapter的宿主侧Close执行真实SIGKILL，等待真实child completion，读到EOF和信号退出码。未调用或虚构插件 `onDisable`回调。

**这只是隔离adapter的合成宿主停用证据，不是未修改上游App的停用/退出实测。** Node vm context也不等同于moejs VM销毁；此测试不证明App强杀、权限撤回竞态、进程树或真实Go helper生命周期。没有浏览器/UI/Keychain/真实登录测试，不替用户登录或授权。

前置阶段到红证据为止；其后主控接受helper-evidence.md第8节的真实Go进程/合成SQLite读取证据，才批准第9节JS切换。

## 8. 邻居仓库未修改的证据边界

本次worker从始至终没有对 `../mygo-music` 或 `../mygo-cloudmusic` 使用写工具，也没有执行会写入邻居仓库的命令；仅进行获准的只读调查。邻居仓库已有的初始git状态见 [host-contract.md §9](host-contract.md#9-开工前-git-范围证据)，不将那些既有改动归因于本任务。

此结论依据本worker的工具与命令执行范围，不是任务结束时的git差异复核，也不证明其他进程或协作者期间没有修改邻居。没有额外运行git验证。前置审批状态仅为历史；本次切换仍未修改邻居。


## 9. helper协议门槛通过后的JS切换

主控已接受 `docs/helper-evidence.md` 第8节的12项真实Go进程协议/合成Firefox SQLite读取测试，并明确批准JS切换。本次修改index.js、plugin.json、zh-CN提示、README、测试adapter和新增消费者edge，不修改helper或宿主；插件ID仍youtube-music，版本0.1.2，minAppVersion仍0.1.8，原有process路径保留并增加三个具体helper路径。

实际执行一次：

```sh
node --experimental-vm-modules --test tests/*.test.mjs
```

结果：**89 tests / 89 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，2763.284083ms**。没有重跑前置红测试确认，没有完整仓库检查。尝试的JS LSP references报告无可用language server，没有安装工具或假称LSP诊断通过。

通过的真实导出行为包括候选Cookie显式验证后提交、候选401不清旧会话、signOut/重复登录迟到结果拒绝、270秒覆盖pending账号fetch、协议字段/重复键/退出码/大小、一次wait、固定路径、取消和安装/授权错误区分。新增覆盖同值Cookie重登录后的epoch保护、escaped duplicate key、未知error code、error.message控制字符、Cookie重复冲突及固定安全错误说明。已固定keyringUnavailable为error/exit1，使用英/zh安全说明；其他未知code拒绝。

业务采用唯一保存的wait Promise和持续stdout消费；取消/270秒期限可立即拒绝export，迟到fetch仍只能收敛同一进程Promise，不能提交storage。host.readLine去掉行结束符，JS以协议要求的LF计byte上限，但**不能观察最终LF是否真实缺失**，不虚称能验证它。stderr/raw helper message不作为JS展示文本；helper本身的stderr安全责任不被测试adapter代替。

测试adapter只修正真实进程控制生命周期：已kill窗口的synthetic release不再向关闭IPC写消息；proc仍使用真实Node子进程/管道。安装缺失按本次主控决定与未授权同为setup，但安全说明和断言明确区分安装不完整与设置授权，不是降低业务断言。

这仍是Node VM与合成host/fetch证据，不是原版App、真实浏览器账户或Keychain操作。最终本机完整包/签名/解包副本bad-request证据由release-evidence.md单独记录。

## 10. 最低宿主运行时globals的固定源码核对

主控要求不能以Node harness注入globals推断宿主能力。本轮只核对第一手固定版本源码，没有重跑JS测试、Go/runtime测试或宿主，也没有增加compat检测、polyfill或新host接口。

官方MyGo Music **v0.1.8 / commit `2e269a9bbcb017be036e42dd2e506c1bd1391247`** 的 [go.mod:8](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/go.mod#L8) 固定 `github.com/MoeForge/moejs v0.1.0-alpha.11`。其 [Plugin.start:413–447](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L413-L447) 先创建moejs Runtime和event loop，再执行 `webapi.Install(loop, p.webOptions())`，之后才 `installHost`与加载插件模块；不是本地新接口的推断。

实际执行 `GOTOOLCHAIN=go1.27.4 GOWORK=off GOENV=off go mod download -json github.com/MoeForge/moejs@v0.1.0-alpha.11` 得到官方tag来源commit **`ffea31020abbb2e64bc41ac82f06bffc8560075a`**，module hash `h1:VVDuqn14Dzlhcs17gDp3X43uvKkxi7OK7SZvkd0moEc=`。以下链接固定该commit，读取的是这一版本的模块缓存，不是主分支或后续runtime。

| Global / 用途 | 固定版本源码依据 | 当前登录是否依赖 |
| --- | --- | --- |
| TextEncoder / UTF-8 byte计数 | [engine/builtin_text.go:30–33](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/engine/builtin_text.go#L30-L33) 无条件注册lateGlobal；[79–105](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/engine/builtin_text.go#L79-L105) installText建立构造函数/encode并bindGlobal；[136–160](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/engine/builtin_text.go#L136-L160) encode计算UTF-8长度并返回Uint8Array，lone surrogate按U+FFFD处理 | 是；它是该runtime内置，不是Node才有。插件原有sha1也使用TextEncoder；保留现有能力，不增加fallback |
| Promise / 事务取消 | [engine/builtin_promise.go:19,45–80](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/engine/builtin_promise.go#L19-L80) 注册并bindGlobal Promise，明确提供then/catch/finally、race/resolve等 | 是；270秒与迟到拒绝由Promise.race、generation和提交前检查保证，不依赖AbortController |
| Headers / Request / Response | [webapi/webapi.go:99–113](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/webapi/webapi.go#L99-L113) Install调用e.install；[413–436](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/webapi/webapi.go#L413-L436) 注册Headers/Request/Response、fetch等global | 新登录未构造这些对象；fetch继续使用普通headers对象和服务端返回Response。harness的额外注入不是需求依据 |
| AbortController / AbortSignal | 同一 [webapi/webapi.go:420,434–436](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/webapi/webapi.go#L413-L436) 在Install后定义global；bare runtime没有这些Web APIs，不能混为一谈 | 当前index.js登录没有使用它们，更不以abort是否奏效作为禁止迟到storage写入的条件 |

该版本 [webapi/api_test.go:317–332](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/webapi/api_test.go#L317-L332) 的既有测试还明确检查共享builtins里的TextEncoder不可随意覆盖且encode为function；[TestGlobals:37–50](https://github.com/MoeForge/moejs/blob/ffea31020abbb2e64bc41ac82f06bffc8560075a/webapi/api_test.go#L37-L50) 列出Headers/AbortController等安装结果。本轮只读这些测试，不假称运行通过。

结论：新登录实际使用的TextEncoder与Promise有官方最低版本源码依据，不需要替换为兼容计数函数。Node的89项绿测试仍仅是消费者行为证据；本节补足最低运行时能力的源码证据，不冒充原版App实机验收。release构建仍遵守主控的helper源码稳定门槛，尚未启动。

## 11. process错误优先级与stdout分配边界修正

主控指出stopFailed/cleanupFailed只写不读；按其观察直接修正，不重跑确认旧问题。两个flags已删除：kill异常只在尚无已分类输出错误时记录安全process错误；原始work失败保存在job.failure并供finally读取，收尾await失败仅在没有原始失败/取消时成为process错误，不覆盖cancelled或extraResult等原始分类。没有新增logging或host接口。

stdout先以 `line.length > 65535` 拒绝明显超过含LF的64KiB上限，再对可能合法的首行进行UTF-8 byte计数。已有outputError后仅继续readLine到EOF并丢弃，不再encode或累计每条错误行；host已分配的Scanner字符串不被这项JS优化伪称为预先阻止。

仅新增原有用例未覆盖的四个edge：模拟OS信号失败时取消分类保留、额外结果分类保留，以及超限首行/额外结果后续行禁止编码分配。signal fault只作用于真实Node proc的kill边界，stdout/退出仍由实际子进程完成；不是成功返回的no-op进程。测试在finally恢复kill方法，fixture窗口release以Node child.killed判断实际信号是否已送出，不把失败尝试当成功kill。

实际只运行下述受影响集合一次：

```sh
node --experimental-vm-modules --test --test-name-pattern='kill failure|byte allocation guard|protocol rejects (extra stdout line|oversized stdout)|signOut during (the helper window|fetch)|second login cancels|270s whole-login|protocol accepts (cookie exactly|stdout exactly)|fixture: gate really delays' tests/login.test.mjs tests/fixture.test.mjs
```

结果：**13 tests / 13 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，626.847583ms**。保留前一轮89/89作为当时的整体消费者结果，没有扩跑完整套件、runtime/宿主或浏览器检查。编码边界通过会拒绝不应发生encode的测试TextEncoder观察，仍属于合成边界证据，不是64MiB内存benchmark。

release仍等主控的helper源码稳定通知，没有开始构建或读取真实Cookie/账户。

## 12. Cookie value的RFC octet消费边界

按主控已核对的helper safeValue语义，JS对每个拆分pair的value验证RFC Cookie octet：仅ASCII `0x21 / 0x23–0x2b / 0x2d–0x3a / 0x3c–0x5b / 0x5d–0x7e`，排除非ASCII、空格、双引号、逗号、分号和反斜杠；保留合法base64的 `+ / =`。只处理Cookie分隔符后的前导ASCII空格，不trim掉value尾部空格，避免将非法值静默变为合法值。签名算法、authHeaders候选传递、generation/epoch和fallback策略未改变。

新增最小合成消费者输入：小非ASCII、双引号，以及针对原trim行为的尾部空格；都经真实Node process fixture输出，在账号fetch之前以protocol失败并保留旧会话。增加合法base64 Cookie octet正例，复用现有独立Node crypto验证SAPISIDHASH；32KiB正例与重复冲突断言保持。

实际执行一次聚焦命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='candidate authentication uses|protocol accepts cookie exactly 32KiB|new consumer edge rejects (small non-ASCII cookie value|double-quote cookie value|trailing-space cookie value|conflicting duplicate cookie|identical duplicate cookie)' tests/login.test.mjs
```

结果：**9 tests / 9 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，458.894625ms**。这是行为/合成进程边界验证，没有全源码字符串断言、完整套件、真实账户或宿主操作；release仍等待helper源码稳定通知。

## 13. 独立最低版moejs实际运行proof

按主控批准，在自有临时目录 `scripts/.tmp/moejs-minimum-ZNa6bg` 创建独立Go module，直接固定 `github.com/MoeForge/moejs v0.1.0-alpha.11`，没有使用helper的MVS版本、host internal或邻居模块。实际加载当时的当前index.js字节，不重写其源码，不加compat/polyfill；以真实moejs Runtime、官方eventloop和webapi.Install执行。

临时go.mod：

```go
module minimum-runtime-proof

go 1.27.3

require github.com/MoeForge/moejs v0.1.0-alpha.11
```

桥接只实现本次所需边界：内存storage、locale/t、signInPrompt、真实Node fixture进程的stdin/write/closeStdin/stdout/readLine/exit/wait/kill，以及替换fetch的离线NativeFunction。readLine/wait通过官方 `Loop.NewPromise` 从真实进程goroutine回到loop，wait使用单消费通道并记录次数；不是无操作proc。webapi先真实安装，真实网络Allow拒绝，fetch仅返回合成账号DTO/json NativeFunction，不建立HTTP/localhost服务，不注入Node的TextEncoder、Promise或RegExp。

用公开 `Runtime.Export`、`CompileScript`、`RunScript`、`CallFunction`与 `Loop.Run`调用真实signIn/account出口；每场景10秒独立上限，收尾关闭api/loop并确认真实子进程已退出。成功场景检查账号fetch进入时旧storage仍在、候选SAPISIDHASH由独立Go sha1核对、成功后保存并由account返回新账号。中文error/cancel场景检查安全固定文案、无候选fetch、旧storage和旧account保留。

本次实际命令（临时目录现已删除，记录的是执行命令而非现存测试入口）：

```sh
proof="$PWD/scripts/.tmp/moejs-minimum-ZNa6bg"
repo="$PWD"
node_bin="$(command -v node)"
cp tests/fixtures/browser-session.cjs "$proof/browser-session.cjs"
cd "$proof"
GOTOOLCHAIN=go1.27.4 GOWORK=off GOENV=off go list -mod=mod -m -json github.com/MoeForge/moejs
GOTOOLCHAIN=go1.27.4 GOWORK=off GOENV=off CGO_ENABLED=0 go run -mod=mod . "$repo" "$node_bin" "$proof/browser-session.cjs"
```

版本查询实际返回 `Version: v0.1.0-alpha.11`、`GoVersion: 1.25`，没有Replace；proof实际使用固定Go1.27.4。一次proof的完整场景结果：

```text
PASS mode=ok language=en realNodeProcesses=1 waitCalls=1 account=@fixture-new
PASS mode=error language=zh-CN realNodeProcesses=1 waitCalls=1 account=@fixture-old
PASS mode=cancelled language=zh-CN realNodeProcesses=1 waitCalls=1 account=@fixture-old
```

命令exit0，总耗时4.76秒。中文error为keyringUnavailable/exit1，断言文案为「浏览器密钥环或密钥环工具不可用」而非fixture raw message；取消exit0，断言「已取消浏览器会话登录」。成功JSON/sticky-RegExp扫描、Promise/generation流程、TextEncoder字节计数和SAPISIDHASH，以及异步proc readLine/EOF/单次wait，均由最低版runtime实际执行，不再仅有Node VM证据。

随后 `rm -rf -- scripts/.tmp/moejs-minimum-ZNa6bg` exit0，删除本次临时main.go、go.mod/go.sum与复制的fixture资源；没有把它作为产品或保留整宿主模拟器。未运行宿主测试、helper/浏览器、真实Cookie/账户、GUI或localhost；这仍是**固定runtime + 合成host/fetch + 真实fixture进程**证据，不是未修改上游App验收。

最后清理中 `rg -n 'legacyProbe' tests` 无匹配，既有取证选项已删除，仅保留抛错的旧WebView路由守卫。call与readAccount补入显式cookie参数表示候选验证/不清旧storage的必要arity注释；纯注释未另跑检查。release仍待主控ready消息。

## 14. 普通account与liked缓存的认证owner竞态

主控源码观察作为失效竞态依据，不重跑确认；新增真实导出回归按要求先红后修。普通account读取捕获当前sessionEpoch与原Cookie，await成功后若owner已失效则抛安全unavailable，不返回旧Account、不宣称当前会话过期、不重试。显式候选readAccount继续由signIn generation控制。

自动旧会话401现在调用expireSession，仅清旧cookie/likedSet并推进epoch；显式signOut调用endSession，仍取消generation、kill并拒绝用户正在进行的helper事务。旧401仍会使其自身账号请求以signIn失败，但不误杀新的导入；迟到旧401不能清新会话的既有guard保持。

likedIds在首次browse和每页continuation await后检查epoch，owner匹配才解析/继续分页，发布likedSet/likedAt前再次检查；isLiked也在await后检查以覆盖已缓存Set的microtask窗口。like保留既有API写入与返回语义，仅在epoch仍属同一账号时修改cache。没有改变歌曲/歌单解析、分页上限、like请求体或添加刷新/续期/重试。

新account竞态红命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='authentication race:' tests/login.test.mjs
```

实际 **3 tests / 0 pass / 3 fail / 0 cancelled，exit1，152.659209ms**：新登录后旧200与signOut后旧200都错误fulfilled；旧401在helper等待时实际killCalls=1。修复account/自动过期后、主控追加liked owner范围时，已启动的受影响认证集合得到13/13通过（572.47225ms）；这是中间结果，不替代最终合并集合。

随后新增liked owner回归红命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='liked cache owner:' tests/login.test.mjs
```

实际 **4 tests / 1 pass / 3 fail / 0 cancelled，exit1，159.706208ms**：旧browse错误fulfilled并可重写新缓存、旧like完成把新账号目标从false改成true、缓存isLiked在signOut后的await错误fulfilled。同账号正常读/like/removelike/caching正例已通过，证明不是fixture解析错误；业务断言不删弱。

修复后最终只执行一次合并受影响集合：

```sh
node --experimental-vm-modules --test --test-name-pattern='authentication race:|liked cache owner:|ordinary account|late ordinary-account|request epoch|candidate 401|signOut during|second login|kill failure cannot replace classified cancellation' tests/login.test.mjs
```

结果：**17 tests / 17 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，631.040875ms**。新登录场景仍使用真实Node fixture进程；browse/like仅为离线fetch gate，没有真实点赞或账号操作。harness只在这些用例显式允许browse/like/like-removal路径，其他用例默认account-only；没有放宽全站网络边界。

本轮只改index.js的认证owner guard、两条zh-CN安全说明、相关consumer tests与上述测试路由边界。没有播放/歌词/歌单业务改写，没有宿主/邻居或helper改动。此前独立最低版moejs proof已结束并删除临时目录；本轮未引入新runtime API，不重跑其已成功场景或完整套件。release仍待主控ready消息。

## 15. stale 401分类闭环与最终JS集成合同

主控源码观察指出旧401即使不删新Cookie仍无条件报signIn；既有late ordinary-account回归先补严格unavailable/非过期说明断言，再实际跑红：

```sh
node --experimental-vm-modules --test --test-name-pattern='late ordinary-account 401' tests/login.test.mjs
```

实际 **1 test / 0 pass / 1 fail，exit1，106.067292ms**，actual code=signIn、expected=unavailable。没有重跑确认源码观察，只执行增强后的回归红证据。

call仅改非candidate、非anonymous的401分类：epoch/Cookie不匹配则安全unavailable；仍匹配则expireSession并signIn；显式candidate401仍由登录验证失败处理、保留原值。不改变响应解析、签名、业务请求或增加重试。加入英/zh「会话请求已不再有效」，同值Cookie epoch回归也严格断言unavailable。

修后实际一次聚焦：

```sh
node --experimental-vm-modules --test --test-name-pattern='late ordinary-account 401|ordinary account 401|candidate 401|authentication race: ordinary 401|request epoch' tests/login.test.mjs
```

结果 **5 tests / 5 pass / 0 fail / 0 cancelled，exit0，229.68025ms**，覆盖当前401、候选401、旧401不误杀待导入helper及同值Cookie旧epoch分类。

helper-t5稳定通知后，完整darwin/arm64包已构建。其后按主控要求仅运行当前阶段完整JS集合一次：

```sh
node --experimental-vm-modules --test tests/*.test.mjs
```

最终 **104 tests / 104 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，3050.209791ms**。后续打包scripts仅加强暂存MyGo/sweetcookie基线检查，JS源码未变，不重复已通过套件。真实完整bundle、adhoc签名、原生bad-request、归档hash/inventory见release-evidence.md第6节；Node tests、最低版moejs独立proof与这些包装证明都不伪称原版App或真实账户验收。

## 16. cookieUnavailable 安全文案与消费者语义合同

本次仅纠正插件对 `cookieUnavailable` 的解释：该既有错误码除没有签名材料外，也可来自 Keychain 工具通用失败、解密失败或值校验失败，不能断言用户 Profile 一定没有有效会话。固定英文改为「No usable YouTube Music session could be imported; it may be signed out, expired, or unreadable」，zh-CN 同步为「未能导入可用的YouTube Music会话；可能未登录、已过期或无法读取」。删除只服务该 code 的旧 translation key，不保留兼容别名；错误码与协议不变。

既有 Node consumer suite 没有 `cookieUnavailable` 专用回归，本次新增 en/zh-CN 两条：通过实际 `signIn()` 导出和真实 Node fixture 子进程返回 `cookieUnavailable` / exit1，断言旧 storage 保留、候选 account fetch 为零、不走 WebView、不启动 fallback helper、单次 wait，并确认不展示或记录 fixture 原 message/stderr。文案断言是「导入失败 + 可能 + 未登录/过期/无法读取」的语义合同，不固定完整词句。harness 只增加可选 t/language 边界，英文默认保持不变；中文测试加载实际 locales/zh-CN.json，由 `host.t` 边界翻译真正 signIn 抛出的错误。

先加入 consumer 回归与最小 locale seam，保留旧产品文案，实际运行红命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='cookieUnavailable preserves uncertainty' tests/login.test.mjs
```

结果：**2 tests / 0 pass / 2 fail / 0 cancelled / 0 skipped / 0 todo，exit1，171.513041ms**。英文与中文都准确失败在「必须容许无法读取凭据，而非断言已登出 Profile」的断言；actual 分别为原英文与原中文无有效会话提示。错误码、旧 storage、零候选 fetch 和不泄漏原 detail 的前置断言已到达，没有用用户实际导入重新确认错误。

随后仅修改 index.js 的此 message 常量与 locale 此键，实际只运行一次合并聚焦绿色命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='cookieUnavailable preserves uncertainty|helper permission denial|helper keyring unavailable|helper errors use fixed messages|user cancellation' tests/login.test.mjs
```

结果：**6 tests / 6 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，387.138875ms**。覆盖新增英文/中文语义合同，以及既有取消、permissionDenied、keyringUnavailable、固定安全消息不显示原 message/stderr 的相邻错误路径。两次命令仅有 Node experimental VM modules 警告；没有 Go 测试、真实 helper、浏览器、Keychain、Cookie 或账号请求。

文案修正不是 Chromium metadata 根因修复，不能证明用户实际失败只有某一原因。本次未碰 helper、PATCHES、helper-contract、版本、Go 依赖、scripts、bin/dist、宿主/邻居或 GEB；源码版本维持 0.1.3。没有提交或打包，darwin/arm64 完整 release build 必须等待主控收到 good 稳定通知后另行明确放行。

## 17. 记住 Profile：首个公开 Account 回归红证据

实施前新增 `tests/remembered-profile.test.mjs` 的首个垂直切片，经真实 `account()` 导出观测记住来源首次读取。隔离 storage adapter 仅种入 `authSession={cookie,source:{browser,profile},accountHandle}`，不种旧 cookie；期望调用 protocol2 的 importSelected、用新 Cookie 进行一次候选账号验证、返回独立 renderer channelHandle 所指 Account，最后一次 set 原子提交完整 record。候选验证回调检查旧 record 在验证期间不变；无 picker prompt、WebView 或 fallback。所有值为合成凭据/来源/账号，未访问真实数据。

既有 harness 仅增加可注入 storage adapter；真实 Node fixture/pipes 保留。fixture 切换 protocol2，严格区分 signIn（可有成对 browser/profile）与 importSelected（必有成对 browser/profile），拒绝未知字段/任意 path、重复键、错误字段类型/来源、旧协议或非整数字面协议，以及缺换行/额外JSON。没有协议1 shim；既有 login/fixture 契约尚待后续迁移，未运行这些旧集合。

实际仅运行一次首红：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile: first account refreshes' tests/remembered-profile.test.mjs
```

结果：**1 test / 0 pass / 1 fail / 0 cancelled / 0 skipped / 0 todo，exit1，154.025583ms**。准确失败在「A saved source must produce a validated Account on its first authenticated read」，actual=null。当前 production 仍只读取旧 cookie storage 键，所以种入新 authSession 后没有返回 Account；本次未触发旧 signIn 的协议冲突，失败不是 syntax、fixture 管道或坏请求。真实 subprocess/candidate/提交后续断言已写入，但因首个业务断言失败，本轮未到达，尚未证明绿色。

主控随后扩展唯一脚本修改边界：`scripts/plugin-archive.go:385` 的 validateProbe 协议值由1同步为2，原字段数、状态/code、安全message限制和其他行为保留。没有运行 Go/check/build，不修改 build-plugin.mjs 的 bad-request 输入或 sidecar schema；该门槛将在另行 package GO 后由实际四个 probes验证。

本阶段未改 production JS/helper/版本/配置，未运行完整测试或实际导入。红证据交主控后等待 production GO，再继续消费者契约迁移、必要边界回归及最终一轮受影响 JS 绿色检查；不能把此单条红称为全功能覆盖或用户现场复现。

## 18. 记住 Profile：身份、迁移、失败保留与手动替换回归红证据

在 production JS 尚未切换的当前工作树新增优先边界 consumer cases，复用实际 account/signIn/signOut 导出、真实 Node fixture subprocess 与隔离 storage/fetch。source mismatch 精确使用既有 JS `protocol` 错误码，不新增 invalidResult 约定；helper 不得伪造 JS 本地 identityRequired/accountChanged。旧 login/fixture 合同已机械迁至 protocol2 与 authSession，当前401保留完整 record，signOut仍清新旧键；尚未跑这些迁移后的完整集合。

新增边界包括：同源同Cookie不同channelHandle拒绝；缺renderer handle/保存handle为空不采用姓名fallback；automatic profileUnavailable/permissionDenied/network/candidate401/timeout/坏JSON失败保持完整record且memoized/no fallback；legacyCookie实际临时JSON文件的一次迁移、先set完整record再删旧值、source:null不授予auto，以及写失败仍留旧值；manual旧source预选/取消不改record、成功明确切换来源与账号、缺handle的手动成功在下一VM要求identity，以及manual使在途auto迟到结果失效。disk adapter使用实际私有临时文件和atomic rename，不以Map重新seed模拟重启。

第一次聚焦运行：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile: rejects|remembered profile edge: (legacy Cookie|failed legacy|missing saved|automatic)' tests/remembered-profile.test.mjs
```

**12 tests / 0 pass / 12 fail / 0 cancelled / 0 skipped / 0 todo，exit1，167.925958ms**。source/identity/automatic错误cases实际得到fulfilled而不是rejected，因为旧account忽略authSession并返回null；legacy迁移正例虽取得合成Account，却实际完整record写入次数为0；迁移写失败case旧代码仍进入账号请求，触发「failed migration must not proceed to account」断言，实际error.code=ERR_ASSERTION而非storage。后者证明迁移前置契约未执行，不声称本次已触达失败set边界。没有syntax错误、真实network、Cookie或Keychain访问。

随后另一个手动策略垂直切片聚焦运行：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile edge: (manual cancel|successful manual|manual success|manual replacement)' tests/remembered-profile.test.mjs
```

**4 tests / 0 pass / 4 fail，exit1，201.843834ms**。旧production发送/接受protocol1，严格protocol2 fixture及结果令cancel实际code=protocol而非cancelled，两个manual成功case也在协议消费阶段拒绝，尚未到达来源提交/缺handle后续断言；manual替换case在auto应pending的前置断言得到fulfilled，体现缺少自动读取。该次另暴露未被消费者使用的hold gate在cleanup拒绝所致unhandledRejection，不能把它混同产品根因或当作干净最终红。

只将这一替换case的测试gate改为独立deferred，并在t.after resolve合成响应，避免未使用gate在cleanup拒绝；业务断言不变、不抑制产品错误。修正测试隔离后仅重跑该一条：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile edge: manual replacement invalidates' tests/remembered-profile.test.mjs
```

**1 test / 0 pass / 1 fail / 0 cancelled / 0 skipped / 0 todo，exit1，73.5075ms**。精确红仍为auto actual=fulfilled、expected=pending，无额外异步活动或unhandledRejection。此红锁住缺功能前提，未声称已经观察到新auto实现的manual取消分支。

上述结果是实际旧production公共seam的合成红，不是用户现场复现；尚未取得整套绿色，先前并发/7日disk/signOut晚auto cases本轮未执行。仅修改指定tests与末尾追加本证据，未改production、Go/helper、配置/版本或产物；未运行build/GUI/浏览器/实站。最终受影响JS三个文件的绿色与语法检查等待主控明确GO。

## 19. host storage 先变内存后失败：消费者补偿保存红证据

主控提供真实 host.storage.set 顺序：先替换内存值，再写JSON；写失败不自动回滚。新增唯一 manual commit regression，用隔离 adapter 先 values.set 新authSession，再第一次抛 persistence failure，后续恢复write允许；经真实signIn导出与Node fixture进程验证失败后旧完整record应恢复，下一次account应使用旧Cookie/账号且不取得新source的auto授权。没有改宿主或读取真实storage。

本次静态读取的production writeAuth仍仅set/catch→storage，没有补偿逻辑；在good修复前实际一次聚焦运行：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile edge: a host write that mutates then fails' tests/remembered-profile.test.mjs
```

**1 test / 0 pass / 1 fail / 0 cancelled / 0 skipped / 0 todo，exit1，167.212333ms**。signIn已准确reject `storage`，adapter也已证明先更新到合成新Cookie后才throw；随后精确失败在「A failed host write must restore the complete previous Cookie, source authorization and account identity」，actual=false。不是协议/fixture/syntax失败，也未打印凭据或原record内容。下一次account/无新source授权断言已写入，但因恢复断言失败本次未到达。

该实际红交主控/good处理同一writeAuth补偿路径；不重复铺automatic commit failure组合，已有迁移失败case继续要求旧Cookie留存且authSession无残留。未修改production或宿主，未跑Go、build、宽suite、GUI/浏览器/真实登录；最终绿色仍待core stable与主控GO。auto候选fetch270秒deadline新case仅准备，尚未单独运行，不假称已有红绿。

## 20. protocol2 / remembered Profile 最终受影响JS集合：首次绿色检查结果

主控明确确认production源码及storage补偿、pending manual处理稳定后，实际只运行一次约定的三个JS文件集合：

```sh
node --experimental-vm-modules --test tests/login.test.mjs tests/fixture.test.mjs tests/remembered-profile.test.mjs
```

结果：**139 tests / 137 pass / 2 fail / 0 cancelled / 0 skipped / 0 todo，exit1，4131.370833ms**。不能宣称最终全绿；没有立即重跑或删弱失败断言。

本轮22项remembered Profile cases全部通过，包括first Account复用候选验证、Account/Home/Playlists共享一次importSelected、source mismatch精确protocol、同Cookie不同handle、缺handle、失败memoization、七日真实临时JSON跨VM读取、signedOut不auto、legacy一次迁移/set失败保护、manual预选/取消/切来源/缺handle下一VM失败、signOut/手动替换使迟到auto失效、auto候选fetch共享270秒deadline，以及host先变内存后失败恢复旧record。fixture协议2正例与strict拒绝也全部通过。所有这些是隔离storage/fetch与真实Nodefixture进程证据，非Gohelper或用户实站。

两个失败均为既有liked owner业务合同，交production owner处理，不机械改expected：

1. `tests/login.test.mjs:612` 的 `liked cache owner: old like completion cannot change the new account's isLiked result`：`:634` 期望原账号已经完成的API write仍fulfilled，只禁止修改新账号缓存；实际rejected。主控需核对新通用认证guard是否改变了已完成write的原返回语义。
2. `tests/login.test.mjs:639` 的 `liked cache owner: a cached isLiked await rejects after signOut`：`:646` 期望注销后的在途cached isLiked reject；实际fulfilled。主控需核对认证await/epoch捕获时机是否让注销前启动的缓存读取错误当作注销后的普通读取返回。

同一shell批次随后仅执行node语法检查（每个exit0）：

```sh
for source in index.js tests/login.test.mjs tests/fixture.test.mjs tests/remembered-profile.test.mjs tests/support/harness.mjs tests/support/disk-session.mjs tests/fixtures/browser-session.cjs scripts/build-plugin.mjs; do
  node --check "$source"
done
```

实际汇总 `suite_exit=1 syntax_exit=0`，shell整体exit1，耗时4.58秒。没有Go/check-only/build、GUI、真实network、Cookie/Keychain/浏览器资料、实际导入或git。本次仅末尾追加实际证据，没有修改production、测试期望或产物。未获package GO，尚未打包；等待主控处理两个production合同偏差并明确下一步。

## 21. 两处liked owner修复后的聚焦绿色证明

主控read接受第20节实际失败后，由production owner修正旧API write成功完成的返回语义及cached isLiked等待前的generation guard；本验证worker不改变任何test expected，不重跑原139项baseline、fixture或语法检查。

收到源码稳定与明确GO后，实际只运行一次聚焦集合：

```sh
node --experimental-vm-modules --test --test-name-pattern='liked cache owner:|remembered profile' tests/login.test.mjs tests/remembered-profile.test.mjs
```

结果：**26 tests / 26 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，940.333042ms**，shell耗时1.14秒。四项liked owner均通过：旧browse不发布/不续页，旧like完成正常fulfilled但不更新新缓存，cached isLiked在signOut后reject，正常同账号缓存/write语义保持；22项remembered Profile也全部再次通过，涵盖首次共享自动读取/提交、身份与来源绑定、失败记录保留、七日disk新VM、migration/补偿存储及取消/迟到结果。

第20节的139项首次结果仍保持137pass/2fail历史，不改写为当时全绿。最新证据是在两个production修复后一次26项受影响回归全绿，而不是再次运行全部139项或真实用户登录。只有Node experimental VM modules警告，无额外异步失败。本次仅追加证据，未改代码/测试期望，未执行Go/build/GUI/浏览器/Keychain/Cookie或实站验证；完整打包仍待good native/docs收尾及主控另行GO。

