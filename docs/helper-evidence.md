# helper 获准模块实施证据

日期：2026-11-23。此前各阶段记录保留作历史；当前主控已明确把插件内最小安全适配纳入原PLAN范围，允许保留sweetcookie v0.1.0基线的本地replace。该决定不是用户授权本代理读取真实Cookie/Keychain或操作账号。当前生产入口和真实受限读取已接通，插件/宿主源码、JS测试、scripts、README、manifest、locales仍未由本worker修改；不加GEB、不提交/push。

## 1. 实际文件和可调用接口

独立 module：`github.com/chinnsenn/mygo-music-youtube-music/helper`，Go ≥1.27.3；固定 `github.com/egoist/mygo v0.9.0`、`github.com/steipete/sweetcookie v0.1.0`，直接使用已有 `gopkg.in/ini.v1 v1.67.3` 解析 Firefox 元数据。MyGo JSON身份为 `com.chinnsenn.ytm-go.browser-session`，name/slug `browser-session`，版本0.1.2；Linux纯原生、不开WebView。go.sum由独立Go模块下载/测试生成，没有父目录replace或宿主内部包依赖。

本阶段修改/新增：

- `helper/go.mod`、`helper/go.sum`、`helper/mygo.json`。
- `helper/protocol.go`、`helper/protocol_test.go`、`helper/protocol_types_test.go`。
- `helper/browser.go`、`helper/browser_paths.go`、`helper/browser_test.go`。
- `helper/launch.go`、`helper/launch_test.go`。
- `helper/window.go`、`helper/window_test.go`、`helper/window_gui_test.go`。
- 本文件 `docs/helper-evidence.md`。

| 模块接口 | 已实现行为 | 不代表什么 |
| --- | --- | --- |
| `ReadRequest(ctx, io.ReadCloser)` | 4096字节上限，5秒首输入期限受父期限约束；UTF-8、单行、结尾LF、合法EOF；拒绝重复/未知字段、第二对象、quoted protocol和不支持版本；安全错误不回显输入 | 不包含main/host.spawn调用 |
| `NewSession(parent, started)`、`Session.Context/Finish/Close` | 从传入入口时间起240秒期限；终态写入互斥；成功/取消退出0、完整错误退出1；一条JSON+LF；64KiB结果、32KiB Cookie、64位小写hex Profile；并发完成只输出一次；迟到成功被拒绝 | 不读取或验证账号；Success仅为协议构造函数，不是Cookie读取实现 |
| `SystemDiscoveryConfig`、`BrowserCandidates`、`DiscoverBrowsers/DiscoverProfiles` | 九浏览器已知平台root映射；安装可执行文件/元数据校验；只读Local State/profiles.ini，Cookie仅Stat；Chromium Network/Cookies优先、补cache遗漏；Firefox相对路径限制与绝对Profile、同名隔离；Opera root级存储；Safari精确旧式文件候选；稳定身份规范化路径别名、Windows大小写 | 不打开Cookie DB、不解密、不读取Keychain；有存储候选不证明权限/账号/真实平台读取支持 |
| `PlanLaunch/LaunchProfile` | 只有显式已验证能力才生成精确exe+args；固定music.youtube.com URL；默认所有发现项关闭指定Profile启动并给原因；Arc/Opera/Safari仍拒绝自动启动；缺失来源不换账号；不使用shell，不继承协议管道，不随helper取消杀浏览器 | 本阶段没有启动用户浏览器；开启某浏览器能力仍需平台真实证据 |
| `NewPicker`、`Picker.View/Open/Results/WaitForWork` | ID值与展示label分开；浏览器切换清空旧Profile；只有明确导入点击才调用提供的Import动作；busy禁止重复请求；取消、超时终态唯一；迟到完成丢弃；后台通过消息/Window.Update在主线程回写；关闭窗口清理退出监听 | 没有默认nil/no-op读取器；构造时必须显式提供Open/Import函数；真正读取接入前没有发布运行入口 |

`Picker.Open()`必须从`mygo.App.WhenReady`调用；App.Run留给未来入口且只能main goroutine调用。包不启动第二个helper、不注册常驻单实例/服务、不设置宿主身份。`window_gui_test.go`的TestMain只在明确`BROWSER_SESSION_GUI_FIXTURE=1`时启动合成UI，测试文件不会进入生产Go构建。

