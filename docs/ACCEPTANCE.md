# 多浏览器 Profile 登录：验收状态与人工流程

## 1. 当前结论与证据层级

**代码、离线行为、固定引擎和合成进程证明，不等于未修改上游 App 中的真实账号验收。** 已有证据允许进入人工验收，但尚不能宣称真实 Cookie 导入、Passkey 登录、账号显示、曲库或播放全流程已通过。

第1–7节为既有证明及正式helper窗口取消观察，第8节为当时官方发布身份/隔离前置；用户随后仅解除原生preferences限制并批准第9节真实原版App目录加载、未授权拒绝和正常退出。真实Cookie/账号/授权边界未解除，不把这项最小App验收扩成账号全流程。

| 记录 | 本文件采用的事实 | 不能替代的验收 |
| --- | --- | --- |
| [helper-evidence.md](helper-evidence.md) §3、§8–9 | MyGo tester；真实 Go 子进程读取合成 Firefox SQLite；成功/取消/错误/异常/截止/kill；Chromium 密码学与过滤、Safari 记录读取范围；必要 race；独立入口构建；Chrome 临时 Profile 实机启动 | 真实浏览器凭据/Keychain、真实账号接口、完整插件包安装与播放 |
| [helper-contract.md](helper-contract.md) §3–4 | 固定站点/十二名称、唯一来源、平台映射、安装元数据、只读限制、各浏览器启动能力 | 某浏览器在某台机器上实际可读、现代 Safari 命名 Profile 支持 |
| [host-contract.md](host-contract.md) §1–3、§5–6、§8–9 | 官方 v0.1.8 固定源码的既有接口/权限路径/生命周期/安装边界；本机 App 身份与工作范围记录 | 官方发布 App 的安装、启动、权限、停用/退出实测 |
| [plugin-test-evidence.md](plugin-test-evidence.md) §9、§11–14 | 当时的 Node 89/89 消费者结果及后续聚焦修正；独立 moejs alpha.11 实际执行；候选验证、账号/喜欢缓存 owner、迟到结果拒绝 | 真实 host、真实浏览器 Cookie、实站账号或真实点赞 |
| [release-evidence.md](release-evidence.md) §6–7 | 正式darwin/arm64完整zip已生成，完整app/adhoc签名/bad-request/归档往返已记录，最终JS合同104/104 | 不等于Developer ID/公证、原版App安装或真实登录 |

这些文档含有分阶段历史。读取当前结论时以其后续实施/修正节为准，不把前置红阶段当最终状态，也不把历史失败删掉或用另一个检查的 pass 替代。

### 宿主身份必须单独成立

- 官方 **MyGo Music v0.1.8 / commit `2e269a9bbcb017be036e42dd2e506c1bd1391247`** 的源码证明 `host.spawn`、具体相对 process 路径等所需能力，因此接口层面可保持 `minAppVersion: 0.1.8`。这不是该原版 App 已运行验收的证据。
- 独立 **`github.com/MoeForge/moejs v0.1.0-alpha.11` / commit `ffea31020abbb2e64bc41ac82f06bffc8560075a`** proof 实际执行了插件出口，但 host/fetch 为合成桥、helper 为真实 fixture 进程，不是启动官方 App。参见 plugin-test-evidence §13。
- 已检查的 **`/Applications/MyGo Music.app` 为 dirty 0.1.26、adhoc、本地构建身份**，与已知邻居 build 主程序一致，**不得拿它冒充未修改上游发布版验收**。本文件不重新核验其身份或推断另有原版 App。

## 2. 九种浏览器 × 三平台覆盖

### 阅读规则

- **映射/合成元数据**：已有实现或 fixture 解析证明；不表示该平台已经找到真实安装或真实 Profile。
- **本机应用元数据**：仅既有应用目录/Info.plist 观察，不是读取 Cookie 或账号。
- **合成读**：在既有 macOS 测试环境读合成 SQLite/加密数据或 Safari 记录；不能转写为 Windows/Linux 本机读取通过。
- **实机指定 Profile 启动**：真实浏览器、自己新建的匿名临时 Profile；不是用户原 Profile 登录或账号导入。
- **真实 Cookie/账号读取**：九种浏览器、三个平台均未验收。本代理没有执行这类操作。

