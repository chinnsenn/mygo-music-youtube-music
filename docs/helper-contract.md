# 独立 browser-session helper 契约研究

研究与实施日期：2026-11-23。本文件保留v0.1.0原始风险证据；主控已明确允许原PLAN内的helper本地最小安全适配，不新增权限。当前入口/受限读取与合成进程证明见helper-evidence第8节。这不是用户授权本代理读取真实Cookie/Keychain、登录或确认权限。

主控已固定边界：stdout单JSON行≤64KiB，Cookie≤32KiB；helper从进程入口起总期限240秒（含输入、UI、读取和收尾），插件完整登录270秒（含账号校验），原版host signIn上限300秒。宿主0.1.8接口与路径能力依据同阶段只读报告`docs/host-contract.md`第2/3/5/6节，来源固定官方commit `2e269a9bbcb017be036e42dd2e506c1bd1391247`；可保持minAppVersion0.1.8。[HC1]

## 1. 决策与阻塞

**推荐窗口：`github.com/egoist/mygo v0.9.0` 的公开 `mygo` + `mygo/ui`，一个原生内容窗口，两个选择控件、打开/导入/取消按钮和状态文字。** 不使用 WebView、Bun、localhost 服务、宿主内部包、动画或额外产品功能。该版本公开 `examples/counter-native` 已用 `CGO_ENABLED=0` 编译通过；这是独立原生库可编译的证据，不是 helper、GUI 或读取已验证。[M1][M2]

**不能把 `sweetcookie v0.1.0` 描述为已经满足 PLAN 的严格安全契约。** 源码直接证明：

| 问题 | v0.1.0 的实际行为 | 对实施的影响 |
| --- | --- | --- |
| 目标/名称过滤 | SQLite 先按较宽的域候选读取，Chromium 逐行解密，最后 `Get` 才按 URL/名称/过期过滤；Safari 先解析整个 binarycookies | 「最终只返回白名单」可实现；「只读取/解密白名单」不能仅靠 `Options` 保证。[S2][S3][S4][S5] |
| 临时数据 | Chromium/Firefox 复制完整所选 DB、WAL、SHM 到磁盘，再读副本；Firefox Cookie 本身为明文 | 不能承诺 Cookie 全程不落临时磁盘或没有全站副本。若 PLAN 的全站临时导出禁令包含库内部快照，这是阻塞，不能静默豁免。[S4][S5][S6] |
| WAL 一致性 | 顺序复制三个文件，忽略 sidecar 复制错误；不是 SQLite 一致性 backup | 「包括必要 WAL、不能导入缺失/陈旧快照」未由库保证。[S4] |
| 未解密处理 | 行解密失败可被静默丢弃；Windows `v20` 直接返回 false，`sync.Once` 回调为空，无明确 app-bound 警告 | `err == nil`、有部分 Cookie 都不足以判成功；也不能把空结果准确区分为未登录/解密失败。[S2][S3][S7] |
| 来源隔离 | 短 Profile 名可能匹配多个 root；Firefox 默认容器和多个非默认容器同时返回 | 必须传精确绝对来源，不用短名；helper 只采用 Firefox 默认容器，不自动合并容器账号。[S3][S5][S8] |
| Safari Profile | 只认两个旧式文件位置，返回 `Source.Profile="Default"`，没有 Safari 17+ 命名 Profile 发现 | 不能宣称现代 Safari 多 Profile 已支持。[S6][B3] |

主控决定采用`helper/third_party/sweetcookie`的v0.1.0最小安全适配：require仍为v0.1.0，唯一replace指向该目录。原版Get风险不予豁免；必须在值读取/解密前筛选、结构化失败、禁止整DB磁盘复制，并保留原密码学。这个实施范围决定已经解除此前不必要的额外批准门槛，不代表用户曾授权实站凭据读取。

当前适配在唯一来源上使用只读原生SQLite事务与强制只读DB/WAL打开、readonly_shm映射；缺必要sidecar或无法只读恢复直接失败，不重写WAL解析、不用immutable=1伪装活动库。名称、域/host-only、path、expiry、Firefox默认容器/partition在取value/解密前筛选；目标解密行失败不返回部分成功。详细源码、原始版本及已运行证据见本地PATCHES.md和helper-evidence第8节。

## 2. 版本、独立模块与窗口

### 2.1 固定依赖与证据

| 依赖 | 固定版本及来源提交 | 下载校验 |
| --- | --- | --- |
| sweetcookie | `v0.1.0`；`13aa486754edf46a3985a5918023f1eba2fecec4` | module `h1:/ZwTUjljEAe899IwXKqaJCHHqFFgI9Q3dYsuWbfSMaU=`；go.mod `h1:hmfOwDHVLGpG4qu/92X2UIs9RMsMvOlBr9m+DAR0iTk=` |
| MyGo | `v0.9.0`；`4811a2869b5a66d2b7e21a9eb5993fcff544460b` | module `h1:zGeZTskZ7HNTrKdkh/uEX+OOg+7YTjFMNjiTdie7XU4=`；go.mod `h1:Hw9sxdSQ4tHuehHw5Q6alR1qTS8kgv3oSFxEejg+7qo=` |

建议 `helper/go.mod` 自己声明 module（例如当前 fork 路径加 `/helper`）、`go 1.27.3`，直接 require 上述两个版本，并声明 `tool github.com/egoist/mygo/cmd/mygo`。不引用父/邻居 go.mod，不用 `replace ../mygo-music`。MyGo v0.9.0 要求 Go ≥1.27.3；本机初始 Go 1.27.2，下载时 Go 自动选择了 1.27.4，编译命令显式用 1.27.4。sweetcookie 自身 go.mod 写 `go 1.25.0`、`toolchain go1.27.3`；实际依赖约束和与 MyGo 合并后的 MVS 结果仍应由 helper 的独立 go.sum 固定，不照抄它的最低行宣称只需 Go 1.25。[S1][M1]

### 2.2 窗口生命周期

