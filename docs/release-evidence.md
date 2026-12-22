# 独立 helper 构建与插件包装证据

## 1. 当前状态与前置范围

helper-t5源码稳定通知后，正式darwin/arm64包已完成：`dist/release/plugin-darwin-arm64.zip`，插件/helper均0.1.2，minAppVersion保持0.1.8；完整app、adhoc签名、原生bad-request及归档往返实际通过。最终当前JS集成合同一次通过 **104/104**，没有重跑已通过套件。

前置缺入口/缺helper与本次CLI工具依赖准备失败都保留为历史，不掩盖或跳过。当前产物及精确hash/签名/inventory见第6节。JS认证race/RFC/最低runtime证据见plugin-test-evidence.md。

没有修改helper、宿主/邻居、GEB或全局配置，没有提交、安装、重启、推送发布或真实账户/浏览器权限操作。开发模式仅为产物分类；临时0.1.1特判已删除，release只保留helper/manifest版本一致性和具体权限门槛。

## 2. 固定工具链与公开入口

| 项目 | 精确契约 |
| --- | --- |
| Go | `GOTOOLCHAIN=go1.27.4`；本机默认Go为1.27.2，本回合归档工具编译使用固定1.27.4 |
| MyGo | helper独立module的 `github.com/egoist/mygo v0.9.0`；构建前核对声明/MVS，产品provenance再次核对；禁止MyGo replace/vendor |
| 生产入口 | `./cmd/browser-session`；helper根是Go库browsersession，不构建根 `.` 或 `.test`进程 |
| helper配置 | `helper/mygo.json.main="./cmd/browser-session"` 已由helper负责人配置；字段不是entry，脚本不改原配置 |
| 应用身份 | name/slug为browser-session，identifier为 `com.chinnsenn.ytm-go.browser-session`，不复用宿主身份 |
| 读取依赖适配 | 仅允许helper module内部sweetcookie本地replace；不vendor MyGo |

第一手来源为本机官方MyGo v0.9.0模块缓存，不是宿主fork：