## 2. 红测试与修复记录

测试seam由任务书确定：协议、元数据发现、启动能力、MyGo真实view。先写对应测试，再实现；各模块第一次运行均编译失败，证明尚缺对应公开接口，而不是先运行实现后伪造红记录。

| 实际命令（cwd为helper） | 结果 |
| --- | --- |
| `GOTOOLCHAIN=go1.27.4 go mod download` 后 `go test -mod=mod ./... -run '^TestProtocol'` | exit1，undefined ReadRequest/ProtocolError/Success/NewSession/Cancelled/ErrFinished |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^TestBrowser'` | exit1，undefined Installation/DiscoverProfiles/DiscoveryConfig/DiscoverBrowsers |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^TestLaunch'` | exit1，undefined PlanLaunch/LaunchProfile |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^TestWindow'` | exit1，undefined Picker/NewPicker/PickerActions |
| 首次 `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -timeout 45s` | exit1，4项实际行为失败：元数据Profile路径、Opera root路径、精确launch参数、路径别名launch拒绝 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^TestProtocolRejectsQuotedVersion$'` | exit1，`quoted version accepted instead of integer`；json.Number.Decode接受字符串，需要Token类型检查 |

实际行为修复：ID对底层路径规范化，但返回/启动参数保持用户选定的绝对路径；within同时解析root/path，避免macOS /var→/private/var别名产生误拒绝；launch检查存储仍属于选定Profile；版本只接受json.Number Token，不接受`"1"`字符串。未删除或放宽原失败断言，没有对其他项目测试做改动。

## 3. 已完成聚焦验证

所有命令均在helper独立module执行，没有运行宿主或JS套件。

| 实际命令 | 观察结果 |
| --- | --- |
| `gofmt -w protocol*.go browser*.go launch*.go window*.go` | 仅格式化本阶段白名单Go文件 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -timeout 45s`（修复后） | exit0，工具报告17项通过，2.29秒 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly -race ./... -timeout 60s` | exit0，工具报告17项通过，无race报告，16.35秒 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^TestWindow' -count=100 -timeout 60s` | exit0，4项视图行为各100次，共400项通过，2.89秒 |
| `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go test -mod=readonly -c -o /tmp/browser-session-fixture.EnbrEJ/browser-session-fixture .` | exit0，构建本包测试进程；不是main/产品包构建 |

测试中的元数据DB内容是`not a database`等合成文本，只作为Stat候选；启动fixture用当前测试进程及参数数组，含空格、日文、分号、`$(…)`，子进程输出原参数，未经过shell解释。没有打开真实Cookie DB、读取实际Keychain、确认权限、操作浏览器/登录。

MyGo tester证明：同名Profile选中正确ID；枚举不导入；未验证打开按钮禁用；点击导入才调用动作；busy禁重复；取消后迟到成功不再产生结果；Select popup的Esc不取消整个窗口；原始错误字符串含合成secret也不进入视图；过期请求不读。

## 4. 真实合成窗口 proof

只运行TestMain的显式合成模式：

```sh
printf '{"protocol":1,"operation":"signIn","language":"en"}\n' |
  BROWSER_SESSION_GUI_FIXTURE=1 /tmp/browser-session-fixture.EnbrEJ/browser-session-fixture
```

第一次调查：实际窗口已由cua-driver发现并截图，pid2961/window197614，560×440；可见Browser/Profile、禁用Open/Import、Cancel。工具调用期间调查shell120秒期限结束，随后窗口ID失效；这是调查超时，不算Profile选择/导入成功，不把AXPress回执算完成。

第二次已知窗口：pid5529/window197634。cua-driver对这个明确合成窗口执行`run_steps`，目标`role:button,name:Cancel`，返回AXPress成功。随后真实测试进程完成：

```text
GUI_EXIT=0
{"protocol":1,"status":"cancelled"}
```

这是原生窗口取消→真实stdout→进程退出的证据；不声称完成真实GUI导入或浏览器登录。macOS另在stderr输出IMKCFRunLoopWakeUpReliable mach port诊断，未混入stdout，内容不含Cookie。生产入口仍需对所有诊断产生端实施安全策略；本阶段未冒称已集成stderr控制。

随后已执行：

```sh
rm -f "$GUI_BINARY" "$GUI_TMP/result.json"
rmdir "$GUI_TMP"
```

