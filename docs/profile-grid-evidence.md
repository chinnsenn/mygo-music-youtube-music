# Profile Grid evidence

## Metadata

### 契约与实现范围

新增 `Profile.Email string`、`Profile.AvatarPath string`，均为 `json:"-"` 呈现字段；不修改 ID、Name、ProfileDir、UserDataDir、StorePath、InstallationID、CanImport、排序、ImportSession 签名或协议。仅 `helper/browser.go` 的 Profile/chromiumProfiles、新增 `helper/profile_identity.go` 与 `helper/browser_identity_test.go` 改动；未改既有 browser tests 的断言或夹具。

Email 只取已经发现的 Root/Local State 的 `profile.info_cache[profile目录名].user_name`。头像只取同一个 entry 明确引用的 `Google Profile Picture.png`，路径为该 ProfileDir 下文件；不在 Root/Avatars 扫描，不下载 URL。字段类型不正确保持空，不破坏 Name。文件名不匹配、缺失、非 regular file、symlink、Root/ProfileDir 越界均不提供 AvatarPath，但不取消既有可导入 Profile。所有 symlink（即使指向同一 Profile 内）保守拒绝。

头像内容未在 discovery 阶段打开或解码：regular/路径检查提供候选；UI 生产侧必须自行做有界读取、PNG 解码/尺寸检查与读取时 confinement 复核，失败使用通用头像。Email/照片是浏览器缓存 Google 资料，不是当前 YouTube Music verified account。Firefox/Safari 两字段为空，不使用 Mozilla/iCloud 信息代替。

