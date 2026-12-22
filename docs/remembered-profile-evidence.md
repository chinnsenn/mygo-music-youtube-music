# 记住 Profile：protocol2 / authSession 实施证据

## 1. 当前交付契约与边界

插件/helper版本均为`0.1.4`，协议clean cutover为`protocol:2`，`minAppVersion`仍为`0.1.8`。不兼容protocol1；没有新增依赖、宿主Interface、浏览器扩展、OAuth/WebView、Cookie白名单或密码学分支。

手动明确点击“导入并记住”后，候选账号验证成功才保存完整`authSession={cookie,source:{browser,profile},accountHandle}`。source是已发现品牌与64位lowerhex opaque Profile ID，不能由请求提供path。每个插件VM第一次非匿名认证只共享一次`importSelected`和候选`account_menu`验证；首轮等待的Account调用复用该次候选Account，后续新Account调用仍使用新Cookie正常请求，不永久缓存“登录状态”。其他认证消费者等待同一首次任务，候选验证与匿名请求不自等待。

旧`cookie`键仅在首次认证或手动登录前迁移一次为`source:null/accountHandle:""`；先成功写新record再删除旧键，没有旧键读取shim、没有默认空record写入，也不授予auto。用户需首次重新明确“导入并记住”才启用以后同源读取。Keychain仍可能再次提示，process许可不是OS授权。

自动来源必须唯一匹配；失踪/重复/其他品牌不fallback到别的Profile。账号handle来自renderer明确的`channelHandle`，不从昵称fallback或Profile.Email取得。缺可靠handle或handle变化要求manual确认，不静默换账号、不声称handle永久不变；manual无handle可以成功，但下个auto会要求identityRequired。自动返回来源与请求不同使用既有JS`protocol`错误；`accountChanged/identityRequired`是JS本地错误，不接受helper伪造。

manual候选未提交时，旧账号仍可正常请求，ensure不等待manual任务且抑制新auto；只有成功commit才切换记录。失败memoized本VM，不循环读取、不用旧快照兜自动成功。普通401保留完整record并阻止旧epoch结果污染新账号；只有显式signOut删authSession及旧cookie残留、撤销auto并取消迟到任务。

## 2. 存储异常补偿与请求owner语义

主控提供的真实宿主契约是storage.set先改内存值，再writeJSON，错误不会自动恢复内存；本worker没有重新读取或修改宿主。`writeAuth`在调用set前保留previous record，保存失败通过同一storage接口恢复previous；原来没有record则remove新authSession。保存和补偿失败均明确抛`storage`，不吞失败、不输出原record或原错误路径。正常成功只有一次完整recordset。

宿主已有`.part+rename`承担正常磁盘原子替换；异常补偿可能自身失败，旧键迁移与新键不是绝对跨key事务。没有声称storage不可用时一定能恢复磁盘或内存。README与PLAN当前正文明确说明该限制，旧历史证据不改写。

首轮JS实际集合发现两个既有owner合同偏差，随后只做局部修复：

- 已发送到原账号且HTTP200完成的like写操作正常fulfilled，不重发、不换Cookie；返回语义与读结果分开，旧完成只在原epoch可改liked cache。旧失败/401仍先检查owner，不能误标新账号需要登录。
- cached isLiked在第一次await之前捕获signInGeneration，await后拒绝注销/手动换账号；正常auto只改变epoch，因此允许首次auto初始化，再捕获epoch。没有删除或改弱消费者断言。

## 3. helper 首红：真实公共seam，13 passed / 13 failed

工作目录`helper`，实际在修改helper production前执行：

```sh
go test -count=1 -run '^(TestSelectedRequestRejectsUnsafeSelectors|TestRuntimeSelected.*|TestRuntimeRemembered.*|TestWindowRememberImportConsentInteraction)$' -v .
```

实际exit1，工具汇总**13 passed / 13 failed**，wall time **6.80s**；完整输出由工具保存在`$HOME/Library/Application Support/rtk/tee/1795930997_go_test.log`。

失败包括旧protocol1仍被接受、2.0/2e0分类不符合新严格合同、指定来源/预选请求被旧parser拒绝且输出仍protocol1，以及实际Picker缺少“今后自动读取”的授权文字。不是编译或不合法fixture导致的假红。

公共回归seam：

