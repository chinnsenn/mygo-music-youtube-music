# YouTube Music：插件内多浏览器 Profile 登录计划

## 1. 目标与硬约束

沿用「用户选择已登录的系统浏览器 Profile，再导入 Cookie」解决 Passkey 登录问题。用户已批准0.1.4的记住来源扩展：明确点击“导入并记住”授权每个插件VM第一次非匿名认证时重读一次同源，取代原Import-only/no-auto规则；其余来源隔离、密码学、OS权限与宿主解耦硬限制继续成立。认证仍使用 YouTube Music 的 Cookie / SAPISIDHASH，不采用 OAuth。

**宿主与插件解耦：本任务只修改当前插件仓库，不修改 `mygo-music`，不新增任何 `host` Interface，不要求用户安装自用宿主版本。**

- Fork：<https://github.com/chinnsenn/mygo-music-youtube-music>；上游：<https://github.com/egoist/mygo-music-youtube-music>。
- 基线提交：`eb4e42abc22e5fbd04df691aa0633cdaa1ad7a63`，插件版本 `0.1.1`。
- 参考读取器：`../mygo-cloudmusic/internal/app/platform/ytmusic/browser.go` 及其 `browser_test.go`、`session_test.go`。只读参考，不修改旧项目、不形成运行时依赖。
- 基线0.1.1使用host.webSignIn；当前0.1.5仅通过已有host.spawn调用插件helper，复用host.storage与host.signInPrompt，不新增宿主Interface。
- 不添加 GEB L1/L2/L3 文档或契约头。不修改播放解码、歌词、歌单业务，不安装或升级用户浏览器。

完成定义：用户手动选择并授权一个受支持来源，插件候选验证后一次提交认证记录；下个插件VM首次认证共享一次同源读取/验证，后续使用新快照。来源失踪或身份不明必须手动确认，不换源、不静默换账号。取消、读取/验证失败保留已有记录，显式注销撤销自动授权。

## 2. Module 划分与产品流程

| Module | 职责 |
| --- | --- |
| 插件 `index.js` | 共用一次辅助进程任务、验证账号handle、原子authSession提交、旧键一次迁移、首次认证等待、退出撤权及认证请求 |
| 插件自带 Go 辅助程序 | 浏览器/Profile元数据发现、手动原生选择窗口、严格指定来源无UI读取、按选定Profile打开网页、受限Cookie读取 |
| `sweetcookie` | 浏览器 Cookie 数据库读取、解密、按 URL/名称过滤；不重写密码学 |
| 上游宿主 | 仅通过已有 `host.spawn()` 运行插件获准的程序，承载插件账号结果与 storage；没有新增浏览器业务 |

辅助程序属于插件发布包，不是要求用户单独安装的另一个产品。它可以使用 MyGo 库绘制窗口，但不能导入宿主仓库的内部包、读取宿主私有状态或链接自用宿主代码。

```text
用户点击插件「登录」
  → index.js 通过 host.spawn 启动插件自带辅助程序
  → 辅助程序自己的窗口：选择浏览器与 Profile
      → 已登录：明确点击“导入并记住”，授权今后同源一次读取
      → 未登录：在选定浏览器/Profile 打开 music.youtube.com
          → 用户完成 Passkey 登录
          → 回到辅助程序窗口，点击“导入并记住”
  → 辅助程序只返回所选 Profile 的 YouTube Cookie
  → 插件以候选 Cookie 调用账号接口验证
  → 验证成功才一次替换authSession；失败保留旧记录
```

下个插件VM第一次非匿名认证：共同等待一次importSelected → helper只按已发现browser/opaque Profile ID找回唯一来源，无Picker/浏览器动作 → 候选account_menu验证与明确channelHandle比较 → 同账号才原子提交并复用该次Account给首轮等待者。后续account调用仍正常验证服务器，不永久缓存登录状态。没有可信handle或handle变化必须手动Import确认，不用昵称fallback/缓存邮箱防串号。

窗口不是宿主新增弹窗。`host.signInPrompt()` 只显示「请在浏览器选择窗口中完成或取消」等提示，不承载选择控件。不能把 `host.openURL()` 打开默认浏览器当作按指定 Profile 登录。

## 3. 辅助程序 Interface 与权限

### 标准输入输出协议