只删除本阶段自己生成的临时测试二进制及合成结果；没有创建/遗留临时main.go。GUI进程按实际exit0收尾，未安装/升级应用或确认系统权限。

## 5. 当前阻塞和不可交付部分

历史阻塞已由主控范围决定解除：允许helper内v0.1.0最小安全适配，不新增权限；不代表用户批准实站/真实凭据读取。当前入口、读取和本地库适配进展见第8节；完整插件切换/发布包由主控后续集成，不由本worker越界实施。

平台边界：九种浏览器root和来源模型已实现；没有真实平台指定Profile启动证据，发现结果一律CanLaunchSelectedProfile=false并给原因，现存来源仍可被显式选择供后续读取。Windows Arc包root已有映射，但自动解析Windows包的真实exe入口尚无证据；`DiscoveryConfig.Executables`可接收明确已解析安装exe，SystemDiscoveryConfig不会猜或启动包入口。Windows/Linux、Arc/Opera现代布局、Safari命名Profile均未实机验证。Safari只列精确旧式存储，不把其Default标签冒充现代Personal Profile身份。不存在自动默认浏览器兜底。

## 6. 最小vendor安全补丁可行性（未实施）

固定基线：sweetcookie v0.1.0 commit `13aa486754edf46a3985a5918023f1eba2fecec4`。需要修改的是已定位读取/过滤/错误模块，不是换库或重写密码学：

1. `get.go`、`chromium_read.go`、`firefox.go`、`safari_darwin.go`：将名称/URL/有效期/默认容器与partition判断移到解密/值读取之前，保留host-only属性和原始元数据；单一精确来源，不允许短名多root合并。Safari二进制格式仍需遍历记录索引，不应把所有value取出后才过滤。
2. `chromium_decryptor_*.go`、`chromium_crypto.go`、Result/错误路径：拒绝unknown encrypted prefix当明文、拒绝v20，目标行无法解密应返回结构化安全错误，不能silent-drop或仅warn后成功；保留底层算法，不注入/提权/改浏览器保护。父ctx传到权限工具，生产禁止环境测试escape hatch。
3. `chromium_sqlite.go`、Firefox相同调用链：移除`chromiumOpenSnapshotReadOnly`完整DB+WAL+SHM磁盘复制。可选择对源做显式只读SQLite事务，查询仅目标行到内存；或用modernc SQLite的online backup到`:memory:`，再查询内存连接。后者有公开源码依据：`modernc.org/sqlite v1.58.0/conn.go:NewBackup`，`Backup.Commit`，`func_test.go:865–910`已有`NewBackup(":memory:")`后保留内存连接的测试示例。无必要把内存副本Serialize再写文件。

**能否消除完整DB磁盘快照：可以，但必须替换库当前snapshot/open调用链，而不是只在helper前面套一层backup。** 直接只读事务甚至无需完整DB副本；memory backup保留完整内容于内存，不产生全站磁盘导出。仍需有大小/期限、正常/取消清理和WAL合成行为证据，本阶段没有实施或验证该改动。

**能否同时保证WAL只读：不能仅凭`mode=ro`或内存backup宣称已经解决。** SQLite只读WAL需要符合既有wal/shm条件；source连接可能涉及wal-index共享状态，不能从「主DB只读」推导「原DB/WAL/SHM文件所有字节均不变」。必须明确不创建/写源sidecar、不checkpoint、不删除锁；需要创建/恢复shm或源文件条件不满足时fail closed。不能对仍在变化的真实浏览器库加`immutable=1`假装静态，不能丢WAL只读主DB取得陈旧凭据。若使用受限只读事务/内存backup仍无法证明sidecar无写入，则严格条件下拒绝该来源，而不是静默绕过。