| 浏览器 | macOS 元数据覆盖 | Windows 元数据覆盖 | Linux 元数据覆盖 | 合成读取证明（既有 macOS 环境） | 实机指定 Profile 启动：mac / Windows / Linux | 真实 Cookie与账号：mac / Windows / Linux |
| --- | --- | --- | --- | --- | --- | --- |
| Chrome | 已发现 **157.0.8103.80** 应用元数据；Profile/Local State 解析有合成测试 | 目录映射/代码构建；未实机发现或枚举 | 目录映射/代码构建；未实机发现或枚举 | Chromium 格式的 SQL 前置过滤、AES/host hash、未知前缀/v20、错误边界；权限工具为合成进程 | **mac 已通过临时 Profile 2**；其余未验证，禁用 | 全部未验证 |
| Chromium | 已查候选位置未发现应用；有目录映射 | 有目录映射，未实机验证 | 有目录映射，未实机验证 | 共用 Chromium 格式/算法有合成证明；没有 Chromium 应用真实 DB 证明 | 全部未验证，禁用 | 全部未验证 |
| Edge | 已查候选位置未发现应用；有目录映射 | 有目录映射，未实机验证 | 有目录映射，未实机验证 | 仅共享 Chromium 读取器边界；未独立验证 Edge 实际存储/密钥定位 | 全部未验证，禁用 | 全部未验证 |
| Brave | 已查候选位置未发现应用；有同名来源隔离等合成元数据 | 有目录映射，未实机验证 | 有目录映射；Linux lookup 参数有合成 argv 证明，非真实 keyring | 仅共享 Chromium 读取器边界；未读取 Brave 实际存储 | 全部未验证，禁用 | 全部未验证 |
| Arc | 已查候选位置未发现应用；有目录映射 | 生产 AppModel 当前用户包发现已实现；AppxManifest/exe 越界与缺失有合成测试；Windows API仅交叉编译 | **不支持，不显示 Linux Arc 选项** | 仅共享 Chromium 读取器边界；不是 Arc 实际应用读取证明 | mac/Windows 未验证且禁用；Linux 不支持 | mac/Windows 未验证；Linux 不支持 |
| Vivaldi | 已查候选位置未发现应用；有目录映射 | 有目录映射，未实机验证 | 有目录映射，未实机验证 | 仅共享 Chromium 读取器边界；未独立验证品牌存储/密钥 | 全部未验证，禁用 | 全部未验证 |
| Opera | 已查候选位置未发现应用；root级来源有合成元数据 | root级来源/显式 UserDataDir 有实现及合成模型；未实机验证 | 有目录映射，未实机验证 | 仅共享 Chromium 读取器边界；不表示真实 Opera 解密通过 | 全部未验证，禁用 | 全部未验证 |
| Firefox | 已发现 **158.0.1** 应用元数据；profiles.ini、绝对/相对/别名与同名选择有合成证明 | 目录映射/代码构建；未实机验证 | 原生/Snap/Flatpak/XDG 路径映射；未实机验证 | **真实 Go 读取链与子进程读取合成 cookies.sqlite**；默认容器/partition/host-only/path/expiry、schema单位、WAL最新值/不写源文件、错误与冲突 | 全部未验证，禁用；用户需手动打开选定 Profile | 全部未验证 |
| Safari | 已发现 **26.6.2** 应用元数据；仅两个旧式 binarycookies 来源映射 | **不支持** | **不支持** | 合成记录解析与 ReaderAt 范围证明：metadata筛选前不读value；不是完整真实 Safari 文件/账号验收 | mac 指定 Profile 启动不支持、禁用；其余平台不支持 | mac旧式来源未验证；其余平台不支持 |