精确交接：[local://profile-identity-contract.md](local://profile-identity-contract.md)。字段名保持 Email / AvatarPath，未发生接口替换。

### 一手来源

固定 Chromium revision `ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3`：

| 来源 | 核实内容 |
|---|---|
| [profile_attributes_entry.h](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/browser/profiles/profile_attributes_entry.h?format=HTML) | GetUserName 是登录 Chrome 的 user name，通常为邮箱，未登录为空。 |
| [profile_manager.cc](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/browser/profiles/profile_manager.cc?format=HTML) | username 来自 account_info.email，写入对应 profile entry 的 SetAuthInfo/init_params.user_name。 |
| [profile_attributes_entry.cc](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/browser/profiles/profile_attributes_entry.cc?format=HTML) | user_name 与 gaia_picture_file_name 字段；GAIA 图像读取/写入为 profile_path_.AppendASCII(file_name)，绑定该 profile entry。 |
| [profile_attributes_storage.cc](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/browser/profiles/profile_attributes_storage.cc?format=HTML) | info_cache key 为 UserDataDir 直接子 profile 目录的 BaseName。 |
| [profile_avatar_icon_util.cc](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/browser/profiles/profile_avatar_icon_util.cc?format=HTML)、[pref_names.cc](https://chromium.googlesource.com/chromium/src/+/ac2e8a07e779af2e1fb9fb2c668a41a4c161f1e3/chrome/common/pref_names.cc?format=HTML) | 官方默认 PNG 缓存名 Google Profile Picture.png；kProfileAttributes 为 profile.info_cache。 |

当前 revision 的部分 GitHub raw/API 请求遇到 429/502；已换固定、可读取的官方 Gitiles revision，不访问真实用户 metadata 来猜字段。未声称已核实各 Chromium 品牌的所有版本或未知自定义头像名；现有 discovery 品牌复用 schema，字段缺失即空。

### 实际执行证据

工作目录：helper。全部执行只使用源码与临时合成 fixtures。没有 UI test/GUI/build/实站运行。

| 阶段 | 实际命令 | 结果 |
|---|---|---|
| 初次包级红测 | `env -u BROWSER_SESSION_PROTOCOL_FIXTURE -u BROWSER_SESSION_COOKIE_WRITER_DB -u BROWSER_SESSION_LAUNCH_LIFECYCLE -u BROWSER_SESSION_GUI_FIXTURE go test . -run '^TestBrowserCachedIdentityBindsToProfile$' -count=1` | exit 1，包编译被并行 UI 文件阻断：`profile_grid.go:145:26: p.presentation undefined (type *Picker has no field or method presentation)`。未修改该文件，未重跑确认。 |
| 隔离 metadata 红测 | `go test browser.go browser_paths.go browser_arc.go protocol.go browser_test.go browser_identity_test.go -run '^TestBrowserCachedIdentityBindsToProfile$' -count=1` | exit 1；7 个 Chromium 品牌子场景全部在 `cache bound to wrong profile` 失败，Email/AvatarPath 尚未填充。工具计数含父测试为 8 failed。 |
| 其余新增场景红阶段 | `go test browser.go browser_paths.go browser_arc.go protocol.go browser_test.go browser_identity_test.go -run '^TestBrowser(CachedAvatarRejectsUntrustedPaths\|CachedIdentityMissingFieldsStayEmpty\|FirefoxSafariDoNotInventGoogleIdentity)$' -count=1` | exit 1；14 个非法/缺失头像场景因尚未提供 Email 在 `unsafe avatar or lost profile metadata` 失败；包含父测试为 15 failed，7 passed。缺失字段/非 Chromium 空值保护原行为，红阶段已通过，不声称这些测试先失败。命令实际正则使用 `|` 分隔，上表 Markdown 为排版转义。 |
| 修复后唯一 metadata/race 验证 | `go test -race browser.go browser_paths.go browser_arc.go profile_identity.go protocol.go browser_test.go browser_arc_test.go browser_identity_test.go -run '^TestBrowser' -count=1` | **exit 0，36 passed in 1 packages，2.32 秒**；没有 race 报告。显式文件集避免并行 UI 尚未完成时影响 metadata 验证，覆盖未弱化的既有 browser_test.go 和 Arc metadata regressions。 |

红测完整输出由命令工具保存于 `$HOME/Library/Application Support/rtk/tee/1795595886_go_test.log` 与 `1795595908_go_test.log`。这些是工具生成日志，不是本 worker 在 repo 新增的文件。

### 合成覆盖与限度

- 七种既有 Chromium discovery 品牌；两个同名 Root 的 Default/Profile 1；profile Name 保持 Same、不采用 gaia_name；不同 profile Email/头像绑定各自 ProfileDir；同一邮箱跨 Root 不合并 ID；补缓存前后 ID/InstallationID/StorePath/UserDataDir/LastUsed/CanImport 保持。
- 小型 2×2 PNG 本地缓存；引用缺失、文件缺失、parent/absolute/sibling/subdirectory/Windows 样式/URL/NUL/未知名、目录、越界/跨 profile/内部 symlink 全部拒绝；可导入 profile 与 Email 不因头像无效丢失。parent/sibling/subdirectory 反例的目标是实际存在的 PNG，不依赖目标不存在来拒绝。
- 缺失/空/错误类型字段保持空，Preferences 中合成 account_info 不成为 fallback；Firefox/Safari 即使同旁放 Chromium 样式缓存，也不提供 Google 资料；新增呈现信息不进入 json.Marshal(Profile)。
- fixture 中 Cookies/cookies.sqlite 只是 stat-only 的非 SQLite 内容；本 metadata 路径仅读取 Local State/profiles.ini、stat 既有 store、Lstat/路径确认 PNG，不调用 ImportSession，不读 Cookie 内容/Preferences/token/Keychain，不触发权限请求。此不访问凭据结论基于执行的 metadata 文件集与源码读取边界，**不是 OS 文件访问跟踪证明**。
- 未运行完整 helper 包、UI/build、原生窗口、真实身份/缓存或实站验证；真实图像格式/大小与 UI 读取时 TOCTOU 防护由 good 的生产侧验证，本 metadata 证据不能代替。

### 交接

metadata 源与字段已稳定，无本职责阻塞。good 按 `Profile.Email/AvatarPath` 使用，并明确“浏览器缓存资料，非当前 YouTube Music 身份”。没有 GEB/global/版本/依赖/认证/协议/launch/runtime 改动；按本任务 Boundary 不更新未授权文档/头部。等待主控下一份最终机械打包任务书。