辅助程序使用标准输入接收一个JSON请求；标准输出只产生一个JSON结果，不混入日志。双方clean cutover为固定`protocol: 2`，不兼容protocol1；未知字段/重复键/错误type/version拒绝。

```json
{"protocol":2,"operation":"signIn","language":"zh-CN"}
{"protocol":2,"operation":"signIn","language":"zh-CN","browser":"chrome","profile":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
{"protocol":2,"operation":"importSelected","language":"zh-CN","browser":"chrome","profile":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
```

signIn的browser/profile只能成对作预选；预选失踪时展示可手动选择的窗口并说明，不读取替代来源。importSelected必须有已知品牌及64位lowerhex Profile ID，绝不接受path；只在metadata发现中匹配唯一同品牌ID，找不到或多匹配返回profileUnavailable，零Cookie读取、无Picker/浏览器动作。复用ImportSession的原有安全边界。账号身份错误accountChanged/identityRequired仅由JS账号验证产生，不能由helper输出。

```json
{"protocol":2,"status":"ok","cookie":"SAPISID=synthetic-placeholder","browser":"chrome","profile":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
{"protocol":2,"status":"cancelled"}
{"protocol":2,"status":"error","code":"permissionDenied","message":"Safe user-facing message"}
```

上面是三种互斥结果。`cookie` 只在内存中的成功结果出现；不得写到日志、命令行、URL 或调试文件。stderr 仅输出脱敏诊断。输出、退出码、结果版本、字段和大小都在插件进程边界验证；程序崩溃、异常退出、缺少结果分别报告，不当成用户取消。

插件通过 `host.spawn()` 的 `write()`、`closeStdin()`、`readLine()`、`wait()`、`kill()` 完成生命周期。辅助程序只有单次请求，不建立本地 HTTP 服务，不依赖浏览器扩展或系统全局服务。使用具体程序路径和参数数组，不用 shell 字符串。

读取策略由该 YouTube 专用辅助程序固定，不接受任意目标网站：

- 目标 URL 固定为 `https://music.youtube.com/`；只读取所选浏览器/Profile，不使用所有浏览器合并模式。
- Cookie 名称白名单复用旧实现：SID、HSID、SSID、APISID、SAPISID、LOGIN_INFO、`__Secure-1PSID`、`__Secure-3PSID`、`__Secure-1PAPISID`、`__Secure-3PAPISID`、`__Secure-1PSIDTS`、`__Secure-3PSIDTS`。
- 只返回对目标 URL 有效、未过期的白名单 Cookie。Profile 枚举只读元数据，不为了发现账号先批量解密 Cookie。
- Keychain/文件权限由用户确认。取消、拒绝权限、数据库不可读或未能解密均明确报告；不绕过操作系统保护。

### 使用现有 process 权限

`plugin.json` 保留现有 network/process 权限，增加辅助程序的具体相对路径，不增加新权限类型、不使用任意程序通配许可：

```text
macOS:   bin/browser-session.app/Contents/MacOS/browser-session
Linux:   bin/browser-session
Windows: bin/browser-session.exe
```

每个平台发布包提供对应文件；`index.js` 按 `host.platform` 选择固定路径，路径相对于 `host.dir`。开发时核对现有宿主的权限匹配规则，并用未改宿主执行验证。

**process 权限不是站点级 Cookie 沙箱。** 辅助程序拥有用户级本机能力；网站/名称限制由辅助程序实现，不能宣称宿主新增了更细权限。插件更新时沿用宿主已有权限提示，README 明示新增程序会读取用户选择的浏览器会话。

## 4. 实施步骤

### 4.1 在插件仓库实现辅助程序

拟新增 `helper/`：独立 `go.mod`、入口、浏览器发现、Cookie 读取、原生选择窗口、进程协议及相应行为测试。复用 `github.com/steipete/sweetcookie v0.1.0`，单独固定依赖，不依赖父目录的 go.mod。若使用 MyGo 绘制窗口，在辅助程序中固定库版本并配置自己的应用身份和打包配置。

Chromium 系共用 Profile 发现逻辑，但数据目录、Safe Storage 标识及实际启动方式按浏览器映射。Firefox 使用自己的 `profiles.ini` / `cookies.sqlite`；Safari 使用独立存储策略，不能虚构 Default/Profile N 的支持。`sweetcookie.Options.Profiles` 已支持指定来源，不能把默认 `Get()` 当成公开 Profile 枚举器。