| 测试 | 消费者行为 |
| --- | --- |
| `TestSelectedRequestRejectsUnsafeSelectors` | ReadRequest拒绝旧版本、非整数字面protocol2、未知字段/path、重复/escaped重复、错误类型、缺来源、未知品牌及非lowerhex ID。999的原错误意义保留。 |
| `TestRuntimeSelectedImportsExactSourceWithoutPicker` | runRequest真实读取唯一选中Firefox合成SQLite，输出确切Cookie/来源；present回调不能被调用，两个来源前后hash不变。 |
| `TestRuntimeSelectedUnavailableNeverFallsBack` | 失踪、重复、其他品牌返回profileUnavailable且无Cookie；可fallback来源的value=NULL会使错误读取失败，不能偷偷改读。 |
| `TestRuntimeSelectedCancellationAndDeadlineDoNotRead` | 已取消/入口deadline的请求不发现、不读取、不显示Picker，输出相应错误。 |
| `TestRuntimeRemembered*` / `TestWindowRememberImportConsentInteraction` | 预选正确来源但不读取；失踪预选说明并保持manual；实际UI明确授权，只有点击“导入并记住”才产生结果，取消与迟到结果仍受原合同保护。 |

生产复用现有DiscoverProfiles/ImportSession，没有修改browser.go/cookies.go或读取器密码学。旧Go tests只机械更新protocol2和授权按钮合同，保留字段/大小/取消/来源/Grid断言；runtime进程fixture使用现有radio Grid明确选择，不改产品布局。

## 4. helper 聚焦race绿：61 passed，仅一次

工作目录`helper`，实际执行：

```sh
go test -race -count=1 -run '^(TestProtocol.*|TestSelectedRequest.*|TestRuntimeSelected.*|TestRuntimeRemembered.*|TestWindow.*|TestHelperProcessProtocolWithRealReader|TestHelperProcessKillDoesNotEmitCancelled)$' -v .
```

实际exit0，工具汇总**61 passed**，wall time **10.72s**。覆盖严格ReadRequest、互斥单结果/截止、selected真实受限读取与noUI/不可用来源、预选、原Window交互/取消/安全呈现、真实测试子进程协议及kill结果边界。没有运行helper宽suite或vendor/第三方集合。

该61项集合之后未重跑。后续只在`window_gui_test.go`增加native合成fixture的PID/action-count标记和Go test输入适配；native本身实际编译/运行了这些测试辅助代码，未将其宣称为额外race覆盖。production不读取这些测试环境变量。

## 5. JS证据由fast执行：保留137+2历史，最终聚焦26/26

本worker没有运行JS tests、Node语法检查或打包；以下来自fast实际报告及[plugin-test-evidence.md](plugin-test-evidence.md)第17–21节，主控已核对。

首次Account回归红：

```sh
node --experimental-vm-modules --test --test-name-pattern='remembered profile: first account refreshes' tests/remembered-profile.test.mjs
```

实际1 fail / exit1，Account actual=null，非syntax/fixture错误。身份、迁移、失败保留及host先改内存再throw的额外红保留在第18–19节；没有把未触达的断言假称已运行成功。

首次三个受影响文件集合：

```sh
node --experimental-vm-modules --test tests/login.test.mjs tests/fixture.test.mjs tests/remembered-profile.test.mjs
```

实际**139 tests / 137 pass / 2 fail / exit1**，**4131.370833ms**；同批syntax检查exit0。这是历史失败，不改写为当时全绿。22项remembered cases均通过，两个失败正是old like completion返回语义与cached isLiked注销后的stale合同。

局部修复后fast唯一聚焦命令：

```sh
node --experimental-vm-modules --test --test-name-pattern='liked cache owner:|remembered profile' tests/login.test.mjs tests/remembered-profile.test.mjs
```

实际**26 tests / 26 pass / 0 fail / exit0**，**940.333042ms**，shell **1.14s**；四项liked owner与22项remembered通过。没有重跑139集合，没有改弱expected；不是新的完整139项全绿或真实账号证明。

## 6. native合成：呈现/预选、timeout限制与已完成取消

仅使用`window_gui_test.go`的fake PickerActions和临时fake Profile/avatar；没有实际Profile.Import、浏览器启动、Cookie/Keychain读取、SystemDiscoveryConfig或OS授权操作。CUA已存在Accessibility/Screen Recording许可；本次只是status读取，不请求/确认新权限。主题使用默认正常状态，仅560×400逻辑尺寸，不重做浅深/窄Grid审查。

### 启动与输入适配

第一次被优先级调整打断的启动服务被主动停止，exit1，不计proof。随后通过管道向`go test`输入protocol2的尝试实际返回invalidRequest/exit1，没有ready窗口，不计proof。

Go test调用端stdin未进入这个TestMain入口，因此仅在`_test.go`的GUI分支增加`BROWSER_SESSION_GUI_REQUEST`输入adapter，仍调用真实ReadRequest严格解析。此变量不在production被读取，未添加协议alias或生产testenv。

