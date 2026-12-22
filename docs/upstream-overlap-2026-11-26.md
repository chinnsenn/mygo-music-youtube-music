# 上游公开 issue / PR 与本 fork 功能重合调查

## 1. 结论与证据边界

**有核心目标直接重合，但尚未发现两仓库公开 issue / PR 中已合并的端到端等价独立 helper / Profile Grid 方案。**

最接近的公开实现是官方插件仓库 [PR #1](https://github.com/egoist/mygo-music-youtube-music/pull/1)：从用户自己的浏览器复用会话，支持浏览器/Profile 指定、候选账号验证及迟到结果隔离。该 PR 仍 **open、未合并**；实现使用 yt-dlp、自动读取及 3 秒轮询，可选 Cookie 输入，并保留内置登录回退，不是本 fork 的独立 Go helper、显式 Import 和 Profile Grid 架构。

官方宿主已有相关基础能力，也合并了静态设置控件等基础修复；这些不能等同于浏览器会话导入产品。宿主 [issue #37](https://github.com/egoist/mygo-music/issues/37) 是登录链接/输入 API 提案，[issue #71](https://github.com/egoist/mygo-music/issues/71) 是插件账号管理卡片，均不是浏览器 Profile Grid。

插件 [issue #18](https://github.com/egoist/mygo-music-youtube-music/issues/18) 应归类为 **“相关，本 fork 尚未解决”**。主控读取本地 `index.js:127-160`，确认 `index.js:148-153` 中普通已存 Cookie 的非匿名请求遇到 401 仍调用 `expireSession()`。候选验证失败保留旧 Cookie，不代表全部请求 401 都保留旧会话。

证据来自公开 GitHub API 正文、普通评论、候选 diff，以及主控的本地源码读取。功能重合分类是这些证据与本 fork 文档契约的对照判断，**不是官方全源码、直接提交或发布资产的不存在性证明**。issue closed 不自动代表实现；贡献者 fork 的 PR merged 不代表官方仓库 merged；作者报告的实测不等于本轮独立验证。

## 2. 重点相关项

查询日期为 **2026-11-26 UTC**；宿主查询快照为 **10:23 UTC**。插件 worker 未记录查询分钟。条目时间均为 UTC；宿主结果仅记录条目日期，不推测更细时间。

| 仓库 / 编号、标题 | 当前状态 / 时间 | 主要诉求与重合判断 |
| --- | --- | --- |
| 插件 [PR #1 — feat: sign in from your own browser](https://github.com/egoist/mygo-music-youtube-music/pull/1) | open，`merged=false`；创建 11-07 03:37:20，更新 03:51:16 | Haseenesss：复用自己的浏览器/Profile 会话，验证后保存并防止旧请求跨账号。**核心目标直接重合，实现部分重合**；没有等价 helper/Grid/平台包。 |
| 插件 [issue #13 — 登录不了](https://github.com/egoist/mygo-music-youtube-music/issues/13) | open；创建 11-08 18:19:16，更新 11-09 10:01:59 | Duskriver：内置验证码难辨、账号被拒，希望复用 Chrome 登录态。**需求直接重合**；没有实现证据，未明确提及 Passkey。 |
| 插件 [issue #18 — A 401 forgets the session instead of only asking to sign in again](https://github.com/egoist/mygo-music-youtube-music/issues/18) | open；创建、更新 11-18 02:38:47 | chux0519：单次请求 401 不应删除 Cookie。**相关，本 fork 尚未解决**；不是候选验证失败保留旧会话这一契约。 |
| 插件 [PR #16 — fix: isolate yt-dlp config, permit JS runtimes, and correct sign-in classification](https://github.com/egoist/mygo-music-youtube-music/pull/16) | open，`merged=false`；创建、更新 11-14 05:57:36 | Boeisolation：有效账号播放时仍被要求登录；隔离配置、许可 JS runtime、收窄认证错误分类。**仅问题相关**；属于播放路径修复。 |
| 宿主 [issue #37 — Sign-in dialog: show the link to copy and take pasted input (branch ready)](https://github.com/egoist/mygo-music/issues/37) | open；创建、更新 11-07 | 用户在自己的浏览器/Profile 打开登录链接，粘贴 Cookie 或回调 URL；提议 `host.signInInput(attempt)`。**登录目标部分重合**；依赖宿主 API 改动，没有来源发现/读取或 helper Grid。 |
| 宿主 [issue #71 — Settings > Plugins: a card per plugin for its account, settings and removal (branch ready)](https://github.com/egoist/mygo-music/issues/71) | 官方 issue open；创建、更新 11-07 | 每个插件的账号、权限、设置及管理卡片。**不是浏览器 Profile 卡片**；引用的贡献者 fork PR 已合并，不是官方合并。 |
| 宿主 [PR #152 — Add password, boolean and select controls for plugin settings](https://github.com/egoist/mygo-music/pull/152) | 官方 merged；创建、合并 11-11 | 增加 password/switch/select 静态设置控件。**基础能力已合并**；不是动态 Profile 发现、头像/邮箱 Grid 或 Cookie Import。 |
| 宿主 [issue #170 — A proxy in the environment doesn't reach a plugin's sign-in window](https://github.com/egoist/mygo-music/issues/170) | open；创建、更新 11-18 | WebView 登录不读取环境代理；附带插件补丁保留 401 后 Cookie。**仅故障与会话保留问题相关**；不是独立浏览器 helper 产品。 |

### 2.1 插件 PR #1：代码重合与路线差异

已读取正文、全部 [4 个 changed files 的 patch](https://github.com/egoist/mygo-music-youtube-music/pull/1/files)、普通评论和 reviews；评论/reviews 均为 0。文件为 `README.md`、`index.js`、`locales/zh-CN.json`、`plugin.json`，候选 diff 未新增 Go helper 或平台打包文件。

正文写明 “Sign in … from the listener's own browser” 和 “A session is checked with `account_menu` before it's kept”。实际 patch 中：

- `browserSession(spec)` 通过已有 `host.spawn` 执行 yt-dlp，使用 `--cookies-from-browser`、`--load-info-json -` 和 `--print "%(cookies)s"`。`cookiesPage` 指向 Music URL，`sessionOf()` 清除属性、去重并要求两项必要 Cookie；这不是本 fork 的固定 Cookie 名称白名单，也不能将输出 URL 过滤等同于底层读取限制。
- 浏览器/Profile 来自 `chrome:Profile 1` 等设置字符串及系统默认浏览器探测；macOS 使用 `/usr/bin/open`、`--profile-directory`。没有本 fork 的已安装浏览器/Profile metadata 枚举和原生选择卡片。
- 登录开始即尝试读取，未登录时每 3 秒轮询并自动完成；不是“明确点击 Import 才读取”。`accountOf(session)` 验证候选，`wanted()` 检查请求仍有效后才 `keepSession()`，与本 fork 的成功提交/迟到隔离目标重合。
- 可选 `host.signInInput(attempt)` 接收 Cookie，旧宿主走 text-only 路径；保留 `signInInApp()` / `host.webSignIn()`，Windows 默认 `app`。还包含自动会话刷新；本 fork 不做这些回退或自动续期。

作者报告 17 个 fake-host 场景及 macOS Safari/Chrome 会话实测；命名 Chrome Profile 启动、Linux/Windows 仅有 fake-host 证据。**本轮没有复跑，不能据此宣称 Passkey 或所有平台已验证。**

### 2.2 插件 issue #13、#18 与 PR #16

[#13 正文](https://github.com/egoist/mygo-music-youtube-music/issues/13)：“我的谷歌账号Chrome一直登录着，能不能复用Chrome的登录态”。两条评论分别来自 [XiS-CL](https://github.com/egoist/mygo-music-youtube-music/issues/13#issuecomment-6730592042) 和 [kriskongx](https://github.com/egoist/mygo-music-youtube-music/issues/13#issuecomment-6737267931)，均报告 `fetch failed`，没有补丁或采纳证据。不能仅因与 PR #1 目标相似就写成已关联交付。

[#18 正文及内联 patch](https://github.com/egoist/mygo-music-youtube-music/issues/18) 删除普通 `call()` 的 401 分支中的 `endSession()`，保留登录提示错误，显式 `signOut()` 仍删除 Cookie；作者报告本地会话能够保留，评论数为 0。**该补丁未合并；主控本地源码 read 证明本 fork 仍在相应非匿名已存会话路径调用 `expireSession()`，所以此问题尚未解决。**

[PR #16 的 2 个 changed files](https://github.com/egoist/mygo-music-youtube-music/pull/16/files) 为 `index.js` 和 `plugin.json`。`throughYtdlp()` 加 `--ignore-config`，阻止全局 `--cookies-from-browser chrome` 混入播放；新增 Deno/Node/Bun 权限；`ytdlpFailure()` 不再把普通 Cookie 访问或格式问题统统归类为登录失败。没有修改登录产品为 helper/Profile Import。作者报告真实会话四首歌的 HTTP 200、MP3 读取及用户播放确认；本轮未复测。普通评论/reviews 均为 0。

### 2.3 宿主 #37、#71、#152、#170

[#37](https://github.com/egoist/mygo-music/issues/37) 明确要求在已登录的 browser/profile 打开链接，并接受 callback URL 或 Cookie header。[维护者评论](https://github.com/egoist/mygo-music/issues/37#issuecomment-6702437548) 指出 “This changes the plugin API … it needs a maintainer decision before it lands”。宿主 worker 核查了明确引用的 [fork 提交 f5e86a9](https://github.com/Haseenesss/mygo-music/commit/f5e86a9b091014d16f08ad5fa49fc43e43e000f6)，改动是链接、输入框和 attempt/waiter 生命周期，没有浏览器发现、Cookie 数据库读取或 helper Grid。

[#71](https://github.com/egoist/mygo-music/issues/71) 的 fork diff 读取 `lib.account.Name`、呈现 `Signed in as …`，管理插件账号及设置。引用的 [Haseenesss fork PR #2](https://github.com/Haseenesss/mygo-music/pull/2) 于 11-07 merged，base 为 `Haseenesss/mygo-music/main`；**不是官方 main 合并，更不是 browser Profile 卡片**。

[官方 PR #152 diff](https://github.com/egoist/mygo-music/pull/152/files) 增加 `Setting.Type/Options` 和基础控件，保存值仍为字符串；README 明示 “Storage remains plaintext JSON”。它明确关闭 [issue #27](https://github.com/egoist/mygo-music/issues/27)，这里有真正的官方合并证据，但不能外推成 Profile Picker、Cookie 读取或加密存储。

[#170 的补丁评论](https://github.com/egoist/mygo-music/issues/170#issuecomment-6967303671) 修改代理环境及 Windows `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS`，仍使用 WebView 登录；附带插件 patch 删除 401 分支的 `endSession()`。[后续评论](https://github.com/egoist/mygo-music/issues/170#issuecomment-6967347860) 指向插件 #18。两部分都没有来源选择、显式 Import 或 helper Grid。

## 3. 与本 fork 的逐项比较

本 fork 对照来自用户指定的既有功能契约和本地 `README.md`、`PLAN.md`、`docs/profile-grid-evidence.md`、`docs/profile-grid-ui-evidence.md`；文档中的历史验证记录不是本轮运行结果。

| 本 fork 的设计 | 公开候选证据 / 差异 |
| --- | --- |
| 独立 Go browser-session helper；已有 `host.spawn`；不新增 host API | 插件 #1 直接调用 yt-dlp，无 helper；宿主 #37 提议新增输入 API。#1 旧宿主可走 text-only，因此不能说它所有路径都必须改宿主。 |
| 用户选择浏览器/Profile，明确点击 Import 才读取；用户自己完成真实浏览器 Passkey 登录 | #1 可指定字符串 Profile，但自动读取/3 秒轮询；#13 直接要求复用 Chrome 登录态。候选没有明确 Passkey 验证报告。 |
| 多浏览器 metadata 发现，不为枚举身份批量读取 Cookie | #1 是浏览器名称映射、默认浏览器探测和手填 Profile，不是 metadata 驱动来源列表；没有等价发现证据。 |
| 原生 Profile Grid，缓存头像/邮箱、同名唯一路径、键盘/窄窗、缺资料通用头像 | 宿主 #71 是插件账号管理卡片，#152 是静态设置控件。没有等价 browser Profile Grid 证据。浏览器缓存资料不是已验证的当前 YouTube Music 身份，不能与插件账号卡片混同。 |
| 固定 YouTube URL 与 Cookie 名称白名单 | #1 有 Music URL 输出过滤和必要 Cookie 检查，不等于本 fork 固定名称白名单或相同读取边界；process grant 本身不是站点级 Cookie 沙箱。 |
| 候选账号验证成功才保存；取消、读取/验证失败保留旧会话，迟到结果失效 | #1 的候选验证及 generation 隔离部分直接重合。#18/#170 要求普通请求 401 保留 Cookie；主控 read 证明本 fork 尚未解决这条不同路径。 |
| 完整平台 zip 含 helper/app；删除 WebView 登录，不做自动 fallback | #1 diff 未新增 helper/平台包，且保留 WebView/Windows 默认 app 与旧宿主 text-only 分支。宿主打包/进程基础修复不是插件 helper zip。未审计发布资产，也不据交叉编译宣称真实登录可用。 |

## 4. 次级基础修复及误判边界

以下是相关基础设施或故障，不构成端到端等价方案：

1. 进程/旧登录窗口：宿主 [issue #5](https://github.com/egoist/mygo-music/issues/5) closed，关联 [官方 cd9937e diff](https://github.com/egoist/mygo-music/commit/cd9937eaa5438295f96ffdc09b7fdb3ca9ca080a) 修复 WebKitGTK 主线程初始化；[issue #6](https://github.com/egoist/mygo-music/issues/6) closed，关联 [8e6042e diff](https://github.com/egoist/mygo-music/commit/8e6042e725121ec38d11b7b7ea90bd6aff867f39) 隐藏 Windows 子进程控制台；[PR #47](https://github.com/egoist/mygo-music/pull/47) merged，修复顶层 storage/setting/signInPrompt 死锁。
2. 设置和错误呈现：宿主 [PR #106](https://github.com/egoist/mygo-music/pull/106) merged，显示 setup 原因；[issue #57](https://github.com/egoist/mygo-music/issues/57) 仍 open。插件 [issue #3](https://github.com/egoist/mygo-music-youtube-music/issues/3) 的作者确认是 ffmpeg/yt-dlp 未安装，[PR #7](https://github.com/egoist/mygo-music-youtube-music/pull/7) 仍 open。宿主 [#83](https://github.com/egoist/mygo-music/issues/83) closed/duplicate，不代表秘密存储已实现。
3. 已有凭据的使用：宿主 [PR #30](https://github.com/egoist/mygo-music/pull/30) merged，`requestHeaders` 从 settings/storage 填入请求头；[PR #29](https://github.com/egoist/mygo-music/pull/29) closed、未合并，不能作为已实现的 `imageHeaders` API。插件 [PR #12](https://github.com/egoist/mygo-music-youtube-music/pull/12) open，提供播放 JS runtime 权限，不是认证 helper。
4. 代理/打包：宿主 [#51](https://github.com/egoist/mygo-music/issues/51)、[#63](https://github.com/egoist/mygo-music/issues/63) open，分别讨论请求代理、ffmpeg 安装引导；[#49](https://github.com/egoist/mygo-music/issues/49) closed 是宿主 RPM 包诉求，未取得发布实现证明。不能转写为浏览器 helper 已随插件 zip 发布。
5. 权限边界：宿主 [PR #104](https://github.com/egoist/mygo-music/pull/104) merged，修复插件目录边界；[issue #99](https://github.com/egoist/mygo-music/issues/99) open，其他 process/loopback 安全项目仍为提案。不存在把 process 权限解释为站点级 Cookie 沙箱的证据。

## 5. 实际检索覆盖与命令

### 5.1 官方插件仓库

目标：`egoist/mygo-music-youtube-music`。全状态 API 取得 **19 条记录：7 个 issue、12 个 PR，全部 open；closed issue/PR、merged PR 均为 0**。issue 第 1/2 页为 **19/0**，PR 第 1/2 页为 **12/0**，不是搜索索引无命中的推断。全部正文参与筛选并阅读；全仓普通评论 **5** 条，行内评论 **0**；相关 PR #1 完整 **4/4 files**、#16 完整 **2/2 files**，两者 reviews 均为 0。

实际 HTTP 命令形式如下；endpoint 列表对应已执行请求，不是本次写文档重新运行：

```sh
curl -q -sS --fail-with-body \
  -H 'Accept: application/vnd.github+json' \
  "https://api.github.com/repos/egoist/mygo-music-youtube-music/$endpoint"
```

已读取入口：

- [仓库元数据](https://api.github.com/repos/egoist/mygo-music-youtube-music)；[issues 全状态第 1 页](https://api.github.com/repos/egoist/mygo-music-youtube-music/issues?state=all&per_page=100&page=1)、[第 2 页](https://api.github.com/repos/egoist/mygo-music-youtube-music/issues?state=all&per_page=100&page=2)；[pulls 第 1 页](https://api.github.com/repos/egoist/mygo-music-youtube-music/pulls?state=all&per_page=100&page=1)、[第 2 页](https://api.github.com/repos/egoist/mygo-music-youtube-music/pulls?state=all&per_page=100&page=2)。
- [普通评论](https://api.github.com/repos/egoist/mygo-music-youtube-music/issues/comments?per_page=100&page=1)、[行内评论](https://api.github.com/repos/egoist/mygo-music-youtube-music/pulls/comments?per_page=100&page=1)。
- PR #1/#16 各自的 `pulls/{number}`、`pulls/{number}/files?per_page=100&page=1`、`pulls/{number}/reviews?per_page=100&page=1`。

结果用只读 `awk` / `jq` 提取元数据、计数和完整正文。全部正文/评论按 sign in/login/auth/cookie/browser/profile/passkey/avatar/account/helper/packaging 及中文登录诉求筛选。其余 PR 是播放、歌词、语言、歌曲/发行分类或歌单解析，不复述为新增登录重合项。

### 5.2 官方宿主仓库

目标：`egoist/mygo-music`；来自宿主 worker 已接受的报告 `agent://upstream-host-overlap`，本次仅读取该报告一次，未重复访问网页。

全状态 issues API 两页 **100+84=184 条**，区分后为 **150 个 issue：112 open、38 closed**，及 **34 个 PR：33 merged、1 closed 未合并、0 open**。PR 列表一页 34 条，无后续页；普通评论三页 **100+100+19=219 条**。全部标题/正文参与筛选，完整阅读相关普通评论；不声称全部 PR 的逐行 reviews 都已审查。

宿主 worker 实际命令形式：

```sh
curl -fsSL https://api.github.com/repos/egoist/mygo-music
curl -fsSL -D /dev/stderr \
  'https://api.github.com/repos/egoist/mygo-music/issues?state=all&per_page=100&page=1'
curl -fsSL -D /dev/stderr \
  'https://api.github.com/repos/egoist/mygo-music/issues?state=all&per_page=100&page=2'
curl -fsSL \
  'https://api.github.com/repos/egoist/mygo-music/pulls?state=all&per_page=100&page=1'
```

另读取 [普通评论 API](https://api.github.com/repos/egoist/mygo-music/issues/comments?per_page=100&page=1) 的第 1/2/3 页，官方 PR #152/#106/#47/#30 的 `pulls/{number}/files?per_page=100`，issue #5/#49 的 `issues/{number}/events?per_page=100`，上文所列明确关联提交，以及 #37/#71 明确引用的贡献者 fork 提交/PR 元数据与必要 diff。未扩大为贡献者宿主源码树审计。

筛选覆盖 auth/login/cookie/passkey/profile/account/browser/webview/process/spawn/packaging/release 及中文对应词。宿主 worker 报告标题/正文/普通评论中 `passkey`、`keychain` 均无命中；这只描述已取得文本，不证明全部源码或图片无相关能力。

### 5.3 失败记录、未验证范围与本次写入

公开 HTTP 查询均成功。插件首轮大 JSON 的显示省略通过工具保留输出及 `awk`/`jq -r` 展开补足；分页响应头提取 `grep` 未找到内容、exit 1，后续以实际空的第 2 页确定列表终点。宿主有一次 `jq index` 作用域错误、exit 5，修正后取得候选正文。

本轮不是全源码/发布审计：未读取图片内文字、未审计未引用直接提交、未读取所有 PR 逐行 review comments，未进行 OAuth 方案研究、实际登录/Passkey/Cookie 读取或产品运行验证。未使用浏览器，未读真实 Cookie/token/Keychain，未运行 tests/build/git，未评论、提交或推送。

记录整合依据为两份已接受的 worker 结果、授权的本 fork 文档及主控 `index.js:148-153` 源码 read。当前写入阶段只新建本文件，没有重新搜索，也未修改代码、版本、依赖、其他文档、GEB 或宿主/邻居仓库。