建议使用公开 API：`mygo.App.SetName`、`App.WhenReady`、`mygo.NewWindow(WindowOptions{Content: ui.View(view)})`、`App.Run`、`Window.Update`、`Window.OnClose`、`App.OnBeforeQuit`、`App.Quit`。`Run` 在 main goroutine；窗口在 `WhenReady` 建立；阻塞读取在 goroutine；UI 状态只在主线程修改，后台通过 `Window.Update` 回写，并检查该请求是否已终结。helper必须直接是host.spawn登记的那个子进程，不用open启动另一个helper、不re-exec脱离登记、不派生常驻helper；最后窗口关闭时默认退出，不注册让macOS保持常驻的OnWindowAllClosed。[M2][M3][M4][HC1]

选择以不可重复的 ID 为 value、展示名称为 label。最简单是 `ui.Select` 配唯一且可区分的展示标签；若使用 `ui.SelectBase`，value 直接用 Profile ID，而不是仅用同名 `Name`。浏览器选择改变后清除旧 Profile 选择。按钮：

- **在浏览器中登录**：仅 `CanLaunchSelectedProfile=true` 可用；不可保证时禁用并显示原因；不自动打开默认浏览器。
- **导入会话**：仅有效选择且未 busy 可用；这是唯一触发 Cookie 读取的授权动作；不在窗口创建、预选或选项改变时读取。
- **取消**：始终可用；Esc 先由打开的 Select popup 消费，再由窗口处理取消；关闭、Cmd+Q 等也取消尚未终结的请求。

读取错误是本次导入的终态，返回 `error` 并结束 helper；用户再次发起登录才能重新选择/导入。打开浏览器失败可在窗口展示安全错误、仍允许导入现存会话；不能更换浏览器兜底。浏览器进程不是 helper 的可取消任务，不因 helper 退出关闭用户浏览器。[PLAN §4.1][M3][M5]

### 2.3 自己的打包身份

建议 `helper/mygo.json`：`name` 与 `slug` 均为 `browser-session`，`identifier` 为发布者自有且稳定的 reverse-DNS（建议 `com.chinnsenn.ytm-go.browser-session`，需主控最终固定），`version` 与 helper 发布版本一致，`linux.webview=false`、`linux.formats=[]`。不设置 URL scheme、登录启动、单实例、updater、宿主数据目录；不复用宿主 bundle identifier。固定 name 才能自然得到计划中的 `.app/Contents/MacOS/browser-session` 和 Windows exe 文件名。[M6][M7]

CLI 将自己的 `packageIdentifier`/name/version 链接进二进制；没有公开 `SetIdentifier` 调用的必要。macOS 保留完整且无symlink的 `.app`，所有布局整理必须在最终签名前完成，签名后不改bundle；签名/公证在macOS发布机完成，验证最终归档及实际安装副本的签名。0.1.8安装器拒绝zip/folder symlink，不可用链接缩小或共享bundle。库以PATH名`security`寻址取得Keychain密码，生产应限定到系统程序；不能保证系统权限弹窗一定以helper显示名呈现，helper有签名不等于第三方浏览器Keychain已授权。[M7][S9][HC1]

## 3. sweetcookie 的精确安全语义

### 3.1 固定 Options

单次调用建议设置如下，`selectedStore` 必须来自 helper 内部发现结果，而非 stdin 提供的任意路径：

```go
sweetcookie.Options{
    URL: "https://music.youtube.com/",
    Names: []string{
        "SID", "HSID", "SSID", "APISID", "SAPISID", "LOGIN_INFO",
        "__Secure-1PSID", "__Secure-3PSID",
        "__Secure-1PAPISID", "__Secure-3PAPISID",
        "__Secure-1PSIDTS", "__Secure-3PSIDTS",
    },
    Browsers: []sweetcookie.Browser{selectedBrowser},
    Profiles: map[sweetcookie.Browser]string{selectedBrowser: selectedStore},
    Mode: sweetcookie.ModeFirst,
    Timeout: 60 * time.Second,
    IncludeExpired: false,
    AllowAllHosts: false,
    Debug: false,
}
```

`Origins`/`Inline` 为空；不要调用默认 `Get(ctx, Options{})`，空 Browsers 使用九浏览器列表且空 Mode 为 merge。`ModeFirst` 不是单 Profile 保证，真正隔离来自单 browser + 精确来源。`Profiles` 支持 Chromium Profile 名、目录或 DB；Firefox 名、目录或 cookies.sqlite；Safari 精确 binarycookies 文件。这不是公开元数据枚举 API。[S1][S2]

旧参考 `../mygo-cloudmusic/internal/app/platform/ytmusic/browser.go:readChromeCookie` 固定同一 URL/十二名称、Chrome 和一个短 Profile 名；`cookieHeader` 只忽略空值。新 helper 可沿用白名单，不沿用它的跨 Profile 自动刷新、`backend.ParseCookieHeaders` 内部包、字符串错误直传和「手动粘贴」说明。[R1]

### 3.2 URL、过期、重复和来源

`filterCookies` 逐条检查名称、过期、scheme/domain/path。过期判断是 `Expires.Before(time.Now())`，不是 `<=`；helper 序列化前再以统一 now 排除 `!Expires.After(now)`，避免临界与耗时后到期。Chromium `expires_utc==0`、Firefox expiry≤0、Safari expiration==0 映射无 expiry；Chromium 转换失败也成为无 expiry，异常时间可能溢出。严格异常有效期识别需要原始元数据，不能只凭返回指针。[S3][S5][S6][S10]

**域匹配有重要缺失**：三个读取器移除域前导点，Cookie 类型没有 HostOnly。`hostMatchesCookieDomain` 对 `youtube.com` 和 `.youtube.com` 都使用相同 suffix 规则；因此不能准确排除本应 host-only 的父域 Cookie。SQL `host_key LIKE %.youtube.com` 还会取到目标域以外的子域，但最终 URL 过滤通常排除它们；这是最终过滤，不是解密前过滤。严格 RFC 域语义需保留原始 host-only 元数据，结果本身无法恢复。[S3][S4][S5][S6]

`dedupeCookies` 按 name/domain/path/container 去重，保留第一条；不保证仅一 browser/profile。Chromium SQL 按 expiry DESC，调用多个 store 时可能将它们混合；短名覆盖可匹配 stable/beta/dev 多根。必须指定绝对 Profile 目录（Chromium 会优先 `Network/Cookies`，然后 `Cookies`，只选第一个），或指定一个绝对 DB；来源失效时不能退回其他来源。[S3][S8]