目标浏览器：Chrome、Chromium、Edge、Brave、Arc、Vivaldi、Opera、Firefox、Safari，按浏览器实际支持的平台实现。未安装的浏览器不显示空选项；没有可读 Profile 时给出说明。没有验证的系统/浏览器不宣称已支持；Windows app-bound encryption、Linux 缺失 keyring 等限制要显式报告。

交互约束：

1. 手动选择只有明确“导入并记住”才读取并授予以后同源读取许可；每个插件VM首次非匿名认证只自动读取这个来源一次，所有认证消费者等待同一任务。预选不读Cookie、不独立授予许可，不能自动读取所有账号。
2. 「在浏览器中登录」确实打开刚才选定的浏览器/Profile。不能保证某个浏览器正确启动指定 Profile 时，该按钮明确禁用并解释；已有 Profile 的导入仍可使用，不能悄悄打开其他账号。
3. 浏览器登录/Passkey 操作由用户完成。辅助程序关闭不关闭用户浏览器、不删除其 Cookie。
4. 辅助程序自己的取消/关闭、超时和输入管道异常均结束本次请求。插件停用/App 退出时依赖宿主现有子进程生命周期，并验证没有遗留辅助程序。
5. 当前 host 不提供「宿主登录提示被关闭」事件，不能假称插件可以同步感知。辅助程序是本次交互的取消入口，提示必须说明这一点；不为消除这个既有差异改宿主。

### 4.2 切换插件登录

拟修改 `index.js`、`plugin.json`、`locales/zh-CN.json`、`README.md`，新增登录流程测试。

1. `signIn()` 改为运行辅助程序。删除只服务内置登录的 `signInPage`、`browserUA` 和旧说明，不保留自动退回 WebView 的分支。辅助程序缺失时显示安装/更新不完整，不能静默改用 Chrome 或内置登录。
2. 候选Cookie显式传入账号验证，绕过首次认证等待以避免自等待；成功才一次host.storage.set写authSession对象`{cookie,source:null|{browser,profile},accountHandle}`并清likedSet。旧cookie首次认证/手动登录前一次迁移为source:null、accountHandle为空；先成功写新记录再删旧键，不保留旧键读取shim、不默认授予auto，无旧Cookie不写默认记录。
3. 手动登录、signOut、取消或deadline使旧进程/账号验证结果失效；kill/drain/wait一次，迟到结果不能提交。来源切换只有成功手动Import才替换记录。signOut删除authSession与旧cookie残留并撤销自动授权，不保留授权性预选。
4. 自动失败在本VM记忆，不重试、不切源、不用旧快照兜成功。普通401仍抛signIn并失效旧epoch结果，但不删除认证记录；只有显式signOut移除记录。读取/写入storage失败明确storage错误。来源变化或无可靠handle要求手动确认，不把昵称或Profile.Email当稳定YT身份。
5. 插件/helper版本同步为`0.1.5`，protocol2同步；minAppVersion保持0.1.8，不新增host API或自用宿主要求。

宿主storage.set先改内存再落盘；writeAuth在异常时通过同一storage接口补偿previousrecord（原来无record则removeauthSession），保存/补偿失败均明确storage。正常成功仍只有一次完整recordset，磁盘原子写由宿主既有.part+rename保证；不声称旧键迁移与新键替换构成绝对跨key事务。manual候选未提交期间旧快照仍可用，ensure不等待manualjob也不触发新auto；新的成功commit使旧epoch结果失效。

### 4.3 平台打包与独立发布

辅助程序单独构建并装入插件包。macOS 保留完整 helper `.app` bundle 及可验证签名；Windows/Linux 放对应可执行文件。不能只拷 JS 文件却声称辅助程序已随包提供。

发布资产命名沿用宿主插件文档的 `plugin-<platform>-<arch>.zip`，例如 `plugin-darwin-arm64.zip`，根目录包含 `plugin.json`、JS、locales 和 bin。构建脚本必须验证每个资产确实包含可运行的对应辅助程序，不提交本机编译缓存、Cookie 或浏览器数据库。

源码目录安装前执行仓库构建脚本，准备本机 bin；GitHub 安装发布完整的平台资产，不以没有辅助程序的源码回退包作为可用产品。插件自己发布/升级即可，不构建、安装或重启自用宿主来提供新能力。

## 5. 验证与交付

### 离线行为测试