Chromium、Edge、Brave、Arc、Vivaldi、Opera 六款在已检查的本机候选位置缺席；不把这解释为搜索了用户所有自定义安装位置，也不安装/升级它们来凑覆盖。共享读取器或路径映射不算每款浏览器的独立实机验证。

### 不能仅标成“未验证”的已知限制

1. **Windows WAL 读取明确拒绝**：原生 SHM 即使只读映射仍可能通过 `OPEN_ALWAYS` 创建文件，因此预检及 VFS 打开 WAL 都 fail closed。保留无 WAL 的受支持来源，但其真实 Windows 读取仍未验收。不得把 macOS 合成 WAL pass 当 Windows 安全保证。
2. **现代 Safari 命名 Profile 尚未实现支持**：只实现旧式 binarycookies 明确来源；不是“所有 named Profile 已支持但没有实测”。不能承诺 Safari 17+ 的任意 Personal/Work Profile 可选、可启动或可导入。
3. Linux Arc、Windows/Linux Safari 不属于受支持目标；root WAL也拒绝。必要 sidecar、schema或写保护条件不成立时应返回安全错误，不忽略 WAL、不复制全库、不删除锁、不教用户关闭浏览器来绕过保护。
4. 只有经真实 bundle 发现传入 `LaunchVerified` 的 Chrome/darwin启用指定 Profile 登录按钮。其它浏览器现存来源仍可选择用于导入；打开按钮禁用并说明，不静默切默认浏览器、Chrome或 WebView。

### Chrome 实机证明的准确范围

既有一次 proof 使用新建 `/tmp/helper-chrome-proof.QkhjNA`，Profile 1/Profile 2 同显示名，last_used为Profile 1。实际生产 `PlanLaunch/LaunchProfile` 指定 Profile 2，真实 Chrome pid29811、自己窗口200603的 `chrome://version` 显示：

- `--user-data-dir=/tmp/helper-chrome-proof.QkhjNA --profile-directory=Profile 2`；
- Profile Path：`/private/tmp/helper-chrome-proof.QkhjNA/Profile 2`。

这是 Chrome157/mac **匿名临时 Profile 的启动证明**。没有调用 ImportSession、读取该 Cookie DB/Keychain、登录或批准权限；没有操作或关闭用户原有 Chrome窗口。自己的临时进程/目录已清理；截图的既有位置与实际命令见 helper-evidence §9，不重跑此场景。

## 3. 代码、包与签名状态

代码/进程证明参见 helper-evidence 与 plugin-test-evidence；平台构建、完整 runtime、无 symlink、归档执行位、最终签名、解包副本 bad-request probe、asset/hash **只以 [release-evidence.md](release-evidence.md) 的实际产物记录为准**。

当前正式产物已由[release-evidence.md §6](release-evidence.md)记录完成：`dist/release/plugin-darwin-arm64.zip`，版本0.1.2，源码安装bin为完整`bin/browser-session.app/`；签名类别为adhoc，严格/deep和归档往返验证已记录。本文件只引用该已完成证据，不重跑包/签名/hash审计。此前等待/缺入口/缺helper/工具依赖准备失败属于历史；没有Developer ID或公证完成证据。

进入安装验收前必须有完整当前平台 zip 的实际完成记录：根包含 plugin.json、index.js、locales 和对应 bin；macOS为完整无symlink helper.app，不是单一Mach-O或test binary。若没有该证据，先停止安装验收。默认 adhoc即便验证通过也不等于Developer ID或公证；不为此配置证书、CI secret、Keychain或系统安全例外。

## 4. 有序人工验收流程

**执行者是用户本人，环境是未修改上游发布 App。** 下列步骤尚待人工完成，不由本代理点击、读凭据或代操作。记录结果只需版本、平台、匿名来源标记、pass/fail/未验证及安全错误分类；不要记录 Cookie/请求头/密钥、导出数据库或含真实账号凭据的截图。