当前helper校验来源与唯一DB一致、十二名称/有效期/合法Cookie值、同名冲突和输出上限。成功签名材料仅接受原插件消费的`__Secure-3PAPISID`或`SAPISID`之一；`1P-only`明确cookieUnavailable，1P其它Cookie仍可作为白名单成员返回，不扩大hashscheme。候选账号仍由插件验证，helper不访问账号接口、不写storage。

原版v0.1.0只提取Firefox userContextId。当前本地适配在取value前限制originAttributes为空或默认userContextId=0，并排除partition标记；已知schema缺partition元数据则失败。Chromium在受支持schema上以空top_frame_site_key判未分区，不以has_cross_site_ancestor=0作为导入条件；非空top_frame_site_key无论ancestor位为0或1都在取value/encrypted_value前排除。Firefox<=15使用秒，16/17使用毫秒，依据Mozilla升级case15的expiry*=1000；未来未知schema拒绝，详见PATCHES与helper-evidence。

Chromium官方固定提交`5cb0fce6746acfc926045c45b23d811d479c49b9`的[CookiePartitionKey::Serialize/FromStorage](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_partition_key.cc?format=HTML#114)明确：未分区序列化为`('',true)`，空site装载时忽略ancestor位。因此旧fixture把`top='' / cross=1`当无效的预期已纠正为真正非空partition负例；新增唯一签名行的加密Get与公共DiscoverProfiles→ImportSession回归，不用cross=0材料兜底。该修正不改变crypto/OS拒绝、schema范围、来源/域/path/expiry或签名材料要求；红绿与race合成证据见[cookie-import-fix.md](cookie-import-fix.md)，用户实站仍未验证。

### 3.3 错误与未解密

`Get` 只有 origin 配置错误等直接返回 error。数据库/Keychain/浏览器错误普遍变成 `Result.Warnings` 后返回 nil；某些错误甚至没有 warning：Firefox snapshot 复制失败直接 continue；Chromium 单行解密 false 直接 continue。Windows `v20` 没有 warning。不能用 `err == nil` 判成功，也不能把 warnings 原文拼入用户消息/日志（可能含真实路径、权限工具输出）。[S2][S3][S5][S7]

当前本地适配没有warning/partial成功：目标行无法读取或解密立即失败；未知prefix/v20为unsupportedEncryption，host绑定/坏值为cookieUnavailable。仅真实权限错误使用permissionDenied；缺系统工具使用keyringUnavailable（固定安全英文/中文消息），未知工具退出不假定用户拒绝。结果/日志不包含原始错误路径或凭据。

macOS 解密路径给 `chromiumDecryptAESCBC` 的 `treatUnknownPrefixAsPlaintext=true`：没有 `v##` 前缀的 encrypted_value 被当作明文；公开测试 `TestGet_ChromiumFamily_ExplicitDB` 明确期望 `[]byte("plaintext")` 可返回。`hasChromiumVersionPrefix` 接受任意 `v`+两个数字，CBC hash stripping 只按 metaVersion≥24 切掉32字节，不验证 host hash；UTF-8 检查和去控制前缀不能证明是正确解密。必须审视是否允许这一库行为，不能宣称「未解密绝不会伪装成功」。不要在 helper 重写 AES/PBKDF2/DPAPI 来掩盖。[S10][S11]

### 3.4 平台保护与取消

| 平台 | v0.1.0 源码保证/限制 | helper 要求 |
| --- | --- | --- |
| macOS | 按 vendor service/account 调用 `security find-generic-password -w -a … -s …`；CBC/PBKDF2；权限失败为 warning；没有 Safari TCC 自动处理 | 用户确认授权；拒绝则失败；不调用权限设置命令。生产约束 PATH 确保用系统 security，不继承测试假程序。[S9] |
| Linux | gnome：先 `go-keyring.Get`，再 `secret-tool`；KDE：dbus-send/kwallet-query；basic 和 v10 使用 peanuts/空 key；v11 可退空 key；keyring 失败为 warning | 不更改浏览器 password-store、不设 basic 绕过；缺工具/keyring 说明限制；不能把 CBC 试空 key成功当权限已获批准。[S12] |
| Windows | 从所选 root 的 Local State 取 `os_crypt.encrypted_key`，DPAPI 解32字节 master key，旧 DPAPI/AES-GCM；v20 不支持；CryptUnprotectData 使用 UI_FORBIDDEN | 不调用浏览器服务冒充、不注入/提权、不改加密策略；需 Windows 同一用户实机；app-bound 失败不是交叉编译可解决。[S7] |

Safe Storage service/account 均由 `chromium_vendor.go:chromiumVendorForBrowser` 固定：Chrome、Chromium、Microsoft Edge、Brave、Arc、Vivaldi、Opera 对应同名前缀的 `… Safe Storage`，account 为对应品牌名，Brave 为 `Brave`。不能拿 Chrome key 解其他浏览器。Linux 的真实发行版 keyring 匹配是否吻合仍未验证。[S13]

生产 helper 应清除当前九浏览器对应 `GOOKIE_*_SAFE_STORAGE_PASSWORD`，避免继承库的测试 escape hatch；不输出这些环境变量。也需清除 `MYGO_GENERATE`（可令 App.Run 不启动窗口）、其他确定会改变测试/读取模式的 MYGO/GOOKIE 开关；保留真实桌面和 keyring 必需环境，不用整份空 env 导致 DBus 失效。固定的读取/打开 URL不能由 stdin 覆盖。[S14][M4]

原版工具ctx未传播。当前权限命令继承父ctx并等待清理，保留固定60秒读取上限和240秒请求期限；为管道关闭/Wait预留250毫秒而不延长期限。Get取消优先返回ctx错误；窗口取消失效迟到结果。正常取消/截止的合成权限子进程已验证被收尾；不把宿主强杀等未验证行为称为递归进程清理。

### 3.5 SQLite 快照与磁盘

原 DB 通过 os.Open 复制，不由库写原文件；临时目录 MkdirTemp 默认0700，内部 os.Create 的文件为0666再受 umask影响，不等于文件显式0600。原始 DB/WAL/SHM 复制顺序没有锁/版本一致性保障；sidecar 错误忽略；snapshot DSN 为 `file:<path>?mode=ro`，无 immutable。正常路径 defer RemoveAll；kill/crash 可残留完整 Cookie 副本。SQLite URI路径包含特殊字符也必须覆盖。[S4][S15]

当前不产生全站磁盘快照：原生SQLite只读事务使用本地VFS强制DB/WAL READONLY并禁止CREATE/DELETE，Unix readonly_shm=1不创建/写SHM；缺必要sidecar/恢复失败直接databaseUnreadable。Windows native SHM虽然支持只读映射，但OPEN_ALWAYS可能创建文件，因此明确拒绝Windows WAL（含VFS开WAL时的二次拒绝），无WAL来源保留；root WAL也拒绝以避开原生fchown。没有immutable=1、checkpoint、关闭浏览器或忽略WAL的分支。

## 4. 九种浏览器、Profile 与启动

本节的「平台」指 v0.1.0 默认 root mapping/源码候选，不指真实会话支持；**所有浏览器读取与指定 Profile 启动均未实机验证**。本机只做应用目录/Info.plist 元数据检查：发现 Chrome 157.0.8103.80、Firefox 158.0.1、Safari 26.6.2；在检查的固定 /Applications 候选位置未发现其他六款，不代表它们在用户自定义位置一定没安装。没有读 Profile 元数据或 Cookie DB。

缩写：`AS=~/Library/Application Support`；`X=有效绝对 XDG_CONFIG_HOME，否则 ~/.config`；`L=%LOCALAPPDATA%`；`R=%APPDATA%`。[S16]

| 浏览器 | macOS 默认 root | Linux 默认 root | Windows 默认 root | 指定 Profile 打开 |
| --- | --- | --- | --- | --- |
| Chrome | `AS/Google/Chrome` | `X/google-chrome`，库另列 beta/unstable | `L/Google/Chrome/User Data` | darwin真实临时Profile实机验证通过；仅真实com.google.Chrome bundle发现传入LaunchVerified，其他OS未验证禁用 |
| Chromium | `AS/Chromium` | `X/chromium` | `L/Chromium/User Data` | 同上；发行版 wrapper、Snap例外未验证 |
| Edge | `AS/Microsoft Edge` | `X/microsoft-edge`，库另列 beta/dev | `L/Microsoft/Edge/User Data` | 同上；品牌继承行为未实测 |
| Brave | `AS/BraveSoftware/Brave-Browser` | `X/BraveSoftware/Brave-Browser` 或 `X/brave-browser` | `L/BraveSoftware/Brave-Browser/User Data` | 同上 |
| Arc | `AS/Arc/User Data` | 库返回nil；不展示Linux选项 | `L/Packages/TheBrowserCompany.Arc_ttt1ap7aakyb4/LocalCache/Local/Arc/User Data` | 默认禁用；未找到已核实的公开指定Profile启动契约，不能假用Chrome flags |
| Vivaldi | `AS/Vivaldi` | `X/vivaldi` | `L/Vivaldi/User Data` | Chromium args候选，未实测 |
| Opera | `AS/com.operasoftware.Opera` | `X/opera` | `R/Opera Software/Opera Stable` 或 `Opera GX Stable` | 默认禁用待root布局/启动验证；不能虚构Default目录 |
| Firefox | `AS/Firefox` | `~/.mozilla/firefox`；Snap/Flatpak/XDG候选见下 | `R/Mozilla/Firefox` | `--profile <绝对目录> <固定URL>`候选；版本/已有进程行为需实测 |
| Safari | 仅两项Cookies.binarycookies候选，不是Chromium root | 不支持 | 不支持 | 禁用：系统外链默认最近使用Profile，并非刚选Profile |

Chrome、Chromium、Edge、Brave、Vivaldi 的平台 root见 `chromium_paths_{darwin,linux,windows}.go`；Arc、Opera列也来源同文件。Firefox见 `firefox_paths_*.go`；Safari受 `darwin && !ios` build tag约束。[S16][S17]

### 4.1 发现元数据与稳定身份

建议每个发现结果包含：`BrowserID`、`InstallationID`（区分渠道/安装）、`ProfileID`、展示名、绝对 ProfileDir、UserDataDir、唯一 StorePath、Executable/Bundle身份、`CanImport`、`CanLaunchSelectedProfile`及安全原因。ID建议 browser+安装root+Profile路径的规范化材料做SHA-256十六进制；不得用name/email做身份、不得将原始路径作为stdout的Profile字段。路径换位置时视为新来源，不猜旧ID；解析符号链接后维持唯一身份并限制在发现结果范围。

Chromium：只读 `Local State` 的 `profile.info_cache`、`profile.last_used` 与安装元数据；扫描直接子目录补充缓存遗漏的 Profile；Stat `Network/Cookies`/`Cookies`确认存在，不打开内容、不为了邮箱解密、不看 os_crypt 密钥。旧参考只有当info_cache没有任何可用项才扫描，因此遗漏部分不在cache的Profile；`hasCookieDB`仅检查直接Cookies，漏Network/Cookies，不能照搬。[R1][R2][S3]

仅显示已找到的浏览器安装；安装存在但没有可用Profile时给说明，不显示伪造空Profile。Stat通过不表示真实可读/TCC获批，CanImport可表示有候选来源，读取权限只在点击导入后判断。Chrome beta/dev必须绑定对应可执行安装，不把beta的数据交stable启动；研究不新增渠道产品功能。Linux `CHROME_CONFIG_HOME`/`CHROME_USER_DATA_DIR`由Chromium文档支持，但库roots没有完全遵循；无安装/元数据证据不扫描任意自定义位置。[B1][S16]

Windows Arc安装发现使用公开当前用户AppModel API `GetPackagesByPackageFamily(arcPackageFamily)`与`GetPackagePathByFullName`；只查Arc家族，读包内AppxManifest.xml的Application Executable并限制在包root、Stat目标文件。它不是从User Data存在猜安装，不猜Arc.exe、不启动包；不可读安装元数据给安全UI说明。纯manifest/越界回归通过，Windows API只做交叉编译，未实机运行；Arc启动按钮仍禁用。

Opera允许Profile位于root；原v0.1.0由DB路径推断Local State的限制仍保留作风险证据。当前本地Options显式传入所选UserDataDir，不再猜父目录；该改动不代表Windows/Linux Opera已实机验证，指定Profile启动仍禁用。

Firefox：读 `profiles.ini` 的 `Profile*` section、Name/Path/IsRelative，结合安装/默认标记用于预选，不改文件、不创建Profile。允许ini列出的合法绝对路径；相对路径必须规范化并防止越界。库Windows root为R/Mozilla/Firefox；Linux另认 `~/snap/firefox/common/.mozilla/firefox`、`~/.var/app/org.mozilla.firefox/.mozilla/firefox`、`X/mozilla/firefox`。同名/同basename来自不同root不能合并；传精确绝对目录/cookies.sqlite；可读containers.json元数据但不增加容器选择功能。[S5][S17]

Safari：只可发现库已知的 `~/Library/Containers/com.apple.Safari/Data/Library/Cookies/Cookies.binarycookies` 或 `~/Library/Cookies/Cookies.binarycookies`，选择一个明确来源，不让默认Get合并两个文件。默认条目称「Safari 默认存储（命名Profile未验证）」而非声称它就是用户当前Personal Profile；库返回Default不构成真实Profile身份依据。Safari17+有相互隔离的命名Profile，库不枚举其现代存储。未证明所选默认存储映射时不能宣称Safari多Profile完成。[S6][B3]

### 4.2 启动边界

对已验证支持Chromium flags的浏览器，构造固定参数数组：`["--user-data-dir="+root, "--profile-directory="+profileDirBase, "https://music.youtube.com/"]`。可加入经对应版本验证的 `--ignore-profile-directory-if-not-exists`，但不能依赖它后退默认Profile；失效路径在启动前重新检查。Chromium147源码 `kProfileDirectory`明确选择第一个browser的profile目录；user_data_dir文档说明部分派生构建不实现该覆盖，所以继承Chromium不等于每款浏览器保证。[B1][B2]

macOS按已发现bundle/CFBundleExecutable调用真正可执行文件，参数不经过shell；Linux/Windows固定已发现exe/可信wrapper。浏览器stdout/stderr与helper protocol隔离，绝不继承helper stdout、stdin；打开后不等整款浏览器退出，不使用helper取消ctx去杀用户浏览器。系统启动或宿主子进程清理是否连带杀浏览器是独立验收风险，不能只检视args宣称通过。打不开指定Profile就禁用按钮并允许用户手动在浏览器打开对应Profile，然后返回导入。[PLAN §4.1]

Firefox140 ESR源码支持 `--profile <path>`、`-P <name>`；**`--no-remote`在所读revision已不支持并被strip**，不能照旧博客通用添加。remoting以完整Profile路径寻址，但还保留旧版name fallback；`--new-instance`禁止remote可能遇Profile锁。默认建议直接 `--profile <绝对目录> <URL>`；实际Firefox158及各平台已有进程/同名Profile行为未验证，不能宣称保证或自行加更强启动参数。[B4]

Arc官方检索摘要说明Profiles适用macOS/Windows且隔离登录/Cookie；原页面403，不足以证明flags/Windows安装入口。保持打开按钮禁用，有来源的导入另受解密支持限制。Safari外链默认最近Profile，且站点已在别Profile打开时可覆盖指定外链偏好；禁止改Safari站点映射/Focus或调用GUI自动切Profile。[B3][B5]

## 5. stdin/stdout `protocol:1` 精确建议

这是对PLAN协议的收紧建议；字段不增加网站/路径/密码参数。

### 5.1 请求

UTF-8 JSON对象，单行，以LF结束，之后closeStdin。唯一允许：

```json
{"protocol":1,"operation":"signIn","language":"zh-CN"}
```

`protocol`必须整数1，operation精确signIn，language为`zh-CN`或`en`；三项必填。未知字段/重复键、类型错误、未知版本、空输入、第二个JSON对象、尾部非空字符都明确error，不兼容别名。允许末尾JSON空白。建议输入总上限4096字节、首请求截止5秒；总请求期限已由主控固定为进程入口起240秒，输入阶段也计入，不能再用10分钟或每次点击重置期限。解析完成并确认EOF才启动GUI。合法请求后的EOF是正常closeStdin，不是取消；没完整请求的EOF/读错误才是输入异常。插件270秒期限还覆盖账号校验，短于host300秒。[PLAN §3][HC1]

### 5.2 结果：三者互斥

成功：

```json
{"protocol":1,"status":"ok","cookie":"<仅内存中的合成或运行时凭据>","browser":"firefox","profile":"<64位小写十六进制来源ID>"}
```

取消：

```json
{"protocol":1,"status":"cancelled"}
```

错误：

```json
{"protocol":1,"status":"error","code":"permissionDenied","message":"未获系统权限，无法读取所选浏览器会话。"}
```

成功只允许五字段，Cookie非空且≤32768字节、browser为九项固定slug（chrome/chromium/edge/brave/arc/vivaldi/opera/firefox/safari）、profile为稳定ID；取消只允许两字段；错误只允许五字段且不带cookie/browser/profile。message为安全本地化文本≤512UTF-8字节，code为固定enum。结果总长度含LF≤65536字节，stdout恰好一行JSON+LF+EOF，禁止前后空行、第二结果、日志。正常ok/cancelled退出0；有完整error退出1；任意其他status/exit组合插件视为协议/进程错误。

建议error codes：`unsupportedProtocol`、`invalidRequest`、`unsupportedPlatform`、`noProfiles`、`permissionDenied`、`databaseUnreadable`、`unsupportedEncryption`、`cookieUnavailable`、`ambiguousCookies`、`timeout`、`inputClosed`、`uiUnavailable`、`internalError`。仅使用有证据的细分类；不要通过库warning原文猜权限。关闭/取消是cancelled；到截止是timeout，不伪装用户取消。程序崩溃/kill/缺结果由插件报告process failure，helper不能在已经死后补cancelled。

stderr仅允许安全代码/阶段/浏览器slug等诊断，建议≤4096字节，不写Cookie、密钥、原始warning/异常、完整来源路径、个人邮箱或环境dump；浏览器/permission子进程输出不得混进协议。0.1.8把helper每次stderr写入宿主logger，并额外保留末尾8KiB供errorOutput；事后JS脱敏无效，必须在产生时即安全。一般库log默认stderr，最终bundle启动输出也必须实测。Windows GUI subsystem是否保留host.spawn传入的管道需要真实进程验证。[M7][S2][HC1]

### 5.3 生命周期与并发

helper一次请求，一次终态；建议main负责最终序列化，UI/读取任务只产生类型化结果，不自行写stdout。终态以单个同步机制（main-owned状态或once）提交；取消/timeout失效generation后，读任务即使迟到也不能覆盖或再次输出。输入坏请求不初始化MyGo；App.Run失败映射uiUnavailable。进程入口建立240秒总期限，给OS工具调用分配剩余时间内的上限并预留收尾；Options.Timeout不能替代它。Go-keyring/文件copy不响应父ctx的限制必须明示和验证，不允许通过另一个常驻helper规避直接子进程生命周期。

插件负责验证大小、JSON/字段互斥、version、exit组合、EOF、期限；host.spawn同步返回进程对象，保存且仅创建一次`wait()` Promise并共享。持续readLine到null（空行不是EOF），再收敛唯一wait结果；不能拿到一行就保存，也不能在timer/finally/取消处重复wait。使用第3节三个固定相对helper路径即可，0.1.8自己基于host.dir规范化并授权；不必拼开发机绝对路径。新signIn/signOut是实际JS取消入口；停用/退出没有JS回调，由host结束VM并Kill登记的直接helper；host不递归杀后代，也不保证崩溃清理。关闭signInPrompt没有事件，不能假称同步取消。旧会话直到候选account成功才提交；cancelled在signIn应抛安全Error，不能return null/undefined走空账号成功路径。[PLAN §3、§4.2][HC1]

## 6. 实施范围与职责

所有实现位于当前仓库；不加GEB契约头/地图，不修改本研究之外邻居。建议按职责拆分，不先搭通用框架：

| 文件/目录 | 职责 |
| --- | --- |
| `helper/go.mod`, `go.sum`, `mygo.json` | 两个公开固定依赖、自己的bundle身份与纯原生打包 |
| `helper/cmd/browser-session/main.go`、`runtime.go`、`protocol*.go` | 单次生产入口、stdin/单结果/截止、原生UI编排及真实Go测试进程；入口不接受测试环境开关 |
| `helper/browser*.go` | 公共来源模型、平台安装发现、Arc AppModel与manifest元数据、稳定ID/路径上下文、已验证Chrome启动能力 |
| `helper/launch.go`, `launch_test.go` | 固定URL、精确exe/args、浏览器管道隔离与非受控生命周期 |
| `helper/cookies*.go`、`helper/third_party/sweetcookie` | 唯一来源受限读取、原v0.1.0密码学的最小安全适配、只读VFS和行为测试；无整DB磁盘快照 |
| `helper/window.go`, `window_test.go` | 一个MyGo原生视图、选择/打开/导入/取消、忙状态和迟到更新拒绝 |
| `scripts/build-helper.sh`, `scripts/build-helper.ps1`；发布生成`bin/browser-session.app/**`、`bin/browser-session`、`bin/browser-session.exe` | 仅构建/打包helper；无symlink，最终布局后签名，签后不改；bin为构建资产不提交本机DB/缓存；不安装独立产品 |

主控另处理PLAN既定`index.js`、`plugin.json`、`locales/zh-CN.json`、`README.md`和插件登录测试，本worker不修改它们或宿主。minAppVersion可保持0.1.8，具体相对process路径已核实；依赖MVS、helper缺失提示、单次wait和完整平台包留到集成实现/运行验证。当前manifest为0.1.1/minAppVersion0.1.8，只列ffmpeg/yt-dlp，PLAN为开始时已有未跟踪文件。[HC1]

## 7. 完整实现需要的验证证据（本阶段未运行）

### 7.1 离线Go与窗口

实施后在helper独立module运行 `go test ./...`，随后支持race的平台运行 `go test -race ./...`。新安全/取消回归应先红再修，不改弱旧测试。fixture全部合成，不复制用户DB/Cookie。现有邻居fixture只读参考：TestDiscoverChromeProfiles、WithoutState、TestCookieHeader、TestChromeImportError；session tests说明账号隔离与旋转，但其自动续期不是新helper产品行为。[R2][R3]

必须覆盖：

1. 元数据发现不调用Cookie读取/Keychain；同名跨浏览器/安装/Profile隔离；Network/Cookies优先、cache部分遗漏、Opera root级、Firefox绝对/相对ini、特殊字符路径；来源消失不得改选另一账号。
2. URL域/path/secure/host-only、十二名称、临界/异常过期、重复签名、CRLF/header注入、Firefox容器与partition、encrypted未知前缀/v20/坏UTF-8/错误CBC/partial decrypt。只断言最终没有异站Cookie不能证明解密前白名单；需要读取/解密边界证据。
3. WAL中未checkpoint的最新Cookie必须可读；必要WAL不可读、复制中变动/截断必须失败；原DB/WAL内容不变；正常/取消/timeout/强杀临时副本与外部子进程清理；不要只检查主DB快照。
4. `ui.NewTester`在真实view里点击两个选择控件、键盘选项、打开、导入、取消；核对所选来源传给读取；禁用打开不产生启动；busy重复点击不多读；取消后回传不产生ok。运行拟定 `go test ./... -run 'TestWindow' -count=100`，再配合race；窗口测试不sleep等待绘制。[M8]
5. 真子进程协议：valid请求+closeStdin、坏JSON/未知版本/重复键/超限/输入断开、ok/cancelled/error、崩溃/无结果/双结果/非0异常退出、timeout/kill和readLine+wait收敛；synthetic成功由真正fixture读取路径产生，不以无操作替身冒充完整helper进程。

GUI测试单独受控运行：每平台反复启动最终helper包，使用真实选择、Tab/Enter/Esc/取消/关闭/quit，检查UI仍响应、process退出、无窗口/permission工具遗留、无多行stdout。Cookie研究阶段不启动GUI；离线`ui.NewTester`也不等于真实GUI、辅助进程或宿主完整登录验收。

### 7.2 构建与发布

建议实施后构建命令（未执行，不代表已有helper）：

```sh
cd helper
GOTOOLCHAIN=go1.27.4 go mod download
GOTOOLCHAIN=go1.27.4 go test ./...
GOTOOLCHAIN=go1.27.4 go test -race ./...
GOTOOLCHAIN=go1.27.4 go tool mygo build -platform darwin/arm64 -skip-dmg
GOTOOLCHAIN=go1.27.4 go tool mygo build -platform linux/amd64,linux/arm64
GOTOOLCHAIN=go1.27.4 go tool mygo build -platform windows/amd64,windows/arm64 -skip-installer
```

MyGo默认CGO_ENABLED=0，SQLite为modernc pure Go；生产构建不需Bun、Python、WebView。Linux运行需GTK3和真实桌面；纯native配置不需WebKitGTK，keyring和secret-tool/KWallet是Cookie解密的另一层运行要求。Windows原生内容窗口不需WebView2；需要Windows10/11实机检查GUI子系统pipes、用户DPAPI和浏览器版本。race依Go工具链各平台支持与cgo/compiler要求安排原生runner，不拿CGO_ENABLED=0交叉race冒充可运行。[M1][M6][M7][S1]

macOS签名、公证/验证必须在macOS完成；Windows不交付NSIS安装器，helper是插件包内exe；Linux不安装系统deb/rpm。完整plugin资产必须有计划三个bin路径，Windows/Linux可执行文件和必要资源齐全，macOS整个app不只Mach-O。最终bundle无symlink、签后不能改；归档保留Unix执行位，再在原版host安装副本验证启动/签名。0.1.8具体相对路径能力已由host-contract核实，minAppVersion保持；Scanner最大64MiB但本协议仍限制单JSON行64KiB，插件不能声称阻止宿主先行分配。实际完整平台包/GUI/登录未验证。[HC1]

### 7.3 真实平台/用户验收

Chrome、一个非Chrome Chromium浏览器、Firefox、Safari分别记录OS、浏览器版本、Profile来源、Keychain/TCC由用户确认的结果、只读读取与account验证、曲库/喜欢列表、至少一首播放、退出/重导入。缺少浏览器不安装，记未验证。Windows/Linux实机缺失记未验证；编译成功只是build证据。指定Profile按钮需双Profile的真实浏览器窗口路径/身份验证、浏览器已运行/关闭两种情形，不能只断言args，也不需研究阶段替用户登录。

## 8. 实际调查命令与结果

实际执行的shell调查（其余为read工具读取本地源码/公开文档和web_search，不执行程序）：

```sh
pwd; git status --short; ls -la
go version; go env GOMODCACHE GOPATH GOPROXY
ls -la ../mygo-cloudmusic/internal/app/platform/ytmusic
go mod download -json github.com/steipete/sweetcookie@v0.1.0
go mod download -json github.com/egoist/mygo@v0.9.0
# cwd为公开MyGo v0.9.0缓存中的examples/counter-native，不是宿主
GOTOOLCHAIN=go1.27.4 CGO_ENABLED=0 go build -mod=readonly -o /dev/null .
```

结果：初始仓库仅显示`?? PLAN.md`；两依赖下载成功并取得上表commit/sums；公开native example编译exit0（8.50秒），没有生成仓库二进制/启动应用。Go依赖/工具链缓存下载属于本任务允许的调查副作用，不是全局配置修改。

源码搜索使用 `rg -n` 定位Options/Profiles、snapshot/WAL、keyring/v20、MyGo生命周期/配置/测试符号；相关实际文件如 `chromium_read.go`、`chromium_sqlite.go`、`chromium_read_test.go`、`filter_test.go`、`firefox_test.go`、`coverage_more_test.go`、`app.go`、`content.go`、`window.go`、`cmd/mygo/{config,build,deb}.go`、`docs/ui/{README,testing,select}.md`。部分宽搜索输出折叠，后续改为已知文件直接读取；两次搜索含不存在的`internal/cocoa`/`docs/ui/widgets.md`/`ui/view.go`，exit2，不算验证成功。一次grep工具对已存在Options/Profiles返回空，已执行：

```sh
report_issue 'grep: returned no matches for Options/Profiles in known sweetcookie Go sources; direct source reads required'
```

工具返回「Noted, thanks!」；结论依据后续直接源码读取，不依据空grep。

公开Chromium源码通过下列读取（curl无cookie参数，无用户会话）：

```sh
curl -fsSL 'https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/chrome/common/chrome_switches.cc?format=TEXT' | base64 --decode | rg -n -A 4 -B 4 'kProfileDirectory|kUserDataDir'
curl -fsSL 'https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/docs/user_data_dir.md?format=TEXT' | base64 --decode | sed -n '1,145p'
curl -fsSL 'https://searchfox.org/firefox-esr140/source/toolkit/xre/nsAppRunner.cpp?raw=1' | rg -n -A 8 -B 8 'CheckArg\("profile"|CheckArg\("no-remote"|no-remote|profile path|profile.*<path>'
```

Chromium输出有kProfileDirectory/ignore-if-missing/user-data-dir原文；Searchfox的raw=1仍返回HTML，之后用curl+Python标准库提取源码行，只采信可读的相关符号/注释。Firefox来源revision短标记02f6079d，所见行2170–2178、3053–3065、4453–4465、5025–5067，不把HTML外观断言当测试。

只枚举了 `/Applications` 并对九种固定bundle候选及`/System/Applications/Safari.app`存在项执行：

```sh
/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$bundle/Contents/Info.plist"
/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$bundle/Contents/Info.plist"
/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$bundle/Contents/Info.plist"
```

找到Chrome/Firefox/Safari上述版本与公开bundle executable；没有读取其用户数据。Arc文档read403；Mozilla支持文档read返回Client Challenge；没有尝试用户浏览器/登录会话绕过。**未运行任何helper/宿主/旧邻居测试、GUI、跨平台构建、真实Cookie读取或账号验证。**

## 9. 一手来源索引

源码版本前缀固定：

- **S**：<https://github.com/steipete/sweetcookie/tree/v0.1.0>，commit `13aa486754edf46a3985a5918023f1eba2fecec4`；本地缓存`/Users/chinnsenn/go/pkg/mod/github.com/steipete/sweetcookie@v0.1.0/`。
- **M**：<https://github.com/egoist/mygo/tree/v0.9.0>，commit `4811a2869b5a66d2b7e21a9eb5993fcff544460b`；本地缓存`/Users/chinnsenn/go/pkg/mod/github.com/egoist/mygo@v0.9.0/`。

| 引用 | 路径/符号或公开来源 |
| --- | --- |
| S1 | `types.go:Options/Cookie/Source/DefaultBrowsers`、`go.mod` |
| S2 | `get.go:Get/normalizeOrigins`、`browser.go:readFromBrowser` |
| S3 | `chromium_read.go:readChromiumCookies/chromiumRowToCookie/chromiumResolveStoreFromOverride/chromiumResolveFromProfileDir/chromiumResolveFromCookiesDBPath`、`filter.go:filterCookies/hostMatchesCookieDomain` |
| S4 | `chromium_sqlite.go:chromiumOpenSnapshotReadOnly/chromiumOpenDB/chromiumReadCookieRows/chromiumHostWhereClause/expandHostCandidates` |
| S5 | `firefox.go:readFirefoxCookies/firefoxResolveCookieDBs/firefoxReadRows/firefoxRowToCookie/firefoxContainerFromOriginAttributes` |
| S6 | `safari_darwin.go:safariCookieFiles/safariReadBinaryCookies/safariReadCookie` |
| S7 | `chromium_decryptor_windows.go:chromiumDecryptor/chromiumWindowsMasterKey/cryptUnprotectData` |
| S8 | `dedupe.go:dedupeCookies`、`firefox_container_test.go:TestGet_Firefox_MultiAccountContainers` |
| S9 | `chromium_decryptor_darwin.go:chromiumDecryptor/macosReadKeychainPassword` |
| S10 | `chromium_crypto.go:chromiumDecryptAESCBC/chromiumStripHashPrefix/hasChromiumVersionPrefix/chromiumDecodeCookieValue`、`chromium_read.go:chromiumExpiresUTCToTime` |
| S11 | `chromium_read_test.go:TestGet_ChromiumFamily_ExplicitDB/writeTestChromiumCookieDB/assertTestChromiumCookies` |
| S12 | `chromium_decryptor_linux.go:chromiumDecryptor/linuxChromiumSafeStoragePassword/parseLinuxKeyringBackend/linuxSecretToolLookup/linuxKWalletLookup` |
| S13 | `chromium_vendor.go:chromiumVendorForBrowser` |
| S14 | `chromium_safe_storage_env.go:chromiumSafeStoragePasswordOverride`、`parse.go:envKeySafeStoragePassword` |
| S15 | `fsutil.go:copyFile/copyFileIfExists` |
| S16 | `chromium_paths_darwin.go/chromium_paths_linux.go/chromium_paths_windows.go:chromiumUserDataDirs` |
| S17 | `firefox_paths_{darwin,linux,windows}.go:firefoxRoots`、`safari_stub.go:readSafariCookies` |
| M1 | `go.mod`、`docs/getting-started.md:Native UI/Build` |
| M2 | `examples/counter-native/main.go:main/counter.view`及其`main_test.go:TestCounter` |
| M3 | `docs/app.md:Threads/Lifecycle`、`window.go:OnClose/OnClosed` |
| M4 | `app.go:Application.Run/WhenReady/SetName`、`content.go:Window.Update/Invalidate` |
| M5 | `docs/ui/select.md:Select/SelectBase` |
| M6 | `cmd/mygo/config.go:Config`、`cmd/mygo/deb.go:Linux.WebView/Formats/debDepends` |
| M7 | `docs/distribution.md:Platforms/Name`、`cmd/mygo/build.go:buildApp/packageFlags` |
| M8 | `docs/ui/testing.md:NewTester/keyboard/accessibility` |
| R1 | 只读`../mygo-cloudmusic/internal/app/platform/ytmusic/browser.go:discoverChromeProfiles/hasCookieDB/readChromeCookie/cookieHeader/matchChromeSession/chromeImportError`；本地当前文件，不声称公开版本 |
| R2 | 只读邻居`browser_test.go:TestDiscoverChromeProfiles/TestDiscoverChromeProfilesWithoutState/TestCookieHeader/TestChromeImportError` |
| R3 | 只读邻居`session_test.go:TestSameSession/TestMatchChromeSessionSkipsOtherAccounts/TestRefreshSessionAdoptsChromeCopy/TestRefreshSessionReportsExpired` |
| B1 | Chromium147.0.7727.118 [`docs/user_data_dir.md`](https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/docs/user_data_dir.md) |
| B2 | Chromium147.0.7727.118 [`chrome/common/chrome_switches.cc`](https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/chrome/common/chrome_switches.cc)：kProfileDirectory/kIgnoreProfileDirectoryIfNotExists/kUserDataDir |
| B3 | Apple [Use profiles in Safari on Mac](https://support.apple.com/en-us/105100)，2025-12-05，Safari17+ |
| B4 | Mozilla [firefox-esr140/toolkit/xre/nsAppRunner.cpp](https://searchfox.org/firefox-esr140/source/toolkit/xre/nsAppRunner.cpp)，所读revision02f6079d；SelectProfile、--profile、strip no-remote、gRemoteService->SetProfile/StartClient |
| B5 | Arc [Profiles: Separate Work & Personal Browsing](https://resources.arc.net/hc/en-us/articles/19227964556183-Profiles-Separate-Work-Personal-Browsing)，只取得官方检索摘要，页面403；不作为启动证据 |
| H1 | [mygo-music公开README：What a plugin can reach](https://github.com/egoist/mygo-music#what-a-plugin-can-reach)，2026-11-23读取main；host.spawn/process/language；不是0.1.8固定版本源码验证 |
| SQLite1 | [SQLite Online Backup API](https://www.sqlite.org/backup.html)与[WAL](https://www.sqlite.org/wal.html)，用于建议一致性方案；本阶段未运行适配/数据库验证 |
| HC1 | 同阶段只读[`docs/host-contract.md`](host-contract.md)第2/3/5/6节，固定官方host v0.1.8 commit `2e269a9bbcb017be036e42dd2e506c1bd1391247`，[`host.go:spawn`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L335-L494)、[`install.go`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/install.go)；worker本阶段读取报告对齐，不重复其宿主调查 |

交付状态：独立生产入口可构建；真实受限合成读取、Go子进程协议、密码学/路径/partition/错误边界与必要race已验证。Chrome/darwin在全新临时Profile中的指定启动实机通过；真实账号/Cookie/Keychain读取及Windows/Linux实机仍未验证。原PLAN内的本地适配已由主控明确允许，不能表述为用户授权实站凭据读取；源码稳定与最终命令见helper-evidence。