这一部分只给可行性与验收要求，不批准vendor、不给未经测试的VFS/加密替代代码、不扩大到另一个helper常驻进程。官方依据：SQLite [WAL只读数据库](https://www.sqlite.org/wal.html#readonly)、[Online Backup API](https://www.sqlite.org/backup.html)；sweetcookie读取/保护符号与版本见helper-contract §3和§9。

## 7. 本轮聚焦契约修正

仅修改：`helper/browser.go`、新增`helper/browser_alias_test.go`；`helper/window.go`、新增`helper/window_note_test.go`；`helper/launch.go`、`helper/launch_test.go`、新增`helper/launch_survival_test.go`、`helper/window_gui_test.go`的test-only生命周期dispatch；以及本证据文件。没有新增生产入口、Cookie读取、vendor、重试、兼容或任意进程能力；没有重跑GUI、JS或完整套件。

### 修正内容

1. **Firefox原选择路径**：第2节旧证据对Firefox的路径保持描述不完整。此前`firefoxProfiles`在relative路径通过`within`后，用`EvalSymlinks`结果替换返回路径。现在仅用它确认路径有效，仍保留ini解析出的绝对路径；`identityPath`继续规范化ID。合成relative别名回归同时断言ProfileDir、StorePath、Firefox启动argv保留chosen alias，且别名/实际路径ID相同；没有放宽原断言。
2. **UI错误区分**：`Browser.Note`现为安全内部code `metadataUnreadable`/`noProfiles`；所选浏览器没有Profile时，真实`Picker.View`按code显示英文/中文安全说明，不把损坏/不可读元数据说成没有Profile。测试用损坏的合成profiles.ini与确实没有存储的合成配置，通过MyGo tester检查可见文字和禁用导入，不检查源码字符串，不显示原始元数据/路径。
3. **浏览器输出隔离**：核对本次实际使用Go1.27.4源码`src/os/exec/exec.go:576–617`，`Cmd.writerDescriptor`对非`*os.File` writer创建`os.Pipe`并派生父进程copy goroutine；`io.Discard`因此不满足浏览器独立输出句柄要求。改用`os.OpenFile(os.DevNull, os.O_RDWR, 0)`文件直接连接stdin/stdout/stderr，Start后关闭helper持有的副本；浏览器保有自己的OS句柄，不依赖helper的copy goroutine。未启动用户浏览器。
4. 原`TestLaunchStartsDetachedFromHelperInput`改名`TestLaunchRejectsMissingExecutable`，保留缺exe消费者失败断言，删除与业务无关的`time.Since<1s`断言。真正生命周期证明由明确test-only的helper→browser测试进程完成，不用耗时阈值冒充detach。

### 红、失败及修复后结果

以下均在helper目录，使用独立module；没有重跑原失败来确认。

| 实际命令 | 真实结果 |
| --- | --- |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^(TestBrowserFirefoxPreservesSelectedAlias\|TestWindowDistinguishesUnreadableMetadataFromNoProfiles)$' -timeout 30s` | 修复前exit1；工具报告2 pass/4 fail（含父测试计数）。Firefox返回/private/.../real替代chosen alias；英文和中文metadataUnreadable均显示错空状态；真正noProfiles两项通过。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^TestLaunchBrowserSurvivesHelperExit$' -timeout 30s` | 输出句柄修复前exit1：`browser retains helper-owned output pipes after helper exit`。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^(TestBrowserFirefox\|TestWindow\|TestLaunch)' -timeout 40s` | 产品修复后仍exit1，实际14 pass/1 fail/1 skip；失败是生命周期fixture读取到空的survived内容：`browser did not survive: "" <nil>`。不能用后续race通过替代此失败。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly -race ./... -run '^(TestBrowserFirefox\|TestWindow\|TestLaunch)' -timeout 40s` | 本轮唯一race执行exit0，工具报告15 pass，5.91秒。执行时fixture标记仍未作原子发布，不声称它证明上一行没有失败。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^TestLaunchBrowserSurvivesHelperExit$' -timeout 30s` | 修正fixture发布后exit0，1 pass，1.99秒；只复跑该受影响回归，不扩大套件或重跑已通过GUI/race。 |

**14 pass/1 fail的确定性根因**：`os.WriteFile`创建survived文件后到写完之间，另一进程看到路径存在便读取，可能得到空内容。修改test-only ready/survived/stopped标记为写`.part`后`os.Rename`原子发布；最终断言仍要求准确的`stdout and stderr written after helper exit`，未放宽。该修改不影响生产launch代码。

最终生命周期回归先等待真实helper进程exit0，再开放browser写入gate；browser在helper退出后成功写stdout与stderr并发布survived，随后等待显式stop。测试用就绪记录中的自身fixture PID清理自己的进程，t.TempDir清理测试文件；不搜索或终止任何用户浏览器。两种测试角色只由`helper/*test.go`的显式环境dispatch进入，不属于发布runtime，不启动GUI。

Go符号查询实际尝试了`lsp references browser.go:46 Note`及`definition launch.go:48 Stdout`。相对路径查询未定位module；改绝对路径后确认`gopls not found on PATH`，因此未安装工具，也不声称有LSP诊断通过。以上源码核对和聚焦Go测试是实际证据。

以上是第7节修正时的历史状态。主控此后明确允许原PLAN内的本地库安全适配；新的入口/读取/进程证据见第8节，不倒推为用户曾授权真实浏览器凭据读取。

## 8. 真实读取与 Go 子进程协议里程碑

**插件切换所需的Go进程协议门槛已实际通过。** 运行生产`runRequest`、真实`Picker.View`、`ImportSession`和本地sweetcookie读取链；测试-only分支只提供合成Firefox来源与点击驱动，成功不能绕过DB或直接返回模拟Cookie。

| 实际命令（cwd helper） | 观察结果 |
| --- | --- |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^(TestCookieRestrictedFirefoxRead\|TestCookieFailuresStayStructured)$' -timeout 30s` | 实施前exit1，缺少ImportSession接口；没有访问真实来源。 |
| 本地sweetcookie：`GOTOOLCHAIN=go1.27.4 go test -mod=mod . -run '^TestEncryptedUnknownPrefixCannotBecomePlaintext$'` | 补丁前exit1：unknown encrypted prefix accepted as plaintext；保留AES算法并删除该伪明文分支。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=mod ./... -run '^(TestCookie.*\|TestWindowImportsRealSyntheticFirefoxStore)$' -timeout 35s` | exit0，4项通过；包括外部活跃SQLite writer的WAL最新Cookie读取、原DB/WAL/SHM内容hash不变、缺SHM拒绝且不创建文件；以及真实view点击触发真实合成DB读取。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^(TestHelperProcess.*\|TestCookie.*\|TestWindowImportsRealSyntheticFirefoxStore)$' -timeout 40s` | exit0，12项通过，3.42秒；真实Go子进程覆盖读取成功/用户取消/坏DB安全错误/坏stdin/截止/异常退出/kill。 |
| `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -mod=readonly -o <本次临时目录>/browser-session ./cmd/browser-session` | exit0；真实生产入口可构建，临时二进制已删除。 |
| 向生产二进制stdin写`{"protocol":2,"operation":"signIn","language":"en"}\n`后EOF | 恰好一条`protocol:1,status:error,code:unsupportedProtocol` JSON，exit1；不初始化浏览器读取。 |

真实子进程success通过合成Firefox表读取`SID=synthetic-sid; SAPISID=synthetic-sapisid`；cancelled仅一条取消结果/exit0；坏DB为databaseUnreadable/exit1；坏输入为invalidRequest/exit1；deadline为timeout/exit1。异常退出没有JSON，kill不伪装cancelled。测试deadline通过test-only入口传入时间起点覆盖240秒总期限逻辑，不更改生产RequestTimeout，也不新增stdin网站/路径参数。

读取方式：`helper/third_party/sweetcookie/sqlite_readonly.go`包装modernc v1.58.0原生VFS的xOpen/xDelete：主DB和WAL强制O_RDONLY、禁止创建/删除；`readonly_shm=1`令原生SHM映射只读。保留SQLite事务/锁/WAL解析，不复制整DB、不写临时全站文件、不使用immutable=1或checkpoint。必要sidecar缺失或恢复不可保证直接databaseUnreadable。WAL合成writer在另一进程保持DMS锁，避免同进程现存可写SHM映射造成假只读证明。

配置固定`helper/mygo.json.main="./cmd/browser-session"`，name/slug/browser-session、identifier/com.chinnsenn.ytm-go.browser-session、version/0.1.2不变。第8节进程门槛已通过；最终安全收尾、Chrome实机proof与源码稳定状态见第9节。公开MyGo CLI可直接构建此入口，无需手写bundle或修改宿主。

## 9. 安全收尾与源码稳定（2026-11-24）

**helper源码已稳定，可以发出darwin/arm64 release build。** 没有更多源码实施待本worker推进；未改插件/宿主、scripts、全局配置、账号或用户浏览器数据。第8节12项真实Go进程proof没有重复运行。没有读取真实Cookie DB/Keychain、登录或批准权限。

### 已观察失败与修正

1. `TestCookieKnownFirefoxSchemaRequiresPartitionMetadata`先失败（缺partition元数据仍被接受）；已知Firefox schema缺该列现在databaseUnreadable。`TestCookieOnePartyOnlyCannotBecomeSuccessfulSession`先失败（1P-only返回ok）；成功签名材料现在仅接受原插件的3PAPISID/SAPISID，白名单不删1P成员，也不新增hashscheme。
2. Safari/Secret Service新边界回归实施前因缺`linuxSafeStoragePassword`/`safariReadRecord`失败；实现后验证metadata先筛选、128字节按offset-bound section读取、排除Cookie不访问value、丢失来源不假报拒绝权限。缺工具为固定keyringUnavailable，未知工具退出为cookieUnavailable；明确权限证据才permissionDenied。
3. Linux lookup合成回归实际出现4个子项失败，argv正确但返回了带换行secret；已恢复原v0.1.0的TrimSpace返回语义，不解析或输出密码/原stderr。原go-keyring字段为service+username；Chrome/Chromium原生application字段与KWallet folder/key/networkWallet依据一手来源，详见PATCHES.md；未读真实keyring，不用空keyfallback。
4. `TestWindowDistinguishesSameNamesAndSameBasenames`先失败（browser roots显示同basename）；选项现显示完整原Root/ProfileDir路径，UI本机允许、结果/日志不输出路径；以实际view选择不同父目录的同名同basename Profile，正确ID送给Import，文本限宽换行。之后旧UI测试的全路径禁令产生4个子项失败，与新契约冲突；仅移除UI路径禁令，保留原始secret/metadata泄漏断言和错误区分。
5. 库race实际14 pass/1 fail：AES合成secret-tool子进程的race退出等待撞上工具期限，产生context deadline exceeded。只给该测试子进程设置GORACE=atexit_sleep_ms=0，不修改生产期限、不禁用父测试race、不放宽密码学断言；仅复跑失败路径，通过。

### 最后实际命令/结果

以下cwd均为helper，库命令cwd为helper/third_party/sweetcookie。

| 命令/场景 | 结果 |
| --- | --- |
| `go test -mod=readonly ./... -run '^(TestCookieKnownFirefoxSchemaRequiresPartitionMetadata\|TestCookieOnePartyOnlyCannotBecomeSuccessfulSession)$' -timeout 30s`（GOTOOLCHAIN=go1.27.4） | 修复前exit1，2项实际失败；后来包含在读取聚焦proof中通过。 |
| 库：`go test -mod=readonly . -run '^(TestEncrypted.*\|TestChromium.*\|TestPermissionCommand.*\|TestSecretTool.*\|TestSafari.*\|TestLinuxSecretLookupUsesOriginalAndNativeSchema)$' -timeout 40s`（GOTOOLCHAIN=go1.27.4） | 最后normal exit0，15项通过。覆盖原AES算法/host hash/未知prefix与v20拒绝、权限命令取消收尾、缺工具/未知退出、Safari读取范围、Linux精确argv。 |
| 同一库聚焦pattern加`-race` | 初次14 pass/1 fail（AES测试子进程退出等待）；其余14项通过，无race数据竞争报告。 |
| 库：`GOTOOLCHAIN=go1.27.4 go test -mod=readonly -race . -run '^TestChromiumCipherAndHostHashBinding$' -timeout 35s` | 测试子进程退出等待修正后exit0，1项通过，3.19秒；未重复其他14项。 |
| `go test -mod=readonly ./... -run '^(TestCookie.*\|TestBrowserArc.*\|TestBrowserKnownMacExecutableOffersSelectedProfileLaunch\|TestWindowDistinguishesSameNamesAndSameBasenames\|TestWindowImportsRealSyntheticFirefoxStore\|TestWindowDistinguishesUnreadableMetadataFromNoProfiles)$' -timeout 40s`（GOTOOLCHAIN=go1.27.4） | 12 pass/5 fail，失败仅旧UI全路径禁令（4个子项与父测试）；其它读取/标签/Arc/启动传播通过。 |
| 同一helper聚焦pattern加`-race` | 同样12 pass/5 fail，仅旧UI契约断言；其它项通过，无数据竞争报告。 |
| `GOTOOLCHAIN=go1.27.4 go test -mod=readonly ./... -run '^TestWindowDistinguishesUnreadableMetadataFromNoProfiles$' -timeout 35s`及同pattern加`-race` | 新UI契约修正后均exit0，5项通过；只复跑受影响路径，6.28秒。 |
| `GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -mod=readonly -o <临时>/browser-session ./cmd/browser-session` | darwin/arm64 exit0；临时二进制清理。 |
| `GOOS=linux GOARCH=amd64 GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -mod=readonly ... ./cmd/browser-session` | exit0；仅构建，不代表Linux会话读取实机支持。 |
| Windows同类readonly构建 | 首次失败：MyGo v0.9.0的golang.org/x/net/publicsuffix缺go.sum；不是Windows源码行为失败。 |
| `GOOS=windows GOARCH=amd64 GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -mod=mod -o <临时>/browser-session.exe ./cmd/browser-session` | 补齐声明依赖的go.mod/go.sum后exit0（9.31秒）；仅Windows交叉编译，临时exe清理。未重跑已通过darwin/Linux构建。 |

### 只读保护的精确平台边界

- DB/WAL由本地原生VFS xOpen强制READONLY并移除CREATE/DELETEONCLOSE，xDelete拒绝；不用整库复制/磁盘导出/immutable=1/checkpoint。Unix SHM readonly_shm跳过O_RDWR|O_CREAT、用O_RDONLY|O_NOFOLLOW与PROT_READ；无DMS初始化条件返回READONLY_CANTINIT，不truncate。合成外部writer持有DMS时已读到WAL最新值且DB/WAL/SHM hash不变。production只使用只读源连接；不把同进程先存在的可写SHM连接混入证明。
- Windows虽有readonly_shm/GENERIC_READ/PAGE_READONLY分支，但_winHandleOpen仍使用OPEN_ALWAYS。源码不保证绝不创建，故Windows WAL预检和VFS的WAL打开都明确拒绝databaseUnreadable；保留无WAL来源与v20明确失败。root WAL也拒绝，避开Unix原生robustFchown潜在元数据修改。Windows/Linux没有读取实机证明，不用macOS合成WAL结果替代。
- Firefox单位来自Mozilla一手代码，不是fixture推断：COOKIES_SCHEMA_VERSION=17，升级case15执行expiry*=1000，case16仅新增updateTime，因此<=15秒、16/17毫秒，未来schema拒绝。对应URL/原代码符号见PATCHES.md。
- helper请求仍240秒，权限工具固定上限60秒并在取消后等待/关闭管道，不增加延期或重试；ctx错误优先于通用读取错误。强杀/崩溃时宿主不递归清理后代的边界仍存在，不宣称任意外部工具后代均已实机验证。

### Arc安装元数据：不是测试注入替代生产

Windows生产SystemDiscoveryConfig现在通过公开当前用户Win32 AppModel API查询固定`TheBrowserCompany.Arc_ttt1ap7aakyb4`家族：GetPackagesByPackageFamily→GetPackagePathByFullName→包AppxManifest.xml Application Executable。选择该公开API而非猜测未文档化HKCU repository键/字段。只读安装元数据、限制Executable在package root并Stat文件；不猜Arc.exe、不用User Data存在作为安装依据，不启动或安装包；不可读安装显示安全说明。纯manifest、Windows分隔符、missing exe与symlink越界回归通过；Windows实现只交叉编译，未实机运行，Arc指定Profile启动仍禁用。

一手来源：[GetPackagesByPackageFamily](https://learn.microsoft.com/en-us/windows/win32/api/appmodel/nf-appmodel-getpackagesbypackagefamily)、[GetPackagePathByFullName](https://learn.microsoft.com/en-us/windows/win32/api/appmodel/nf-appmodel-getpackagepathbyfullname)、[Appx Application Executable](https://learn.microsoft.com/en-us/uwp/schemas/appxpackage/uapmanifestschema/element-f-application)（package相对exe，长度/非法字符规则）。

### Chrome/darwin 一次实机指定Profile proof

仅用已有Chrome，未安装/升级。创建自己新目录`/tmp/helper-chrome-proof.QkhjNA`，两个目录Profile 1/Profile 2同显示名Synthetic Same，Local State last_used为Profile 1；空Cookies占位只创建不读取，未调用ImportSession。临时Go launcher实际调用PlanLaunch与LaunchProfile，argv为：

```text
/Applications/Google Chrome.app/Contents/MacOS/Google Chrome
--user-data-dir=/tmp/helper-chrome-proof.QkhjNA
--profile-directory=Profile 2
https://music.youtube.com/
```

launch exit0，独立Chrome pid29811。只在该pid的自己新窗口（window200603）导航chrome://version；cua浏览器endpoint需要额外grant，拒绝后没有批准/重试授权，改用该窗口的AX地址栏与只读AX观察。最终真实页面显示：

```text
Command Line: ... --user-data-dir=/tmp/helper-chrome-proof.QkhjNA --profile-directory=Profile 2 ... https://music.youtube.com/
Profile Path: /private/tmp/helper-chrome-proof.QkhjNA/Profile 2
```

截图保留`/private/tmp/helper-chrome-proof.QkhjNA.png`。核对该pid命令行仍匹配自己目录后只TERM该临时Chrome、等待退出、删除自己目录；未关闭/操作用户原有Chrome窗口，未读Cookie DB/Keychain、登录或批准权限。临时helper/cmd/launch-proof/main.go已删除，不成为长期实站测试或发布入口。

production仅由真实Google Chrome bundle的CFBundleExecutable/CFBundleIdentifier=com.google.Chrome发现传入Installation.LaunchVerified，再传给Profile.CanLaunchSelectedProfile。测试注入fake exe即使同名也默认false；显式verification传播与精确profile argv回归通过。其它浏览器/OS未实机验证，保持解释性禁用；Chrome匿名启动proof不是账号/曲库/播放或真实凭据导入验收。

### 本worker本阶段所有交付改动路径

```text
helper/go.mod
helper/go.sum
helper/mygo.json
helper/protocol.go
helper/browser.go
helper/browser_paths.go
helper/browser_unix.go
helper/browser_windows.go
helper/browser_arc.go
helper/browser_arc_test.go
helper/browser_launch_test.go
helper/window.go
helper/window_gui_test.go
helper/window_note_test.go
helper/window_reader_test.go
helper/window_labels_test.go
helper/cookies.go
helper/cookies_test.go
helper/cookies_wal_test.go
helper/cookies_edges_test.go
helper/cookies_schema_test.go
helper/cookies_signing_test.go
helper/runtime.go
helper/runtime_process_test.go
helper/cmd/browser-session/main.go
helper/third_party/sweetcookie/LICENSE
helper/third_party/sweetcookie/go.mod
helper/third_party/sweetcookie/go.sum
helper/third_party/sweetcookie/PATCHES.md
helper/third_party/sweetcookie/types.go
helper/third_party/sweetcookie/get.go
helper/third_party/sweetcookie/firefox.go
helper/third_party/sweetcookie/sqlite_readonly.go
helper/third_party/sweetcookie/chromium_crypto.go
helper/third_party/sweetcookie/chromium_vendor.go
helper/third_party/sweetcookie/chromium_read.go
helper/third_party/sweetcookie/chromium_decryptor_darwin.go
helper/third_party/sweetcookie/chromium_decryptor_linux.go
helper/third_party/sweetcookie/chromium_decryptor_windows.go
helper/third_party/sweetcookie/chromium_decryptor_other.go
helper/third_party/sweetcookie/exec.go
helper/third_party/sweetcookie/keyring_lookup_unix.go
helper/third_party/sweetcookie/safari_darwin.go
helper/third_party/sweetcookie/safari_other.go
helper/third_party/sweetcookie/chromium_safety_test.go
helper/third_party/sweetcookie/chromium_read_test.go
helper/third_party/sweetcookie/exec_test.go
helper/third_party/sweetcookie/exec_errors_test.go
helper/third_party/sweetcookie/keyring_lookup_test.go
helper/third_party/sweetcookie/safari_bounds_test.go
helper/third_party/sweetcookie/safari_error_test.go
docs/helper-contract.md
docs/helper-evidence.md
```

入口/配置可由主控打包：`cd helper && GOTOOLCHAIN=go1.27.4 go tool mygo build -platform darwin/arm64 -skip-dmg`；其它target沿公开CLI -platform参数。macOS最终bundle必须无symlink、最终布局后签名且签后不改。Windows/Linux/现代Safari命名Profile、真实用户账号/权限、未修改上游宿主安装与播放验收明确未验证，留给获准的集成验收；不继续扩展研究或声称已完成实站验收。