1. **准备原版 App与完整包**
   - 用户取得并使用可证明未修改的上游发布版 App，记录来源、版本与OS/架构；不使用已知dirty0.1.26当原版基线，不构建或安装自用宿主来增加接口。
   - 根据release-evidence已完成的实际产物选择匹配平台/架构的完整zip，由用户在App中安装。若helper缺失或平台包未完成，应得到“安装不完整”而非源码/JS-only fallback可用的承诺。
2. **用户自己决定权限**
   - 用户查看更新的process权限与凭据存储风险，在App的既有设置中自行选择是否Allow Programs。
   - 读取发生时的Keychain/系统文件权限也由用户自己决定。拒绝是合法结果，不强迫批准；本代理不点击批准、不改权限或安全配置。缺工具、拒绝、读取损坏应可区分，失败不覆盖旧账号。
3. **明确选择用户原 Profile**
   - 用户打开插件登录，检查helper中的浏览器、原Root/ProfileDir上下文，确认是自己希望导入的来源；同名同basename仍应可分辨。
   - 预选不等于授权，未点击导入前不应为发现账号批量读取Cookie。关闭宿主提示不能被当作helper取消；需要取消时使用helper自身入口。
4. **用户在该 Profile 完成 Passkey登录并导入**
   - Chrome/darwin可用指定Profile登录按钮；用户确认浏览器打开的是同一原Profile，再自己完成Passkey/登录。已登录时无需代执行登录步骤，仍由用户明确点击导入。
   - 其它未验证启动方式的浏览器按提示由用户手动打开所选Profile，不能默认打开别的账号。现代Safari命名Profile不应被列为已支持验收项。
   - 用户回到helper点击导入，自己处理系统授权。辅助窗口结束后用户浏览器应保留；失败/取消不清旧会话，不能退回WebView或自动换账号。
5. **确认账号和只读内容**
   - 候选验证成功才显示/保存账号。用户确认账号与所选Profile预期一致，再查看曲库和喜欢列表，检查不是其它账号或旧缓存。
   - 读取失败、账号头缺失、网络失败、取消或超时分别记录；不把空列表当成功、不预先覆盖旧会话。此阶段只读，不点赞、写歌单或改账号安全。
6. **播放一首歌曲**
   - 用户选择一首已有歌曲，确认能播放/有声音；记录正常播放或安全失败分类，不用合成stream结果替代。
7. **退出、取消与重新导入**
   - 用户退出登录，检查账号退出；按相同明确Profile重新导入，再确认账号与只读列表恢复。
   - 在有旧账号的情况下自行取消一次helper，检查旧账号仍保留；helper关闭不关闭用户浏览器。正常停用插件/App退出的直接helper清理可由用户观察记录；强杀、后代进程树或未观测场景继续标未验证。
8. **Chrome缺席但非Chrome现存的环境**
   - 在本来没有Chrome、已有其它受支持浏览器/Profile的真实环境中，由用户完成选择与导入；确认不依赖Chrome存在、不探测/退回Chrome或WebView。
   - 不为凑该场景卸载当前Chrome或安装缺席六款浏览器；当前本机Chrome存在，因此这一缺席场景仍未验证，不能用合成Executables映射冒充。

至少记录Chrome、一个非Chrome Chromium浏览器、Firefox、Safari旧式受限来源的可达实际情况；缺席或不支持必须明确标出，不强行凑四款通过。Windows/Linux分别使用真实对应平台环境，否则只保留构建/合成结论。

## 5. 验收待办与退出条件