- [config.go:55–58](https://github.com/egoist/mygo/blob/v0.9.0/cmd/mygo/config.go#L55-L58)：公开 `Config.Main`，默认根包。
- [embed.go:100–109](https://github.com/egoist/mygo/blob/v0.9.0/cmd/mygo/embed.go#L100-L109)、[proc.go:88–104](https://github.com/egoist/mygo/blob/v0.9.0/cmd/mygo/proc.go#L88-L104)：`packageDir/goBuild`使用c.Main。
- [build.go:65–73](https://github.com/egoist/mygo/blob/v0.9.0/cmd/mygo/build.go#L65-L73)：公开 `-platform/-o/-skip-dmg/-skip-installer/-skip-notarize/-skip-build-command/-sign`。
- [build.go:351–401](https://github.com/egoist/mygo/blob/v0.9.0/cmd/mygo/build.go#L351-L401)、[files.go:10–29](https://github.com/egoist/mygo/blob/v0.9.0/internal/update/files.go#L10-L29)：Linux/Windows完整runtime清单 `.mygo-files`。

前置脚本阶段曾缺main字段与cmd入口，已按主控随后稳定实现完成。本次构建使用已有配置，不以猜测参数或修改helper绕过。

## 3. 主控可用命令

helper负责人完成入口/公开main配置，且真实helper协议绿灯之后，在对应**原生平台/架构runner**运行：

```sh
# macOS arm64；默认adhoc，准备源码安装bin，生成开发插件包
bash scripts/build-helper.sh --platform darwin/arm64

# Linux amd64本机
bash scripts/build-helper.sh --platform linux/amd64

# Windows amd64本机，使用已有Windows PowerShell或pwsh
powershell -NoProfile -File scripts/build-helper.ps1 --platform windows/amd64
```

以下是本项目脚本参数，不是扩展MyGo CLI：

| 参数 | 行为 |
| --- | --- |
| 不带参数 | 当前原生平台；默认development；准备源码安装bin |
| `--platform GOOS/GOARCH` | darwin/linux/windows × arm64/amd64；正常打包必须与runner平台/架构一致 |
| `--check-only` | 只检查入口、配置、manifest，不编译、不probe |
| `--package-only` | 重新包装本脚本带ownership marker的bin；仍检查production provenance、原生bad-request与归档内容 |
| `--sign-identity NAME` | macOS最终签名身份，默认 `-` 为adhoc；不执行公证 |
| `--release` | 集成release包；要求helper/manifest版本一致及manifest授权当前helper路径，不保留旧版本特判 |
| `--cross-compile-only` | 仅编译与结构/provenance检查；不生成plugin zip、不准备本机bin、不声称运行/读取能力；完整macOS签名仍需macOS |

集成后的最终构建由主控明确指挥：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

默认adhoc验证不等于Developer ID签名或公证。可用证书与签名身份须由用户明确提供；脚本不配置证书、CI secret、Keychain授权或公证账号。

## 4. 脚本实现的完整包装门槛

1. 校验cmd入口、公开main配置和独立身份；复制helper module到自己的 `dist/.packaging-*`暂存目录。MyGo生成文件只落到暂存模块；固定Go、GOWORK=off、-mod=readonly，只传工具所需非凭据路径/区域环境。
2. 在暂存副本以固定Go编译官方MyGo CLI，允许仅该副本补齐tool-only go.mod/go.sum元数据，随后重核MyGo选中v0.9.0无replace、sweetcookie require v0.1.0与helper-local replace不变；调用该官方CLI的公开build命令，不复制实现其发布逻辑。跳过DMG/NSIS/公证/前端命令；macOS复制整个app，Linux/Windows按runtime清单复制资源，不将独立安装器/额外归档装入插件。
3. 仅在最后签名前展开指向payload内部的symlink，拒绝越界/循环；最终树无symlink。macOS内层代码先签、app根最后签，之后仅读取/probe/归档；验证codesign严格/deep检查和Info.plist身份/executable。
4. Go标准库归档工具校验生产包路径 `<module>/cmd/browser-session`、Go1.27.4、未replace的MyGo0.9.0、GOOS/GOARCH/CGO和Mach-O/ELF/PE架构。保留目录、完整app与Unix执行位；zip根包含plugin.json/index.js/locales/bin。解包后逐文件SHA-256、执行位、无symlink与provenance复核。
5. 原生机器仅发送缺protocol和protocol=0两个bad-request，预期invalidRequest/unsupportedProtocol、唯一JSON+LF+EOF、error退出1、message≤512UTF-8 bytes。原始包和解包副本均需通过，进程上限10秒；不发送合法signIn。检查最终payload bytes未变后，输出zip及evidence sidecar，并准备有ownership marker的源码安装bin。

| 产物 | 路径 |
| --- | --- |
| 开发包 | `dist/development/plugin-<platform>-<arch>.zip` |
| 集成后正式资产 | `dist/release/plugin-<platform>-<arch>.zip` |
| 证据sidecar | 相邻 `*.zip.evidence.json`，记录版本、平台、工具链、签名类别、probe/hash及浏览器读取未验证 |
| 源码安装 | `bin/browser-session.app/**`、`bin/browser-session`或`bin/browser-session.exe`，包含运行资源 |
| 跨编译观察产物 | `dist/cross/<platform>-<arch>/`，不是plugin发布zip |

`.gitignore`排除本脚本的bin/dist/build与scripts临时目录。源码安装前必须先运行构建脚本，宿主不自动执行；GitHub缺少匹配平台zip会源码回退，不能将无helper源码fallback宣称为完整受支持产品。

## 5. 本回合实际运行

| 命令/场景 | 结果 | 证据边界 |
| --- | --- | --- |
| `bash -n scripts/build-helper.sh`、`node --check scripts/build-plugin.mjs` | 退出0 | Unix/Node语法检查，不是产品构建 |
| `bash scripts/build-helper.sh --help` | 退出0，输出准确参数、工具链和cmd入口 | CLI可调用，不运行helper |
| `bash scripts/build-helper.sh` | 退出1：`Missing production entry ./cmd/browser-session: …/helper/cmd/browser-session/main.go` | 缺入口fail-fast，未构建Go库根 |
| `bash scripts/build-helper.sh --package-only` | 退出1：`Missing packaged production helper: …/bin/browser-session.app/Contents/MacOS/browser-session` | 缺helper不能误产JS包 |
| `GOTOOLCHAIN=go1.27.4 GOWORK=off GOENV=off CGO_ENABLED=0 go run scripts/plugin-archive.go -probe-code invalidRequest`；stdin仅合成error JSON | 退出0：`bad-request result validated: invalidRequest` | 归档/协议检查工具真实编译与行为proof，不是运行产品helper |
| 将当前plugin.json/index.js/locales复制到自有JS-only临时目录，再请求Go工具创建darwin/arm64 zip | 退出1：缺 `bin/browser-session.app/Contents/MacOS/browser-session`；目标zip不存在 | 实际拒绝只有JS的包，没有放入test executable |

JS-only负例目录为 `dist/.packaging-negative-*`，EXIT trap已删除；没有假产品包遗留。没有运行JS/helper测试套件、GUI、宿主或额外git验证。

## 6. 实际正式本机构建与最终产物

实际命令：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

| 构建尝试 | 真实结果 / 修正 |
| --- | --- |
| 首次 | exit1：MyGo CLI缺go.digitalxero.dev/rpm的go.sum记录；没有产生release包 |
| 仅暂存download补校验和后 | exit1：Go提示go.mod需要更新；未修改helper原module，也未跳过错误 |
| 编译官方CLI时仅暂存 `-mod=mod` 处理tool元数据 | exit0，14.30秒，完整app/签名/probe/zip/source-bin通过；该次zip后被最终基线复核构建替代 |
| 加入前后固定读取基线检查的最终构建 | **exit0，4.49秒**；输出明确核对MyGo v0.9.0无replace、sweetcookie v0.1.0与unchanged helper-local replace；全部完整流程再次通过 |

最终脚本先核验原暂存require/replace，在该副本编译官方CLI后再次核验，两条直接依赖版本与整个replace列表保持不变。仅暂存module元数据可变，原helper/go.mod/go.sum和源代码未由本worker修改；不vendor/replace MyGo。失败两次是工具依赖准备问题，不伪称产品可用；最终没有抑制编译错误。

### 精确交付文件与签名

| 项目 | 最终值 |
| --- | --- |
| asset | `dist/release/plugin-darwin-arm64.zip` |
| 绝对路径 | `/Users/chinnsenn/Developments.localized/GoProjects/mygo-music-youtube-music/dist/release/plugin-darwin-arm64.zip` |
| size | 6,295,469 bytes |
| SHA-256 | `5f478408d4c3619f34f2d360baee77f8811a8272555182fa227ff700d7689dc2` |
| sidecar | `dist/release/plugin-darwin-arm64.zip.evidence.json`；reading baseline/round-trip verified，realBrowserCookieReadingVerified=false |
| 源码安装bin | `bin/browser-session.app/`，完整最终bundle及本脚本ownership marker；未提交 |
| identity | `com.chinnsenn.ytm-go.browser-session`；name/executable browser-session，版本0.1.2 |
| architecture | Mach-O thin arm64；Go1.27.4、MyGo0.9.0、真实helper cmd production provenance通过 |
| signature | **adhoc**，CodeDirectory flags=0x2，TeamIdentifier未设置；严格/deep验证通过，不是Developer ID或公证 |
| CDHash | `e8dc1697aed5dc3f71d837d96bddd3d9de03a8dc` |

最终hash通过sidecar及 `shasum -a 256 dist/release/plugin-darwin-arm64.zip` 同值。签名类型/CDHash用 `codesign -dv --verbose=4 bin/browser-session.app`读取；签名有效性来自构建内实际严格验证，不额外重复审计。Info.plist读取确认独立identity、0.1.2、NSApplication和LSMinimumSystemVersion=12.0；这是声明元数据，不是macOS12实机运行证明。

### 实际probe与归档往返

| 检查点 | 实际结果 |
| --- | --- |
| 最终签名后的原bundle | invalidRequest、unsupportedProtocol各一次：唯一安全error JSON、exit1 |
| 解包副本 | 同样两次bad-request：唯一安全error JSON、exit1 |
| 签名 | 原bundle、zip解包副本、源码bin复制均valid on disk / satisfies Designated Requirement |
| 归档 | 完整目录、无symlink、执行位、逐文件SHA-256、production provenance通过；probe/传输未改变签后payload |

没有向产品发送合法signIn，不初始化真实浏览器读取或登录UI；只有bad-request生产入口启动。独立Go检查工具的前置合成JSON不替代这些真实bundle probe。

### 最终file inventory

`unzip -Z -l dist/release/plugin-darwin-arm64.zip` 实际返回 **14 entries：7个目录、7个文件**，总未压缩14,127,061 bytes。目录全部0755，必要空Resources目录保留：

```text
bin/
bin/browser-session.app/
bin/browser-session.app/Contents/
bin/browser-session.app/Contents/MacOS/
bin/browser-session.app/Contents/Resources/
bin/browser-session.app/Contents/_CodeSignature/
locales/
```

| 文件 | bytes | mode |
| --- | ---: | --- |
| bin/browser-session.app/Contents/Info.plist | 920 | 0644 |
| bin/browser-session.app/Contents/MacOS/browser-session | 14,068,992 | 0755 |
| bin/browser-session.app/Contents/PkgInfo | 8 | 0644 |
| bin/browser-session.app/Contents/_CodeSignature/CodeResources | 2,200 | 0644 |
| index.js | 49,826 | 0644 |
| locales/zh-CN.json | 4,219 | 0644 |
| plugin.json | 896 | 0644 |

这是MyGo实际生成的完整自包含app结构：runtime没有额外外置资源文件，Resources目录为空而被保留；不只拷Mach-O，也不在归档中混入测试进程或独立MyGo CLI。

## 7. 最终JS合同与平台/实机边界

第一次完整包成功后实际运行一次：

```sh
node --experimental-vm-modules --test tests/*.test.mjs
```

结果 **104 tests / 104 pass / 0 fail / 0 cancelled / 0 skipped / 0 todo，exit0，3050.209791ms**。随后仅scripts增加暂存依赖基线门槛并重建包，JS/locale/consumer源码未变；按指令不重复已通过测试，也不跑repo其它大套件。

仅生成并验证darwin/arm64原生包。主控报告的三平台生产Go入口编译不被本报告当作Windows/Linux读取或运行实机证明。README明确：Windows WAL-backed Cookie stores拒绝；现代Safari named Profiles不支持/未实现发现，只有受支持的legacy single-source；其他浏览器/OS launch未经验证禁用。Chrome157临时Profile2 launch proof来自helper-t5，未由本worker重复操作，也不代表真实账号Cookie读取。

没有Developer ID、公证、CI secret、上传发布、用户浏览器权限操作或未修改上游宿主的安装/账号/播放验收。产物与代码交付后停止，不增加额外审计。

## 8. 0.1.3 源版本升级（未重建产物）

仅将 `plugin.json` 与 `helper/mygo.json` 的 `version` 从 `0.1.2` 改为 `0.1.3`，其他字段不变，`minAppVersion` 保持 `0.1.8`；本节为 `docs/release-evidence.md` 的末尾追加，保留上述 `0.1.2` 历史验证记录。

实际运行一次 `bash scripts/build-helper.sh --platform darwin/arm64 --release --check-only`，exit code **0**，输出：

```text
entry/config preflight passed: darwin/arm64 ./cmd/browser-session
```

此校验仅确认源入口、配置与 helper/manifest 版本匹配；未重建 helper 或 zip，未修改 `bin/`、`dist/` 中既有 `0.1.2` 产物，不构成 `0.1.3` 包已构建或运行的证明。

## 9. 0.1.3 实际本机 release 重建（2026-11-24）

实际执行一次完整构建命令，**exit0，5.67 秒**：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

MyGo 实际输出 `Built browser-session 0.1.3`；脚本完成最终签名、原 bundle 与解包副本的验证和 probe、归档字节往返以及源码安装 bin 准备后输出 `RELEASE PACKAGE`。没有使用 package-only，也没有手工修改旧 app 的 plist 或仅改写归档/sidecar 版本。

| 项目 | 本次实际值 / 证据来源 |
| --- | --- |
| asset | `dist/release/plugin-darwin-arm64.zip` |
| size | **6,295,477 bytes**；`stat -f 'asset size: %z bytes' dist/release/plugin-darwin-arm64.zip` |
| SHA-256 | `1320d8f24eaf4b40e16f07dbf356aba77d686633534a4c13f133643db040ad93`；脚本对新生成 zip 计算，读取相邻 sidecar 取得 |
| sidecar | `dist/release/plugin-darwin-arm64.zip.evidence.json`；mode=release，pluginVersion/helperVersion=0.1.3，platform=darwin/arm64 |
| zip manifest | `unzip -p dist/release/plugin-darwin-arm64.zip plugin.json` 实际读取 version=0.1.3、minAppVersion=0.1.8 |
| 源码安装 bin | `bin/browser-session.app/`；`plutil -convert json -o - bin/browser-session.app/Contents/Info.plist` 实际读取 CFBundleVersion/CFBundleShortVersionString=0.1.3、identity=`com.chinnsenn.ytm-go.browser-session` |
| 签名 | **verified-adhoc**；原 bundle、解包副本、源码 bin 暂存副本均由构建内 `codesign --verify --deep --strict --verbose=2` 返回 valid on disk / satisfies its Designated Requirement；不是 Developer ID，未公证 |
| 构建基线 | go1.27.4、MyGo v0.9.0 无 replace、sweetcookie v0.1.0 与 unchanged helper-local replace；脚本实际核验，未升级依赖或宿主 |

本次完整脚本的实际验证结果：

1. 最终签名后的原 bundle：`invalidRequest`、`unsupportedProtocol` 各一次，均输出安全 error result 且 exit1。
2. zip 解包副本：同样两个 bad-request probe 各一次，均输出安全 error result 且 exit1；共四个真实生产入口 probe。
3. 最终 payload 与归档通过无 symlink、执行位、Go 平台、production provenance 和逐文件 SHA-256 往返检查；sidecar 的 archiveRoundTripVerified=true，签后 payload 未因 probe/归档传输改变。
4. source bin 原 ownership marker 为本脚本 owner、darwin/arm64、0.1.2；目录清单为已有 app，无额外用户文件。完整重建后由脚本管理流程替换为真实 0.1.3 app；未 force 绕过 ownership 拒绝。

证据边界：构建成功后仅读取 sidecar、文件大小、app plist 与 zip manifest，不重复脚本已执行的全套检查，不重跑 build，不运行大测试套件。没有真实 valid signIn、Cookie/Keychain 读取、授权、GUI、宿主/browser 安装或重启、生产播放、Developer ID/公证、提交或 push；realBrowserCookieReadingVerified=false、notarized=false。源码、manifest、helper 配置、Go module、scripts、tests、README、PLAN 与 GEB 均未由本 worker 修改；文档只末尾追加，保留上述 0.1.2 历史及第 8 节当时尚未重建的记录。

## 10. 0.1.3 Cookie metadata 修复后的完整 release 重建（2026-11-25）

主控确认 Chromium 空 top-frame site 的 ancestor-bit 单点修复及聚焦 Go/race、英/zh consumer 证据稳定后明确放行。本次实际仅执行一次完整构建，**exit0，5.54 秒**：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

MyGo 实际输出 `Built browser-session 0.1.3`，重新编译 darwin/arm64，生成完整 app，随后脚本最终签名、原 bundle/probe、归档往返、解包副本/probe及源码安装 bin 校验全部完成，输出 `RELEASE PACKAGE`。没有 package-only、手改 app plist、只改 sidecar 或提升版本；本节只追加，保留第9节及更早历史 hash/产物记录。

| 项目 | 本次新产物 / 实际证据 |
| --- | --- |
| asset | `dist/release/plugin-darwin-arm64.zip` |
| size | **6,310,634 bytes**；构建后 `stat -f 'asset size: %z bytes' dist/release/plugin-darwin-arm64.zip` 实读 |
| SHA-256 | **`f88eae2a5b7038f65ae34a32f1554348cd2cb553ae75ebe90af07a0f490d8c68`**；脚本对新 zip 计算，读取本次 `plugin-darwin-arm64.zip.evidence.json` 取得 |
| sidecar | mode=release，platform=darwin/arm64，pluginVersion/helperVersion=0.1.3，archiveRoundTripVerified=true |
| 实际归档版本 | `unzip -p ... plugin.json` 实读 version=0.1.3、minAppVersion=0.1.8；`unzip -p ... bin/browser-session.app/Contents/Info.plist` 实读 CFBundleVersion/CFBundleShortVersionString 均0.1.3 |
| 源码安装 bin | `bin/browser-session.app/`，脚本 ownership 流程替换；`plutil -convert json -o - .../Info.plist` 实读两个 app version 均0.1.3 |
| identity / architecture | `com.chinnsenn.ytm-go.browser-session`；完整 app bundle，Mach-O thin arm64 |
| signature | **verified-adhoc**；`codesign -dv --verbose=4 bin/browser-session.app` 实读 flags=0x2(adhoc)、Signature=adhoc、TeamIdentifier=not set；不是 Developer ID，未公证 |
| CDHash | `4ffbccd0ace776f0c361aa7e95b8a2eaa2466518`；签名元数据实读 |
| 构建基线 | go1.27.4、MyGo v0.9.0 无 replace、sweetcookie v0.1.0 与原 helper-local replace；未修改/升级配置或依赖 |

本次构建脚本内的实际检查结果：

1. 最终签名后的原 bundle：`invalidRequest`、`unsupportedProtocol` 各一次，安全 error result + exit1。
2. zip 解包副本：同样两个 bad-request 各一次，安全 error result + exit1；合计**四个生产入口 probe**，未发送合法 signIn。
3. 原 bundle、归档解包副本、源码 bin 暂存副本均由脚本的严格签名验证返回 valid on disk / satisfies its Designated Requirement。
4. production provenance、无 symlink、执行位、完整归档内容/逐文件 hash 往返自动检查完成；archiveRoundTripVerified=true。未另行重复整套检查或 wide JS/Go suite。

构建后只读取本次 sidecar、zip manifest/app plist、源码安装 app plist、文件大小及签名描述元数据；元数据读取命令 exit0，没有再次构建或签名验证。实际 probe 与生成物证明**当前修复已进入新0.1.3包**，不是用户账户/实站验收：realBrowserCookieReadingVerified=false、notarized=false。未启动真实 GUI/Chrome，未读取 Cookie/Keychain、未操作权限或执行 account 请求，未提交、上传或发布。用户需用此新包替换现有安装，再由用户自行重试一次；尚不能声称其真实会话已恢复。

## 11. Profile Grid完整重建（0.1.3，darwin/arm64）

主控确认 Profile Grid 源码及 metadata/UI/race/native 合成证据稳定后放行。本轮没有重做这些研究或验证，仅实际执行一次完整 release 命令：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

**exit0，5.56秒**。MyGo 重新编译 darwin/arm64 并输出 `Built browser-session 0.1.3`，完整 app 与归档生成后，脚本完成签名、probes、归档往返和源码安装 bin ownership 替换，输出 `RELEASE PACKAGE`。保留此前所有构建记录与历史 hash，不提升版本、不手改 sidecar。

| 项目 | 本轮最终值 / 实读证据 |
| --- | --- |
| 新包 | `dist/release/plugin-darwin-arm64.zip` |
| bytes | **6,340,636**；`stat -f 'asset size: %z bytes' dist/release/plugin-darwin-arm64.zip` |
| SHA-256 | **`128cd23e80f30e57196358ebfc355c272f3afbd119d56fe502912cf065aba427`**；脚本生成的 sidecar 与实际 `shasum -a 256` 一致 |
| 完整源码安装 app | `bin/browser-session.app/`，由脚本 ownership 流程生成/替换 |
| 实际版本 | `unzip -p ... plugin.json` 实读0.1.3、minAppVersion=0.1.8；归档 app Info.plist 与 `plutil` 实读 bin app 的 CFBundleVersion/CFBundleShortVersionString 均0.1.3 |
| signature | **verified-adhoc**；脚本严格验证原 bundle、解包副本和源码 bin 暂存副本全部成功；非 Developer ID，未公证 |
| identity / build | `com.chinnsenn.ytm-go.browser-session`；darwin/arm64，go1.27.4、MyGo v0.9.0、sweetcookie v0.1.0，原 helper-local replace 校验通过 |
| archive proof | sidecar mode=release、archiveRoundTripVerified=true；无 symlink、执行位、production provenance、完整内容与逐文件 hash 往返由现有脚本自动验证 |

实际安全 probe 共**四次**：最终签名后的原生产 exe 与 zip 解包生产 exe，各运行一次 `invalidRequest` 和一次 `unsupportedProtocol`，全部得到安全 error result + **exit1**。未发送合法 signIn，未初始化 GUI 或读取浏览器 metadata/Cookie；没有额外 check-only、完整 JS/Go tests、GUI 或实站测试。

构建后只读取 sidecar、stat/zip SHA-256、归档 plugin/app 版本与 bin app plist；该元数据命令 exit0。未改源码、依赖、配置、版本、scripts、README、宿主/邻居，不提交、推送或发布。本包证明当前 Profile Grid 已完整重建，不是用户会话恢复证明；realBrowserCookieReadingVerified=false、notarized=false，未访问真实浏览器/Profile/Cookie/Keychain/账号或执行实际导入。

## 12. 记住Profile完整重建（0.1.4，darwin/arm64，protocol2）

主控read接受production/helper/schema/版本、protocol2 probe门槛及两处owner修复后的26项JS聚焦绿色后明确放行；native合成观察由另一worker独立收尾，本构建worker不等待或重跑其验证。实际只执行一次完整release：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

**exit0，6.60秒**。MyGo重新编译darwin/arm64，实际输出 `Built browser-session 0.1.4`；完整app最终签名、原bundle与归档解包副本的安全probes、逐文件归档往返，以及source bin ownership替换全部完成，输出 `RELEASE PACKAGE`。本次没有package-only或仅改sidecar，没有调整源码/scripts/config/版本或Go依赖。

| 项目 | 本次实际产物 / 证据 |
| --- | --- |
| 新完整zip | `dist/release/plugin-darwin-arm64.zip` |
| 完整安装app | `bin/browser-session.app/`，脚本ownership流程生成/替换 |
| size | **6,340,956 bytes**；构建后stat实读 |
| SHA-256 | **`879416b1a7a37d888d1b40dee912eb579ba436e494e2d70a59a0216d61cda21f`**；新zip实际shasum与脚本sidecar一致 |
| 归档plugin版本 | unzip -p实读plugin.json version=**0.1.4**、minAppVersion=0.1.8 |
| 归档与bin app版本 | unzip -p及plutil实读CFBundleVersion/CFBundleShortVersionString均**0.1.4** |
| signature | **verified-adhoc**；原app、解包副本、bin暂存副本严格验证均valid on disk / satisfies its Designated Requirement；非Developer ID、未公证 |
| identity / platform | `com.chinnsenn.ytm-go.browser-session`，darwin/arm64 |
| 构建基线 | go1.27.4、MyGo v0.9.0无replace、sweetcookie v0.1.0及原helper-local replace，脚本实际核验 |
| roundtrip | sidecar archiveRoundTripVerified=true；无symlink、执行位、production/runtime provenance、完整归档内容与逐文件hash往返自动检查通过 |

实际生产安全probe共**四次**：打包前最终签名exe与zip解包exe，各一次invalidRequest和一次unsupportedProtocol。四次均输出唯一安全**protocol2 error JSON + exit1**；现有`plugin-archive.go`的validateProbe仅接受json.Number("2")，构建通过即包含此响应版本验证。没有发送signIn/importSelected合法读取请求、不启动GUI或读取用户browser metadata/Cookie/Keychain。

构建后仅一个元数据batch实读stat/shasum、归档plugin/app plist、bin app plist，另read本次sidecar；命令exit0。sidecar mode=release、pluginVersion/helperVersion=0.1.4、signature=verified-adhoc、archiveRoundTripVerified=true、realBrowserCookieReadingVerified=false、notarized=false。没有check-only、重复JS/Go suite或真实浏览器/账号/权限验证，未提交、推送、上传或发布。

本节末尾追加并保留此前所有0.1.3/0.1.2历史hash；没有修改正在写的remembered-profile-evidence或其他worker文档。0.1.4完整新包已生成，不代表真人登录或真实长时间冷启动已恢复；七日跨VM仅是此前真实临时JSON＋合成fetch/fixture的消费者证明，用户会话仍需自行安装新包验证。