- 浏览器/Profile 同名不会混淆；枚举不触发 Cookie 读取；来源选择不合并账号。Cookie 数据库快照包括必要 WAL，原数据库保持只读。
- 只返回 YouTube URL/名称白名单内容；无效、过期、其他站点 Cookie 不进入结果；未解密数据不能伪装成功。
- 通过点击、选择、键盘、取消测试辅助窗口与读取请求；浏览器启动指向指定 Profile，空格/非 ASCII 参数不被 shell 解释。
- 通过真实 `signIn`/`account` 导出 Interface 和隔离的 host/fetch 替身，验证成功保存、失败保留旧值、退出清理、重复请求/迟到结果拒绝；不做源码字符串断言。
- 真实辅助进程协议覆盖成功、取消、异常退出、坏 JSON、超时、停止插件及子进程清理，不用无操作替身代替进程行为。
- 首次并发account/home/playlists共用一次指定来源读取/候选验证，首轮Account复用；后续account仍重新请求。source:null/注销不启动helper，失败memoized不循环读取；来源失踪/重复、身份缺失/改变不提交新record。
- helper协议2严格解析及无UI分派、预选不隐式读取、取消/截止；原生合成surface验证授权文字、记住来源预选及取消。只访问合成exactPID，不操作用户真实浏览器/凭据/权限。

实现后提供可执行的 JS 测试、helper 单测/race、UI 重复测试和平台构建命令。使用 MyGo 的辅助程序按库规则检查生命周期；不要求跑或修改宿主项目测试来证明插件成立。

### 本机与原版宿主验证

在**未修改的上游发布版 App** 中安装插件发布包，完成实际 Profile 选择、用户 Passkey 登录后导入、账号显示、只读曲库/喜欢列表、至少一首歌曲播放、退出及重新导入。另检查 Chrome 未安装但有非 Chrome 浏览器的场景。

浏览器实机至少覆盖 Chrome、一个非 Chrome Chromium 浏览器、Firefox、Safari；缺少浏览器时明确记录未验证，不擅自安装。Windows/Linux 的可用性按实际证据声明，不把交叉编译当作读取已验证。用户登录、授权 Keychain/系统权限由用户完成；不点赞、写歌单或修改账号安全设置。

最终交付：插件源代码、平台辅助程序构建脚本、完整插件包、登录操作说明、实际执行的验证命令和浏览器/系统覆盖清单。宿主仓库没有本任务产生的改动，是解耦验收的一部分。

## 6. 安全、范围与启动提示

- 当前 `host.storage` 是明文 JSON，Cookie 等价于登录凭据；README 明示存储风险。不要把 Cookie 放到命令行、URL、日志、截图、测试夹具或全站临时导出文件。
- Cookie是会轮换的快照；已授权来源仅在每个VM首次认证重读一次，不承诺永久有效、不周期续期。普通401保留记录；浏览器已退出、权限拒绝或响应不兼容时明确失败并要求手动Import，不自动切换账号。显式注销撤销自动授权。
- 不使用 yt-dlp 的全站 Cookie 导出作为认证桥，不引入 Python 环境、浏览器扩展、localhost HTTP 服务或宿主新权限类型。
- 允许开发时只读宿主文档/Interface 和旧项目读取器，但所有提交都在插件仓库；不修改邻居项目，不绑定宿主源码、私有路径或自用版本。
- 按上游风格维护，保留插件 ID `youtube-music`，没有本任务所需理由就不拆整个插件或升级其他依赖。

```text
读取 PLAN.md，在当前插件仓库实施多浏览器 Profile / Cookie 登录。
硬约束：宿主与插件解耦；不改 ../mygo-music，不新增 host API，不依赖自用宿主版本。
通过既有 host.spawn 调用插件内 Go 辅助程序，由辅助程序提供原生 Profile 选择窗口。
旧读取器 ../mygo-cloudmusic/internal/app/platform/ytmusic/browser.go 只读参考。
不添加 GEB 文档，不读取真实 Cookie，不替用户登录或确认系统权限。
先验证辅助程序与进程协议，再切换插件登录，最后在原版宿主验收完整安装包。
```

参考：<https://github.com/steipete/sweetcookie>；<https://github.com/egoist/mygo-music#what-a-plugin-can-reach>；<https://github.com/yt-dlp/yt-dlp/wiki/FAQ#how-do-i-pass-cookies-to-yt-dlp>（全站 Cookie 导出风险）。