| 人工/发布缺口 | 当前状态 |
| --- | --- |
| 正式darwin/arm64完整zip、hash、adhoc签名/归档/probe | 已生成并由release-evidence §6记录；本文件未重复核验。Windows/Linux正式包、Developer ID/公证不据此宣布完成 |
| 未修改上游发布App目录加载、未授权拒绝和正常退出 | **第9节实际通过**；程序授权、带helper的停用/退出及真实账号仍未验证 |
| 用户原Profile Passkey、Keychain/系统授权、真实Cookie候选账号 | 未验证；只能用户本人执行 |
| 真实账号、只读曲库/喜欢列表、一首播放、退出与重导入 | 未验证 |
| 非Chrome Chromium浏览器实机读取；Chrome缺席环境 | 未验证；缺席六款不安装 |
| Windows/Linux真实安装与读取 | 未验证；Windows WAL明确拒绝，不列为待成功用例 |
| 现代Safari named Profile | 未实现支持，不冒称只是缺一轮测试 |

## 6. 范围与安全声明

本任务的helper、host和plugin evidence记录表明：相关worker没有对`../mygo-music`或`../mygo-cloudmusic`使用写工具或执行写入邻居的命令；允许的邻居使用仅为只读参考。本结论依据**工具/命令范围证据**，不是任务结束的git复核，也不证明其它进程或协作者没有改动邻居；既有dirty状态不归因于本任务。参见plugin-test-evidence §8及host-contract §9。

本阶段只更新本文件及本地packaged-helper-ui记录；没有改helper或其它仓库文档、跑单测/race/JS/Chrome/包/宿主检查或git。仅第7节允许生产helper只读安装/Profile元数据发现与本helper取消；本代理没有读取真实Cookie/Keychain、代登录或批准权限，不点赞/写歌单/改变账号安全。该窗口proof不能填补上述真实人、原版App和真实平台缺口。

## 7. 正式bundle生产原生窗口取消proof

执行现有`bin/browser-session.app/Contents/MacOS/browser-session`（非test二进制，清除fixture环境），stdin发送单行`protocol:1/operation:signIn/language:zh-CN`及LF并关闭。没有安装、重签、改源码或修改240秒期限；后台job无短工具终止期限。

成功运行pid **19454**，真实cua窗口 **201177**：一次合并调用内只读捕获确认「浏览器」「配置」「导入会话」「取消」，随后仅点击该helper的Cancel；未点击导入/浏览器登录或选择真实Profile，未批准任何系统prompt。程序允许的真实安装/Profile元数据发现不等于Cookie值读取。

真实stdout逐字节只有：

```json
{"protocol":1,"status":"cancelled"}
```

并带唯一结尾LF、exit code **0**，`SINGLE_CANCELLED_JSON=True`，该子进程已由父进程wait收尾，无遗留本helper；成功job耗时1.57秒。自己的临时stderr日志已删除，没有持久化stdout读取结果、没有删除或修改正式包。

截图保留 **`/private/tmp/packaged-helper-ui.aQnrEX/window.png`**，完整命令/PID/windowID/期限及失败历史在 **`local://packaged-helper-ui.md`**。这是生产窗口截图，可能含个人Profile/本机路径展示元数据；只供本机/主控read，不另发外站，不含Cookie凭据。

此前一次启动仅找到窗口，捕获前到240秒期限退出1，未获得取消proof；另一次包装脚本转义错误未启动程序。它们未算成功，也未用进程启动替代GUI可见。最终成功未改变产品行为或期限。

**此项通过的是正式生产原生窗口与取消协议，不是未修改上游App安装/授权、真实Cookie/Keychain、Passkey登录、账号/曲库/喜欢列表/播放验收。** 第4–5节人工缺口仍保持；不据此扩大浏览器/平台或账号支持声明。

## 8. 官方v0.1.8发布资产与隔离前置（未运行App）

### 8.1 可达官方身份核对已完成

