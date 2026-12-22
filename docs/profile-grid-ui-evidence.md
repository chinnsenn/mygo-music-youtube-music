# Browser profile Grid：UI 实施与证据

## 实施范围

`helper/window.go` 的呈现改为 browser selector + profile RadioGroup Grid。新组件位于 `helper/profile_grid.go`；不改 browser discovery、缓存模型、认证、协议、启动器、Session 或 `start/apply/checkContext/finish`。

| Before | After | Why |
| --- | --- | --- |
| browser/profile 双下拉 | ID-bound browser `SelectBaseOpen` + 两列 `RadioBase` Grid | 配置可直接比较；选择仍绑定不透明 ID。 |
| 配置只显示名字与长路径 | 48pt 本地缓存头像、Name、缓存 Email、唯一路径后缀 | 显示已有资料，不将同名误作同一来源。 |
| 全路径常驻换行 | 完整路径移入可展开、可选择复制的来源详情 | 默认紧凑；canonical Root/ProfileDir 不修改。 |
| 三个等价按钮挤在一行 | 登录为次级文本动作；右侧取消与唯一主导入 | CanLaunch/CanImport gate、显式激活才读凭据保持。 |
| 固定密度下拉窗口 | 560×400 resizable 起点、Grid/详情 Scroll、窄窗单列 | 列数随可用宽度和主题字号变化，footer 不随列表滚动。 |

全部为 MyGo v0.9.0 GPU 原生 UI；不是 AppKit Select，不引入 WebView、HTML/CSS、字体、依赖或自定义动效。系统字体、主题色及文本缩放继承现有主题。展开控件的额外动画通过本视图 `DisableAnimations` 关闭。

## 资料真实性与读取边界

- `Profile.Email` / `AvatarPath` 消费 fast 已交付的真实字段；来源见 `local://profile-identity-contract.md` 与 metadata 的 `docs/profile-grid-evidence.md`，本 UI worker 不重跑 metadata 测试。
- 顶部明确邮箱为浏览器配置缓存，未必是当前 YouTube Music 账号；无缓存显示「未提供邮箱」。不添加登录状态、头像 URL 请求、Mozilla/iCloud 资料或假照片。
- 图像首次显示时重新以 `os.OpenRoot(UserDataDir)` → `Root.OpenRoot(relative ProfileDir)` → `Root.Open(relative AvatarPath)` 打开，实际文件不能越出对应数据目录或配置目录。stat 必须 regular；读取上限 2 MiB，PNG.DecodeConfig 先验证每边 1–1024，再 MyGo DecodeBitmap。错误回退名字首字 initials；Email、选择和 CanImport 不受影响。
- 图像与展示字符串在本 Picker 的 ID-bound card 内缓存，AvatarPath 来自该 card 的 Profile 快照；不每帧读文件/解码，不使用全局跨 Picker/账号缓存，不向应用日志打印邮箱或头像路径。
- 来源行使用同组内可区分的最短真实路径后缀，不截断掉区分信息；例如同名同 basename 为 `one/default` / `two/default`。Radio 的完整 accessible label 仍是 Name + canonical ProfileDir，Email 一行省略但完整值可通过 keyboard-focus tooltip / Description 获取。

## 行为保护

browser 切换保持现有 `profileID=""`；不默认选择 profile，不自动导入。RadioGroup 的 Tab、箭头、Home/End/Space 仅选 ID，不把 Enter/双击绑定为 Import。不新增 Return 默认按钮或 Cmd-W 契约；browser popup Escape 先关闭 popup，之后窗口级 Escape 沿用取消。

busy 禁用 browser、profile、Open、Import；Cancel 只因 terminal 禁用，busy 仍调用既有 finish，取消 context、递增 generation、丢弃迟到 completion 并关闭。Import 成功/error 均沿用终态关闭，不新增留窗重试。完整详情只读现有内存路径，不启动浏览器、不读 Cookie/Keychain。

## 先红与聚焦回归

1. 迁移 `choosePickerProfile` 至 RadioGroup 选择，并保持同名实际 Import ID、晚到结果、popup Escape、安全错误的既有业务断言。旧窗口上聚焦 5 项全部失败：Grid radio 缺失、可见 profile 来源不可达。
2. 新头像消费者回归通过渲染像素与 generic 标记检查缓存照片，不假设 radio 的子元素会成为独立 AX image。修正测试定位后，修复前明确失败：`escapedSymlink`、`profileEscapedSymlink`、`wrongFormat`；其余缓存/缺失/损坏/尺寸边界已可运行。
3. `gofmt -w` 仅作用本 worker 的 Go 文件。第一次集成编译发现 test-only busy fixture 对 `Success` 两返回值的错误包装；修正后通过。没有改弱旧业务断言。
4. 最终命令（helper 模块）：`go test -race . -run '^TestWindow' -count=1` → **21 passed，exit 0**。覆盖实际 ID 导入、无隐式读取、两列/窄窗单列、键盘 End/Home 与滚动显露、头像像素/缺失/PNG/尺寸/双层 symlink escape、长邮箱完整 Description、同名长路径可辨、详情无动作、字号放大 footer 可达、busy cancel/late result、popup Escape、终态安全错误、过期请求及原有 metadataUnreadable/noProfiles 区分。
5. `go test -c -o /tmp/browser-session-grid-native-fixture .` → exit 0；只构建 test-only native smoke 可执行文件。未执行 root 完整 package 构建、发布构建或 metadata suite；完整 package 由主控安排。

## 实际 native 合成观察