实际native命令，工作目录`helper`：

```sh
BROWSER_SESSION_GUI_FIXTURE=1 BROWSER_SESSION_GUI_REQUEST='{"protocol":2,"operation":"signIn","language":"zh-CN","browser":"chrome","profile":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}' /opt/homebrew/bin/go test -run '^$' -count=1 -v .
```

这是测试fixture入口，不是发布build或完整Go集合；Go reporter的包摘要不算helper的第二个协议结果。

### 呈现与预选实例：`remembered-native-proof-02`

ready marker的synthetic PID **36458**，WindowServer ID **58062**。仅按该PID/window读取，得到1120×800 PNG（560×400逻辑尺寸，2倍scale）：

`/private/tmp/remembered-profile-native-36458.png`

实际截图可见“导入并记住配置，今后自动读取；缓存邮箱不是 YouTube Music 身份。”、第二个`two/default` card蓝框/选中radio、“导入并记住”按钮；AXRadio该card value=1。主控已读取图片确认呈现与预选。

该实例的后续取消动作没有执行：CUA返回window_not_found，不能当成功。已结束服务实际输出：

```text
rememberedNativeDone imports=0 opens=0
{"protocol":2,"status":"error","code":"timeout","message":"本次登录请求已超时。"}
FAIL ... 240.577s
```

服务exit1，up约4m2s。它证明实际呈现、预选与零implicit action，以及真实timeout结束；**不证明该实例原生取消成功**，不改写成cancelled，也不是用户账号/产品Cookie故障证据。

### 已完成即时取消实例：`remembered-native-cancel-proof`

在停止进一步GUI指令到达前，这个同尺寸/同主题的即时取消补证已经启动并完成；之后没有再启动GUI或重复视觉状态检查。

synthetic PID **42362**、window **58140**；在同一调用中枚举该PID的唯一窗口、仅query“取消”获得fresh token **s000001b8:10**，以background run_steps执行一次AXPress。工具报告**1/1 steps ok**；其后observation窗口已不存在，符合关闭结果，不重点击。

已结束服务的实际结果：

```text
rememberedNativeDone imports=0 opens=0
{"protocol":2,"status":"cancelled"}
ok ... 31.857s
```

服务exit0，up **33.2s**。测试子程序只输出一个protocol2 cancelled，未输出Cookie。该独立实例补足实际native取消及零implicit Import/Open；它不覆盖真实凭据读取、真实浏览器/账号或发布helper已登录场景。

两个native实例stderr都出现非凭据的IMK mach-port诊断；不把它当认证错误。所有启动服务已停止/退出；没有手工生成的临时exe。临时fake目录由fixture defer RemoveAll收尾，未额外扫文件系统；保留上述PNG供主控读证据。

## 7. 包与源稳定交接

打包由fast独占执行，本worker没有再build/check/hash。主控提供的实际报告与[release-evidence.md](release-evidence.md)第12节：0.1.4 zip **6340956 bytes**，SHA256：

```text
879416b1a7a37d888d1b40dee912eb579ba436e494e2d70a59a0216d61cda21f
```

build exit0、**6.60s**，verified-adhoc、未notarized；4个生产probe返回protocol2 error+exit1，并完成hash roundtrip。该报告不是用户真实导入或系统Keychain授权证明。

最终JS源`index.js#B50C`；helper production协议/分派/授权文案已完成且Go61race绿。README与PLAN当前正文已更新，包括基线webSignIn与当前host.spawn/helper区别、一次迁移不授auto、manual isolation、同源/handle保护、401保留、signOut撤权及异常补偿限制。只新增本证据，没有批改旧历史文档。

没有提交/push、宿主/邻居/global配置/GEB改动，没有扩大whitelist/签名方案或修改依赖；没有真实Cookie/browser metadata/storage/Keychain/账号、浏览器用户操作或权限确认。证据等级是**真实公共seam上的合成测试与合成native surface**，不是用户实站。用户的旧现象仍是groundtruth，不据此宣称真实会话一定已恢复。

## 8. 主控最终核对

主控已读取上一实例截图，接受实际授权文字、记住来源预选及正常尺寸呈现；也已读取`proc://remembered-native-cancel-proof`并接受最终原生取消证据：唯一protocol2 cancelled、imports=0、opens=0、exit0、31.857s。此前proof-02的240.577s timeout仅作为前次历史，不改写、不计取消成功；最终取消已验证，不标记为未验证。

0.1.4包已由fast完成并由主控核对。至此新证据文档成稿，源码稳定；没有再次check、GUI启动或修改production。真实用户Cookie/Keychain/账号导入仍未验证，不能将合成与打包证据扩大成用户实站恢复证明。