官方 [release v0.1.8](https://github.com/egoist/mygo-music/releases/tag/v0.1.8) 及 [release API](https://api.github.com/repos/egoist/mygo-music/releases/tags/v0.1.8) 提供 `mygo-music-0.1.8-darwin-arm64.tar.gz`。仅下载到自建 `/tmp/original-host-validation-98w8QD`，未安装、替换、重启、改bundleID或重签；只解包读元数据。

| 身份项目 | 实际观察 |
| --- | --- |
| 官方asset URL | `https://github.com/egoist/mygo-music/releases/download/v0.1.8/mygo-music-0.1.8-darwin-arm64.tar.gz` |
| asset size | 13,360,415 bytes |
| asset SHA-256 | `48cd0e7e8039fd664709f71c546218a947c3739bcd29d683ad2b783ecdfdcee3`；官方API digest、官方SHA256SUMS行及下载文件shasum三者一致 |
| Info.plist | MyGo Music 0.1.8、`dev.egoist.music`、最低macOS13.0 |
| Go buildinfo | go1.27.3，mygo-music v0.1.8，GOOS=darwin/GOARCH=arm64，revision `2e269a9bbcb017be036e42dd2e506c1bd1391247`，**vcs.modified=false** |
| 固定MyGo依赖 | `v0.7.5-0.20261106102037-8a07344d967d`，与官方v0.1.8 go.mod一致；不是本机dirty0.1.26所用版本 |
| 主可执行SHA-256 | `a5499512e4003ddd594699d79d8e974637bbe9c7a54d7e1fd56cf8d6e3c4bcd4` |
| 签名 | Developer ID Application: xinyu zeng (GJE9R5VE87)，TeamIdentifier=GJE9R5VE87；显示Notarization Ticket=stapled |
| CDHash | `84cdf342f1dbf41fb0eb2d9977ea9a04258a649b` |
| 严格签名验证 | `codesign --verify --deep --strict`：valid on disk / satisfies Designated Requirement，exit0；未另行在线公证或Gatekeeper运行验收 |

实际命令为官方HTTP GET、tar目录清单/解包、shasum、plutil、`go version -m`和codesign元数据/验证；这些不执行App主程序。完整精确命令与固定源码记录保留于 **`local://original-host-validation.md`**，不含Cookie或现有host state。

### 8.2 Go数据与单实例路径：有第一手隔离依据，但不是全部macOS状态

1. 官方host固定提交的 [internal/app/app.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/app.go) 中 `userDataDir`调用 `mygo.App.Path(PathUserData)`；plugins与plugin-data均在该目录下。Run第一步为RequestSingleInstanceLock，不是猜CLI data-dir参数。
2. 该**实际固定MyGo版本**的 [paths.go](https://github.com/egoist/mygo/blob/8a07344d967d/paths.go) `defaultPath`：PathUserData使用 `os.UserConfigDir()+App.Name()`，cache使用os.UserCacheDir，home使用os.UserHomeDir。Go层temp HOME/config目录确有代码路径。
3. [single_instance.go](https://github.com/egoist/mygo/blob/8a07344d967d/single_instance.go) 的socket key包含package Identifier/name及UID；目录优先XDG_RUNTIME_DIR，再os.TempDir和/tmp，要求完整socket路径<100。短的自建XDG_RUNTIME_DIR/TMPDIR可隔离Go IPC，不能只改HOME而仍共用原socket。没有用deeplink/LaunchServices尝试路由到dirty App。

这些是Go JSON目录和IPC的源码结论，**不能扩展为同bundle ID/同系统用户下全部macOS原生state也隔离**。公开SetPath是代码API，原版App没有在这里暴露可调用的设置入口；未修改源码或bundle使用它。

### 8.3 本回合具体阻塞：当前App/当前用户的native preferences域

固定MyGo [internal/darwin/app.go](https://github.com/egoist/mygo/blob/8a07344d967d/internal/darwin/app.go) 的 `Backend.Init`访问 `NSUserDefaults.standardUserDefaults`。固定 [internal/darwin/locale.go](https://github.com/egoist/mygo/blob/8a07344d967d/internal/darwin/locale.go) 中 `SavedLocale/SaveLocale/ appleLanguages(true)` 使用 **kCFPreferencesCurrentApplication / kCFPreferencesCurrentUser / AnyHost**，同步及读取/写入当前App的AppleLanguages域；不经过Go的UserConfigDir或SetPath。

Apple第一手文档：[UserDefaults](https://developer.apple.com/documentation/foundation/userdefaults) 明确standard是当前App共享defaults、App域持久；[init(suiteName:)](https://developer.apple.com/documentation/foundation/userdefaults/init(suitename:)) 说明defaults/CFPreferences域等价，macOS可按bundle identifier定位App settings；[CurrentApplication](https://developer.apple.com/documentation/corefoundation/kcfpreferencescurrentapplication) / [CurrentUser](https://developer.apple.com/documentation/corefoundation/kcfpreferencescurrentuser) 指向当前App/当前系统用户。保持 `dev.egoist.music` 与原系统用户时，HOME/XDG的Go路径证明没有覆盖这层共享域。

[root locale.go](https://github.com/egoist/mygo/blob/8a07344d967d/locale.go) 确有公开MYGO_LOCALE一次性覆盖，会跳过该savedLocale分支且不保存语言；它不是替换整个AppKit/NSUserDefaults域的隔离机制。没有一手依据能承诺该原版启动完全不触碰既有host state。按主控确认，这个具体native域阻塞已足够，不继续穷尽Cocoa，也不启动App去验证风险。

**因此未执行原版App的独立窗口安装/插件0.1.2识别/未授权拒绝提示。** 没有写临时grant=true、点击Allow Programs、启动helper、读取Cookie/Keychain/现有host storage、登录、播放或修改安全设置。没有改bundleID、创建系统用户、安装隔离环境或尝试未公开CF变量绕过。

### 8.4 清理与交付结论

本次自建下载/解包目录通过 `rm -rf -- /tmp/original-host-validation-98w8QD` 删除；没有创建host配置或GUI截图。必要非私密来源与元数据仅保留于本节及local记录，未操作第7节既有helper截图。

本回合完成了可达官方发布身份与隔离前置，并以具体源码/API边界阻塞原版窗口运行。**代码与完整插件包已完成的状态不变；这不是代码未完成，也不是source/moejs代替original App验收。** 后续真实账号/授权人工验收状态保持第4–5节，当前边界下不继续代理运行。


## 9. 官方v0.1.8隔离目录加载、未授权拒绝与正常退出

### 9.1 授权与真实App身份

用户明确允许官方App正常使用原生preferences，其他Cookie/Keychain、AllowPrograms/OS确认、账号/导入/播放限制均保持。主控先读 `local://original-host-run-plan.md` 并GO，才直接启动该已验证官方binary；没有调用launch_app(bundleId)、open、deeplink或existing dirty App。

本次官方asset SHA为 `48cd0e7e8039fd664709f71c546218a947c3739bcd29d683ad2b783ecdfdcee3`，0.1.8/revision `2e269a9bbcb017be036e42dd2e506c1bd1391247`/vcs.modified=false/Developer ID签名已在本次准备核对。独立payload复制hash为 `5f478408d4c3619f34f2d360baee77f8811a8272555182fa227ff700d7689dc2`，完整0.1.2 zip直接解到原App支持的目录加载位置，不预写grant或storage配置。

实际 `subprocess.Popen` absolute binary：

```text
/tmp/ohv.Vl4Evn/app/MyGo Music.app/Contents/MacOS/MyGo Music
cwd=/tmp/ohv.Vl4Evn/work
HOME=/tmp/ohv.Vl4Evn/home
XDG_CONFIG_HOME=/tmp/ohv.Vl4Evn/home/.config
XDG_CACHE_HOME=/tmp/ohv.Vl4Evn/home/.cache
XDG_RUNTIME_DIR=/tmp/ohv.Vl4Evn/r
TMPDIR=/tmp/ohv.Vl4Evn/tmp
MYGO_LOCALE=zh-CN
PATH=/usr/bin:/bin:/usr/sbin:/sbin
LANG=en_US.UTF-8
```

得到 **own PID 51931**。其自有socket `/tmp/ohv.Vl4Evn/r/mygo-501-6508157ae9f6.sock`存在，44 bytes<100；进程持续运行并创建自己的主窗口 **202999**、Settings窗口 **203042**，没有hand-over到dirty PID。Go JSON数据为自建HOME下 `Library/Application Support/MyGo Music`；插件目录为其中 `plugins/youtube-music`，plugin-data也仅在该独立数据根。没有读取现有用户App JSON或granted/storage内容。

### 9.2 本次可发表的实际UI结果

| 目标 | 实际观察 |
| --- | --- |
| 原版App识别完整插件 | Settings > Plugins真实显示 **YouTube Music 0.1.2**、From this computer；本次不是只依据manifest推测版本 |
| 权限声明 | 真实UI显示既有6条ffmpeg/yt-dlp路径与3条browser-session路径；显示 **Allow Programs**，未点击 |
| SignIn入口 | 在own主窗口选择YouTube Music，再打开Sign in to YouTube Music对话框并触发Sign In；没有Play或浏览器/导入动作 |
| 未授权拒绝 | 实际静态文本为 **`the plugin needs setting up: Allow YouTube Music to start programs in its settings`**；原版host显示setup说明，未授权不进入helper |
| helper观察 | 从SignIn前到App退出，以50ms间隔仅查询PID51931的direct-child进程元数据；未观察到browser-session或其它direct child，helper_observed=false |
| 正常退出 | 在同PID当前Settings菜单上下文执行 **MyGo Music > Quit MyGo Music**，随后同一Popen parent.wait返回 **0**；不是close主窗口隐藏，也不是强杀 |

UI实测为English；虽设置MYGO_LOCALE=zh-CN，不捏造中文拒绝截图，也没有为改语言额外改App状态。Cua全部限定51931的实际窗口，没有操作用户其它App。

首次对Sign In的AXPress工具返回已派发，但新截图/状态未变，因此不算完成；一次batch target参数冲突明确未派发。随后在新截图上定位按钮，**背景窗口PX hit-test经AX触发**后真实拒绝文本出现，不曾使用已被允许但不必要的前台输入。主窗口菜单Quit因同PID Settings是确认菜单上下文而被拒绝、没有派发；改用该owned Settings上下文正常Quit，再由parent.wait证明退出。上述失败未包装成成功。

### 9.3 安全证据、清理与剩余边界

安全截图保留：

- `/tmp/original-host-ui.1LtouB/plugin-settings.png`：实际0.1.2与未授予程序声明。
- `/tmp/original-host-ui.1LtouB/signin-refusal.png`：实际setup拒绝，未登录状态/Not Playing；仅匿名公共目录背景，无Cookie/真实账号信息。

精确Popen环境、PID/window、动作/失败与parent.wait结果记于 **`local://original-host-validation.md`**。own-child观察是本运行区间的定向进程采样，不伪称全系统或任意瞬时进程审计。stdout/stderr仅在独立无Cookie环境生成，本回合没有dump原生preferences或读取这些日志内容。

退出后monitor已停止；`rm -rf -- /tmp/ohv.Vl4Evn` **exit0**，删除本次官方App/download、独立HOME/config/cache/runtime/tmp/work、复制plugin与临时日志。只保留上述两张非私密截图与local/doc记录；未动source/bin/dist/签名、邻居、旧用户App或第7节helper截图。没有重跑测试、git或源码审计。

**本项已完成的是实际未修改官方v0.1.8的插件目录加载/0.1.2识别、无grant安全拒绝和正常Quit/exit0，不再只是source或Moejs证明。** 没有点击AllowPrograms、OS/Gatekeeper/Keychain、browser登录/Import，未读取Cookie、登录/播放/点赞/写歌单或改安全设置。真实授权、用户Profile Passkey/导入、账号/曲库/喜欢列表/播放/重导入仍由第4–5节人工边界保留，不能因此宣称通过；代码与完整包完成状态不受这些剩余人工项影响。