启动入口为既有 TestMain，stdin 输入 `{"protocol":1,"operation":"signIn","language":"zh-CN"}` + LF 后 EOF；`BROWSER_SESSION_GUI_FIXTURE=1`。fixture 仅生成临时合成 PNG、`.invalid` 邮箱和 metadata；Open 不启动用户浏览器，Import 不调用真实 Profile.Import。

- 浅色：`BROWSER_SESSION_GUI_THEME=light`，观察 560×400 的两列、合成缓存 PNG、缺失头像 initials、邮箱省略、未提供邮箱和同名来源行；点击第二张同名卡片后只启用 Import，登录依旧 gate 禁用。
- 深色：`BROWSER_SESSION_GUI_THEME=dark BROWSER_SESSION_GUI_BUSY=1`，观察同样 560×400 表面并选择第二项。点击合成 Import 后状态为处理中，选择/Open/Import 禁用，Cancel 可用。Cancel 的 AXPress 成功，精确 pid 的 `list_windows` 返回空；进程输出唯一 `{"protocol":1,"status":"cancelled"}`，exit 0。此测试动作只等待合成 context 结束，然后送出迟到合成 success，未调用真实读取器。
- 窄窗：重新启动浅色 fixture，以 `cua-driver set_window_frame` 改为 340×400，然后选卡片触发已 resized 内容帧；最终截图显示真实单列，完整按钮仍可见，取消后窗口消失且输出唯一 cancelled，exit 0。
- 第一轮浅色观察留下截图但未及时 Cancel，测试进程在 240s 命令 deadline 被终止；该次不计取消证据。第一次 resize 的即刻截图仍是旧帧的横向缩放，不计单列证据；上面的第二轮通过新内容帧补足了实际单列与取消证明。

实际截图已读取核对，保存在临时证据路径（非发布资产）：

- `/tmp/profile-grid-light.png`
- `/tmp/profile-grid-light-selected.png`
- `/tmp/profile-grid-dark.png`
- `/tmp/profile-grid-dark-selected.png`
- `/tmp/profile-grid-dark-busy.png`
- `/tmp/profile-grid-native-narrow-final.png`

CUA 仅作用这些合成 fixture 的精确 pid/window_id；未操作用户真实 MyGo Music 窗口、真实浏览器或账号。系统 IMKCFRunLoopWakeUpReliable 日志在合成 GUI 进程出现，但两次完成 smoke 均得到 cancelled + exit 0；不把该日志归因于此 Grid。

## 界限

测试头像是合成几何 PNG，不是真人照片；consumer 单测和 metadata worker 分别证明 UI 消费与缓存解析，本次未对真实浏览器账号做验证。native 观察证明 macOS 浅/深主题、当前尺寸/窄尺寸选择和取消；大字号与长邮箱/路径的细节由 headless 回归证明，未声称在所有平台实测。截图在最终非视觉缓存字符串优化前生成，优化后相同 UI 聚焦 race 21 项再次通过。

## 任务边界清理与来源摘要分配

删除本 UI worker 新加在 `window.go`、`profile_grid.go`、`window_grid_test.go`、`window_identity_test.go`、`window_gui_test.go` 的 INPUT/OUTPUT/POS/PROTOCOL 契约头；保留既有用户注释及普通职责、安全注释，不修改 GEB 文档。

`uniqueSourceLabels` 改为每个路径仅做一次 slash normalization，以原字符串的 suffix 切片构建一个计数 map，再选取每个路径最短唯一 suffix。去除各 count/j 循环内的 Split/Join 字符串生成与两两比较；完整 canonical 字段、空路径/无法取得唯一 suffix 时的原路径 fallback，以及可见来源区分规则保持不变。

唯一新增验证命令（helper 模块）：`go test . -run '^(TestWindowDistinguishesSameNamesAndSameBasenames|TestWindowGridLongIdentityDetailsWithoutActions)$' -count=1` → **2 passed，exit 0**。未重跑此前 21 项 race、metadata 或 native GUI；未触及认证或真实凭据。源码稳定，完整 package 构建仍交主控安排。

## 最终Profile Grid完整包记录

主控接受源码及已有 metadata/UI/race/native 合成观察后放行，由 release worker 实际一次执行：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

**exit0，5.56秒**；MyGo 实际重新编译并生成 `browser-session 0.1.3` 完整 app，脚本同步替换 ownership 的 `bin/browser-session.app/` 并生成最终包：

- 文件：`dist/release/plugin-darwin-arm64.zip`。
- 大小：**6,340,636 bytes**，stat 实读。
- SHA-256：**`128cd23e80f30e57196358ebfc355c272f3afbd119d56fe502912cf065aba427`**，实际 zip shasum 与本轮 sidecar 相符。
- 实际版本：zip plugin.json、zip 内 app 与 bin 完整 app 的两个 bundle version 均**0.1.3**；minAppVersion 保持0.1.8。不是只改 sidecar。
- 签名：**verified-adhoc**，非 Developer ID、未公证；原 bundle、解包 app、bin 暂存副本由脚本严格验证通过。
- 四个安全生产 bad-request probes：原 exe 与解包 exe 各一次 invalidRequest/unsupportedProtocol，全部安全 error result + exit1。无 symlink、执行位、runtime/production provenance、完整归档内容与逐文件 hash 往返自动检查完成，archiveRoundTripVerified=true。

本次不重做既有 UI/metadata 验证、不增加 check-only 或宽 JS/Go suite，不打开 GUI、不访问真实浏览器资料、Cookie、Keychain、账号或执行实际导入。仅脚本生成 bin/dist 与指定证据末尾追加，保留之前历史 hash，未修改代码/版本/依赖/配置/scripts/README/宿主/邻居，未提交推送发布。当前包不是用户实际登录会话可用性的证明。

