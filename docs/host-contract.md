# 宿主契约：插件内浏览器会话辅助程序

## 1. 结论与证据基线

**实施门槛已核对：未修改的上游 `v0.1.8` 已有 `host.spawn`、`write`、`closeStdin`、`readLine`、`wait`、`kill`、`errorOutput`、`host.storage`、`host.signInPrompt`、`host.platform/arch/dir` 和具体程序路径权限。此登录方案不需要 `0.1.27` 或本地新增宿主接口；接口层面可保留 `minAppVersion: "0.1.8"`。** 这是源码能力结论，不是原版 App 的运行验收结论。

不能据此承诺的行为：宿主登录提示关闭时同步取消 helper、普通异步登录超时时自动杀 helper、递归终止 helper 的后代进程、宿主崩溃或被强制结束时自动清理。以下分节给出边界，不以修改宿主消除差异。

### 第一手来源

此次基线是官方 `egoist/mygo-music` 的发布 tag，而不是邻居 fork 的 HEAD：

- [官方 `v0.1.8` release](https://github.com/egoist/mygo-music/releases/tag/v0.1.8)，发布于 `2026-11-06T14:59:38Z`。
- [官方 tag ref API](https://api.github.com/repos/egoist/mygo-music/git/ref/tags/v0.1.8)：commit `2e269a9bbcb017be036e42dd2e506c1bd1391247`。以下代码链接固定到该 commit。
- [host.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go)：`Plugin.installHost`、storage 方法、`Plugin.spawn`、`vm.killPrograms`、`tailWriter`、`logWriter`。
- [plugin.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go)：`Programs.Allows`、`Load`、`Plugin.Grant/Close`、`vm.close`、`helperBody`、`vm.ask`、`Plugin.callWithin/dropIfStuck`。
- [source.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/source.go#L29-L46)：`Plugin.SignIn/SignOut/Account`。
- [install.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/install.go)：`Latest`、`pickAsset`、`checked`、`copyPlugin`、`unzip`、`pluginRoot`、`Pending.Install`。
- [app.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/app.go)：插件停用与 App 正常退出路径。
- [ui_account.go](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/ui_account.go)：登录提示、关闭提示、账号接收路径。
- [官方 README，发布插件与 host 能力](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/README.md#L132-L163)。本地 README 更新后的账号 `page`、requestHeaders 等描述不能倒推为最低版本能力。

调查时间：2026-11-23。仅读取代码、公开 GitHub 信息、git 状态、App 构建/签名元数据；没有读取真实 Cookie、浏览器账号、插件 storage 数据或登录内容。没有构建、测试、安装、运行或重启宿主。报告中的签名是从实际 Go 实现归纳的 JS 调用契约，不是宿主提供的 TypeScript 类型文件。

## 2. `host.spawn` 和进程对象

### 可直接使用的签名

```ts
host.spawn(command: string, args?: string[]): {
  pid: number;
  write(text: string): undefined;
  closeStdin(): undefined;
  readLine(): Promise<string | null>;
  wait(): Promise<number>;
  kill(): undefined;
  errorOutput(): string;
};
```

类型用于说明研究结果，不是新增接口。`spawn` 本身同步返回进程对象，不是 Promise；没有 options、timeout、env、cwd、signal 或 stdout/stderr stream 参数。

| 调用 | `v0.1.8` 实际语义 | 实施必须遵守的边界 |
| --- | --- | --- |
| `host.spawn(command, args)` | `exec.Command(command, cmdArgs...)`；cwd 固定为 `p.dir`；启动后返回对象。未声明 process、未获用户授权、路径不匹配、参数无法转换为 `[]string`、管道或启动错误均作为 native 调用错误返回 | 在 `try` 内同步调用；参数数组，不构造 shell 字符串；不存在可执行文件是安装不完整，不退回 WebView/其他浏览器 |
| `proc.pid` | `cmd.Process.Pid`，同步 number | 仅标识直接子进程，不是整个进程树 |
| `proc.write(text)` | 同步 `io.WriteString(stdin, text)`；无自动换行、无 Promise、无写入长度返回值；I/O 错误传播 | 写入一个小 JSON 请求及明确的 `\n`；不得往 argv 或日志写凭据。该操作可能阻塞 JS loop，不能把大数据流当作异步 write |
| `proc.closeStdin()` | 同步 `stdin.Close()`；关闭错误传播 | 正常请求写完后调用一次。重复关闭不是宿主保证的幂等成功操作；失败路径仍需终止本次进程 |
| `await proc.readLine()` | Promise 等待 `pr.lines`；返回不含行终止符的下一行；通道关闭返回 `null` | `null` 表示 stdout 扫描结束，不是成功状态，也不保证子进程已退出。不能用 `if (!line)` 区分 EOF，空行是 string |
| `await proc.wait()` | Promise 接收一次 `pr.done`；正常退出返回 0；`*exec.ExitError` 返回 `ExitCode()`；其他 wait 错误被当前实现映射为 0 | **整个进程只能创建一次 wait Promise，再共享该 Promise。** 不是可反复查询的缓存。非零值表示异常退出；被信号终止可为 -1。不能把任意数值映射为用户取消 |
| `proc.kill()` | 同步 `cmd.Process.Kill()`，返回该错误；不是等待退出 | 不保证重复调用成功，已退出时可抛错。终止后仍由唯一 wait Promise收尾。调用方应记录主动取消/超时状态，而不是从退出码推断 |
| `proc.errorOutput()` | 同步返回 stderr 当前末尾，最多 `8 << 10` bytes；不清空，可在运行中调用 | 不是完整 stderr，也不是只存在内存的日志。不要原样展示未知诊断或记录 stdout；helper stderr 必须在产生时脱敏 |

来源：[官方 `host.go:335–445`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L335-L445)。Go `ProcessState.ExitCode` 的定义见 [os 文档](https://pkg.go.dev/os#ProcessState.ExitCode)；信号与平台返回细节尚未实机验证。

启动权限错误的实际文本：

```text
spawn needs the process permission
the listener hasn't allowed this plugin to start programs
<原始 command> isn't one of the programs in the plugin's process permission
```

宿主没有给这些 spawn 错误单独的结构化 `code`；当前插件 `program()` 用消息里的 `allowed` 判断需要去设置授权。不能假设有 `host.granted()`，也不能替用户调用授权接口。

### stdout / EOF / wait 的异常语义

`spawn` 启动 goroutine 先读 stdout，随后才 `cmd.Wait()`：

1. `bufio.Scanner(stdout)`，初始 buffer 64 KiB，最大 token 64 MiB；每行送入容量 256 的 channel。
2. 扫描结束后关闭 `pr.lines`，再调用 `cmd.Wait()`。
3. 从 VM 的 `programs` 删除该进程，向容量 1 的 `done` channel 发一个 error，然后关闭 channel。

因此：

- 正常消费顺序是持续 `readLine()` 到 `null`，再取得唯一 `wait()` 的结果；可以提前创建唯一 wait Promise，但必须并行/持续消费 stdout。
- 若 helper 产生超过 channel 容量的行而插件只等待退出，扫描 goroutine 可能阻塞在送行，`wait()` 也无法完成。协议必须真的只有一条结果行；插件仍应消费 EOF，以拒绝多余行并完成收尾。
- helper 只关闭 stdout但继续运行：`readLine()` 已返回 `null`，`wait()` 仍等待；需要插件自己的总期限。
- 宿主没有检查或传播 `sc.Err()`。过长行、stdout 读取错误也可能表现为 `null`，不能据 EOF 宣称是取消或完整结果。
- `done` 并非广播结果：多次调用 `wait()` 时，只有一个调用能取到实际 error；其他调用读到关闭 channel 的 nil，并返回 0。保存一个 Promise，禁止在取消函数、timer、finally各自调用一次 `wait()`。
- stdout 一行 JSON 的语法、版本、互斥状态、字段、大小、结果数量必须由插件校验；host 本身没有 JSON 协议解析。插件自己的大小上限只能在宿主已读出该行后执行，不能宣称阻止了 host Scanner 的先行分配。

这些是 `host.go:373–395,414–442` 的源码推导，不是执行过的进程测试。错误码为 0 且 EOF 仍不足以证明成功，必须同时有唯一合法成功结果；崩溃、缺失结果、坏 JSON、额外结果与用户取消应分别处理。

### stderr 会进入宿主日志

`cmd.Stderr = &tailWriter{to: logWriter{pluginID}}`。`tailWriter` 在保存末尾 8 KiB 后把每次 stderr 写入交给 `logWriter`；后者执行 `log.Printf("plugin %s: %s", ...)`。stdout 不经这个 logger。

来源：[官方 `host.go:463–494`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L463-L494)。不能在 helper stderr 输出 Cookie、完整请求头或敏感数据库错误正文，再期望插件 JS 事后脱敏。

## 3. 超时、取消与插件生命周期

### 宿主超时不是 helper 超时

| 事件 | 上游 `v0.1.8` 路径 | 能保证什么 / 不能保证什么 |
| --- | --- | --- |
| 普通 export 调用超时 | `Plugin.call()` → `callWithin(30s)` | 调用方得到 `the plugin didn't answer <method> in time`；不是取消信号 |
| `signIn` 超时 | `Plugin.SignIn()` → `callWithin(5min, "signIn", ...)` | 等待上限为 300 秒；不提供可配置登录 timeout 参数 |
| 超时后 loop仍能响应 | `dropIfStuck` 在 loop投递探测任务，任务完成则不 drop | 异步 Promise和 helper继续运行，迟到 JS代码仍可能写 storage；不能依赖 host超时取消事务 |
| loop卡死/内存超限后无响应 | 探测 1 秒仍不响应 → `p.drop(v)` → 异步 `v.close()` | 结束 VM并杀其登记的直接子进程；不是正常异步等待的清理方式 |
| 插件停用 | `app.setPluginEnabled(..., false)` → goroutine `closer.Close()` | `Plugin.Close()` → `vm.close()` → `killPrograms()`，结束登记的直接子进程并终止 loop；不是 JS生命周期回调 |
| 取消程序授权 | `Plugin.Grant(on)` 无论 on/off均 `p.Close()`，保存 granted.json | 旧 VM和旧进程结束，新权限在下次启动生效 |
| 插件替换/删除 | `app.pluginInstalled` 异步 `was.Close()`；`Plugin.Remove/Reloaded` 调用 `Close()` | 正常管理路径清理旧 VM直接子进程 |
| App正常退出 | `mygo.App.OnWillQuit` → `a.closeSources()` → 每个 `p.Close()` | 正常退出路径清理登记的直接子进程 |
| 只关闭主窗口 | macOS/有 tray时 `Hide()`；无 tray Linux才 Quit | 不是 App退出，插件与 helper可以继续运行 |
| App强杀/崩溃、helper派生其他进程 | 没有 process group、Job Object、父死亡监测或递归 Kill代码 | 源码不能证明会清理；没有实机验证，不做无遗留承诺 |

来源：[plugin.go:45–53,331–374,548–608](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L548-L608)、[app.go:263–303](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/app.go#L263-L303)、[app.go:382–410](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/app.go#L382-L410)、[plugin_install.go:238–271](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/plugin_install.go#L238-L271)。

`vm.close()` 标记 closed，`killPrograms()`清空登记表后逐一 `Process.Kill()`，随后 `v.api.Close()`、`v.loop.Terminate()`。Kill错误未处理，Close不等待每个子进程退出的完成信号。若 spawn已启动进程后才发现 VM closed，spawn还会直接 Kill该进程。源码存在清理路径，不等于本次已验证取消/退出后无遗留。

### 登录提示关闭不能传给插件

`host.signInPrompt({text?, qr?}): undefined`：参数转换为 `music.SignInPrompt`，同步调用宿主注册的显示 callback；没有 callback时不显示而正常返回。转换错误传播。`text` 是字符串说明，`qr` 是 QR内容，不存在按钮、选择控件、取消 callback或 Promise结果。

- `app.startSignIn()` 注册 `OnSignInPrompt`并开始 Go goroutine调用 `lib.src.SignIn()`。
- 普通提示的 Cancel只设 `d.open = false`，并尝试 `a.closeSignInPage(pluginID)`；这是内置 WebSignIn页面路径，不是 spawnhelper取消。
- `startSignIn` 明确允许关闭提示后的登录成功继续算成功；结果的 generation检查主要决定提示状态与是否切换页面，账号赋值 `lib.account = acc` 在 generation检查之外。
- 不存在 JS `dispose`、`onDisable`、`onQuit`、`close`或提示关闭事件。导出这些名字不会获得调用；Go的 `Plugin.Close` 不调用 JS `signOut`。

来源：[host.go:119–131](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L119-L131)、[music.go:324–335](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/music/music.go#L324-L335)、[ui_account.go:109–164,244–255](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/ui_account.go#L109-L164)、`Plugin.Close/vm.close`。

### 插件内可实现的登录控制流

1. 开始新 `signIn()` 时递增本次 generation，取消先前仍活跃的登录helper；提示明确说明「在辅助窗口完成或取消；关闭宿主提示不会取消」。
2. 按固定路径 spawn；在受控进程边界发送一个 `protocol: 1`请求，关闭 stdin，保存唯一 wait Promise，消费结果及 EOF。设置插件总事务期限，明显短于宿主 300秒，并覆盖账号验证阶段；helper自身也必须有终止期限。这不是修改 host timeout。
3. 校验唯一结果、退出码和本次 generation。`cancelled`仅来自合法协议结果或插件明确记录的主动取消；异常退出、超时、协议错误不能伪装为取消。
4. 用候选 Cookie显式验证账号；只有成功、仍是当前generation、未发生 `signOut/endSession`失效事件时才写 `host.storage`。失败不提前清除或覆盖旧会话。新的登录和 `signOut`都是实际可观察的 JS取消入口；停用/退出交给宿主终止旧 VM，不虚构 JS通知。
5. 收尾清除timer和active引用；kill不等于wait；使用已保存的wait Promise。对已退出进程再次kill的错误不能覆盖原始结果。关闭helper不关闭用户浏览器。

这段是实施建议，不是本次实现。宿主原有提示关闭后仍接收成功结果的行为不能被插件同步改变；PLAN.md第4.1节已明确接受该差异。

## 4. storage、账号结果与导出约束

### storage 是同步明文 JSON

```ts
host.storage.get(key: string): JSONValue | undefined;
host.storage.set(key: string, value: JSONValue): undefined;
host.storage.remove(key: string): undefined;
host.language(): "en" | "zh-CN";
host.signInPrompt(prompt: { text?: string; qr?: string }): undefined;
```

`get` 缺键返回 `undefined`，否则 `rt.ParseJSON`产生JSON值。`set`用 `AppendJSON`序列化；不支持的值导致错误。`set/remove`同步写整个 `storage.json`：目录 0700，`.part`文件 0600，rename替换；序列化、创建目录、写盘、rename错误均传播。无加密、事务、CAS或独立密钥存储接口。

**写失败边界：** `set`先改 `p.storage[key]`，再写盘；`remove`先删内存键，再写盘。失败并不自动回滚内存。账号验证失败保持旧值可以由插件保证；不能把host storage描述为「任何磁盘写失败也自动保持旧值」的事务。

来源：[host.go:159–190](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L159-L190)、[plugin.go:221–239,282–296](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L282-L296)。本次没有读取这些真实数据文件。

### 账号与取消返回

```ts
export function signIn(): Account | Promise<Account>;
export function account(): Account | null | Promise<Account | null>;
export function signOut(): void | Promise<void>;
// v0.1.8 Account: { id: string, name: string, imageUrl?: string }
```

- Go `Plugin.SignIn`解码到非nil `music.Account`结构后返回 `&a`；`Plugin.Account`解码到 `*music.Account`，null表示未登录；`SignOut`忽略成功返回内容。
- `helperBody`调用 `fn(arg)`，无参场景arg为undefined；同步值和Promise均支持；JS undefined成功结果统一转null，JSON序列化回传。
- **signIn取消不能 `return null/undefined`。** 该结果不会成为Go error，null解码到Account值结构后可能得到空账号并走宿主成功路径。应抛出带安全取消说明的Error，保持已有storage；没有宿主专用cancelled错误分支。
- `asError`只特别识别 `code: "signIn" | "setup" | "unavailable" | "unsupported"`；其他code按message成为普通error，空message则 `the plugin failed`。helper协议error.code不是自动被host识别的账号错误。
- `signIn`成功由 `app.startSignIn`赋 `lib.account`并 `afterAccount`；失败只记录提示错误，不从signIn失败路径清空已有账号。`account()`调用结果用于 `loadAccount`；错误走 `problem`处理，null表示未登录。
- `v0.1.8` Account没有 `page`。本地新文档里的账号My Page能力不得用作本次最低版本基础。

来源：[source.go:29–46](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/source.go#L29-L46)、[music.go:90–94](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/music/music.go#L90-L94)、[plugin.go:379–388,477–541](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L477-L541)、[ui_account.go:49–89,138–164](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/ui_account.go#L49-L89)。null取消风险是源码推导，未运行合成测试。

### `v0.1.8` 启动边界，不能借用本地修复

官方 `Plugin.running()`在持有 `p.mu`时调用 `p.start()`，后者 `rt.Load(p.mod)`执行模块顶层；`storageGet/Set`、`setting`、`signInPrompt`等会再次取 `p.mu`。**不要在新代码模块顶层直接调用这些host native方法，也不要在顶层spawn；把读取上次选择/storage放在export执行期间。** 纯状态初始化、保存 `host.t`函数引用及读取 `host.platform`普通属性不属于该重入。

本地邻居 `plugin.go`已有 `starting`锁与 `current()`启动调整；官方0.1.8没有。以上是最低版本源码推导的约束，未运行deadlock复现、不修改宿主。来源：[plugin.go:399–447](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L399-L447)。

## 5. 平台、具体权限路径与授权

`host.platform = runtime.GOOS`、`host.arch = runtime.GOARCH`，例如 `darwin/arm64`、`linux/amd64`、`windows/amd64`；架构名不是x64。`host.dir = p.dir`，是plugin.json所在目录，实际宿主通过自己的plugins目录加载。spawn的工作目录也是该目录；没有额外path-join API要求。

| 平台 | 传给 `host.spawn` 的固定 command | `plugin.json.permissions.process` 对应新增条目 |
| --- | --- | --- |
| darwin | `bin/browser-session.app/Contents/MacOS/browser-session` | 相同相对路径字符串 |
| linux | `bin/browser-session` | 相同相对路径字符串 |
| windows | `bin/browser-session.exe` | 相同相对路径字符串 |

**可以直接把表内相对路径交给spawn，不必手工拼 `host.dir`。** 官方实现对非绝对且包含 `/`或`\`的command执行 `filepath.Join(p.dir, command)`；权限中的相对path同样join。具体绝对路径也支持，但不应把开发机路径写入发布包。

`Programs.Allows(dir, command)`的实际匹配：

- command含目录分隔符时是path，先 `filepath.Clean`；不含时是裸程序名，通过PATH解析。裸名权限与path权限不互相匹配：`browser-session`不能授权另一目录同名文件。
- 权限pattern先 `filepath.FromSlash`，相对path基于plugin目录；用 `filepath.Match`匹配，不是正则，也不是substring。
- `*`不能越目录；`bin/helper-*`不授权 `.app/Contents/MacOS/...`深层文件。本任务用三个具体路径，不使用any-program权限。
- Windows匹配转小写；裸名pattern没扩展名时可匹配同名 `.exe`。固定helperpath仍明确包含 `.exe`。
- 此实现不对可执行文件做symlink真实路径校验，也不限制参数；process授权不是站点Cookie沙箱。由helper内部约束读取范围。

来源：[host.go:88–97,345–359](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/host.go#L345-L359)、[plugin.go:65–123](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin.go#L65-L123)、[app.go:214–238,288](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/app.go#L214-L238)。

已有process列表必须保留；新增helper具体路径后，上游 `asksForMore/more`用列表成员比较，更新会先展示重新确认安装提示。此确认不等于操作系统Keychain授权。`Granted()`是持久化的插件总体程序授权，不按每个二进制分别存储；安装确认路径不等同于自动重新撤销已有grant。未授权时需由用户在Settings点击Allow Programs。来源：[plugin_install.go:346–407](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/plugin_install.go#L346-L407)、[ui_settings.go:642–697](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/app/ui_settings.go#L642-L697)、`Plugin.Grant/Granted`。

## 6. 发布资产、源码回退与包装约束

### 0.1.8 实际资产选择算法

`Latest(repo)`先请求 `/repos/<repo>/releases/latest`：

1. 若有release，`pickAsset`按GitHub返回的assets顺序遍历名称，统一小写；只看 `.zip`。
2. 第一个名称同时包含当前GOOS和GOARCH的zip立即选中，例如 `plugin-darwin-arm64.zip`。不是严格文件名schema，也不会验证文件里的helper架构。
3. 若无平台架构匹配，选第一个不包含 `darwin/linux/windows`任一字符串的zip（通用包）。不是所有zip都能作通用包；`plugin-linux.zip`不会在darwin上被选作通用包。
4. 若没有合适zip，包括只有其他平台资产或只有 `.tar.gz`，使用该release的 `zipball_url`，即源码归档。
5. 若release查询404，请求 `/commits/HEAD`取得默认分支最新commit，并下载其zipball。API限流/其他错误直接返回错误，不当作「无release」回退。

来源：[install.go:119–204](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/install.go#L119-L204)。平台zip下载失败或解压失败之后没有再试源码/其他资产的分支；「源码回退」是在选择阶段没有可用资产时发生。

**发行约束：** 使用PLAN.md的 `plugin-<platform>-<arch>.zip`，每个宣称支持的平台架构都必须提供完整helper。缺少匹配包时host仍可能安装编译通过的源码包，因此不能承诺host会拒绝helper缺失包。插件必须在登录spawn缺失失败时明确报安装不完整；发布流程必须确保完整资产，不能把无bin的源码回退当可用产品。宿主没有运行仓库build脚本的安装hook；源码目录安装前构建bin只能由插件自己的开发/发布流程完成。

### 包内结构与 `.app` 实际限制

- archive根直接包含 `plugin.json/index.js/locales/bin`，或只有一个可见子目录且其内含plugin.json。`pluginRoot`不递归寻找更深目录。
- `checked`只调用 `Load`检查manifest和JS/TS编译，不执行插件，也不检查helper是否存在、架构、能否启动或签名。
- zip和本地folder导入都保留是否可执行：文件有任一execute bit则写成0755，否则0644；目录0755。发布zip必须带Unix执行位，不能只在源码仓库外chmod。
- **zip与folder导入都会拒绝symlink。** macOS helper `.app`或嵌入framework若采用常见版本化symlink结构，不能原样通过0.1.8安装器。发布产物需是无symlink的自包含bundle，并在最终结构上签名；不能签名后再随意改bundle。
- folder导入会跳过所有点文件/点目录；`_CodeSignature`不是点目录，普通 `Contents/Info.plist`也不会因名称被跳过。zip解包不执行同样的点文件过滤。
- 安装器规范化mode、拒绝symlink，不处理macOS扩展属性，不执行codesign/notarization检查；无法仅凭保存文件字节推定helper签名/系统放行已验证。
- 下载上限1GiB，解包总上限2GiB，最多50000条目；path traversal拒绝。包含符号链接的依赖/原生bundle必须在插件自身包装阶段解决，不能改host绕过。

来源：[install.go:31–37,251–265,271–347,397–485](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/install.go#L397-L485)。本次未构建helper、未制作/安装任何包，签名与实际安装均未验证。

## 7. 当前插件迁移位置

插件基线commit `eb4e42abc22e5fbd04df691aa0633cdaa1ad7a63`，`plugin.json:4–5`为版本0.1.1、最低宿主0.1.8。下面是此次只读观察到的原始位置，未修改：

| 文件/符号 | 当前行为 | 后续登录切换所需边界 |
| --- | --- | --- |
| `index.js:22–30` `cookie/cookieValue`；`:67–75` `authHeaders(origin = site)` | 直接读取全局storage的cookie，再算SAPISIDHASH | 候选cookie必须成为显式输入；不能临时换全局storage来验证。现有正常请求默认会话路径保持 |
| `index.js:125–143` `call(endpoint, body, as = remix)` | header来自全局authHeaders；任何401先 `endSession()` | 候选验证401不能删旧会话；失效的旧请求401也不能在新登录后误清新会话。将候选/当前会话语义与generation隔开 |
| `index.js:360–367` `account()` | 无cookie返回null；调用 `account/account_menu`；提取 `activeAccountHeaderRenderer`，返回id/name/imageUrl | 复用账号解析和请求链，添加内部候选校验入口；export继续无参，null表示未登录 |
| `index.js:369–397` `signInPage/browserUA/signIn` | `host.webSignIn` → 先写storage → 清likedSet → `account()`；验证失败删除会话 | 删除只服务WebSignIn的常量与说明，切为helper；验证成功再提交。全局webUA还用于常规API，不等于browserUA，不应连带删除 |
| `index.js:399–407` `signOut/endSession` | 删除cookie，清likedSet；没有进行中的登录事务状态 | 失效/取消active登录，禁止迟到结果重新登录；用户取消不能调用endSession清已有账号 |
| `index.js:773–791` `program()` | 探测PATH/Homebrew程序；spawn、closeStdin、读EOF、wait | 可参考sync spawn+读EOF+wait形式；不能对自带helper做PATH搜索或WebViewfallback |
| `index.js:869–896` `throughYtdlp()` | write、closeStdin、timer kill、读EOF、wait、errorOutput | 可参考已有进程调用形式，但新登录须完整finally/取消语义，不能照搬未保护的timer kill作为全部生命周期 |
| `index.js:928–935,958–990` `asksInPieces/serve` | 既有ffmpegspawn及wait/errorOutput轮询 | 不改播放业务；helper不能要求新host接口来适配这些模式 |

原版插件第一手文件：[index.js，固定基线](https://github.com/egoist/mygo-music-youtube-music/blob/eb4e42abc22e5fbd04df691aa0633cdaa1ad7a63/index.js)、[plugin.json](https://github.com/egoist/mygo-music-youtube-music/blob/eb4e42abc22e5fbd04df691aa0633cdaa1ad7a63/plugin.json)。本次位置来自本地相同commit的文件读取。

本地host与官方0.1.8的比较：`host.go`所需接口相同，仅本地spawn多 `hideConsole(cmd)`；`Programs.Allows`一致。`plugin.go`有启动锁、requestHeaders等后续变化；`install.go`有GitHub token和 `FetchRelease`等后续变化。不得把本地后续行为算入最低版本。

## 8. 本机 App 元数据证据与未验证项

仅检查常用安装位置、已知邻居build目录和一次下载候选名称；没有继续广搜，没有运行App。

| 候选 | 实际只读元数据 | 结论 |
| --- | --- | --- |
| `/Applications/MyGo Music.app` | bundle ID `dev.egoist.music`；版本0.1.26；darwin/arm64；adhoc签名，无TeamIdentifier；Go模块 `mygo-music v0.0.0-20261117143124-172d75e9af6f+dirty`，`vcs.revision=172d75e9af6f3d1210ee0b8fbeec66675cd0e75d`，`vcs.modified=true` | 不能作为未修改上游发布版证据；元数据明确为dirty构建 |
| `../mygo-music/build/darwin-arm64/MyGo Music.app` | 版本、CDHash与安装App相同；两者主可执行文件SHA-256均 `1387cc23b5fbe6a17087aa3c7821af4fb6a6554eb38bf6fcfe49af648018ce1e` | 安装App主程序与已知本地build逐字节一致 |

两者CDHash为 `c77fb3423a4b45c19c0ec1c1e8bd5366fafbc299`。证据命令：`plutil -p <app>/Contents/Info.plist`、`codesign -dv --verbose=4 <app>`、`go version -m <installed-executable>`、`shasum -a 256 <two-executables>`。这些只读元数据命令没有启动主程序。

公开查询 `https://api.github.com/repos/egoist/mygo-music/releases/tags/v0.1.26`返回HTTP404；不据此推断本机存在其他原版App。**本次没有找到可证明未修改上游发布版身份的本机App；0.1.8及其他原版App的安装、进程、提示、停用/退出、包装与真实登录运行均未验证。** 按任务收敛，不下载/安装/构建宿主、不继续搜寻。无需为这个未知提高minAppVersion。

## 9. 开工前 git 范围证据

执行了只读 `git status --short --branch`、`git remote -v`、`git describe --tags --always --dirty`、`git rev-parse HEAD`。以下状态记录于写本报告前；不是此次worker新增的改动。三个仓库都存在。未执行git add/commit/fetch/reset/checkout/push等修改操作。

### 当前插件

- HEAD：`eb4e42abc22e5fbd04df691aa0633cdaa1ad7a63`。
- branch：`main...origin/main`；describe：`v0.1.1-1-geb4e42a`。
- origin：`https://github.com/chinnsenn/mygo-music-youtube-music.git`；upstream：`https://github.com/egoist/mygo-music-youtube-music.git`。
- 初始唯一状态条目：`?? PLAN.md`。此次worker唯一写入为 `docs/host-contract.md`。

### `../mygo-music`

HEAD：`172d75e9af6f3d1210ee0b8fbeec66675cd0e75d`；branch：`main...origin/main`；describe：`172d75e-dirty`；origin：`https://github.com/chinnsenn/mygo-music`。

```text
 M CHANGELOG.md
 M internal/app/app.go
 M internal/app/ui_main.go
 M internal/app/ui_settings.go
 M internal/app/ui_songmenu.go
 M internal/i18n/zh_cn.go
 M internal/player/fixture.go
 M internal/player/lyrics.go
 M internal/player/player.go
 M mygo.config.ts
?? .DS_Store
?? internal/app/lyric_search.go
?? internal/app/lyric_search_test.go
?? internal/app/lyric_store.go
?? internal/app/ui_lyric_search.go
?? internal/lyrics/source/aggregate.go
?? internal/lyrics/source/aggregate_test.go
?? internal/player/lyric_override.go
?? internal/player/lyric_override_test.go
```

### `../mygo-cloudmusic`

HEAD：`35c5ce51ca9f589dbe9d1b0dabe175d72c43847a`；branch：`main...origin/main [ahead 2]`；describe：`35c5ce5-dirty`；origin：`https://github.com/chinnsenn/mygo-cloudmusic.git`。

```text
 M .github/workflows/release.yml
 M AGENTS.md
 M CHANGELOG.md
 M README.md
 M RELEASING.md
 M internal/app/app.go
 M internal/app/app_platform.go
 M internal/app/menu.go
 M internal/app/platform/ytmusic/library_page.go
 M internal/app/platform/ytmusic/library_ui_test.go
 M internal/app/platform/ytmusic/navigation.go
 M internal/app/platform/ytmusic/settings.go
 M internal/app/platform_host.go
 M internal/app/platform_test.go
 M internal/app/settings.go
 M internal/app/tray.go
 M internal/app/ui_settings.go
 D internal/app/updates.go
 D internal/app/updates_test.go
 M internal/player/dlna/firewall_windows.go
 M internal/player/mpv/client.go
 M mygo.json
 M resources/installer.nsh
?? internal/app/ytmusic_runtime_test.go
```

本次不调查sweetcookie、helper实现或其UI；不读取旧项目浏览器会话实现/真实数据；不添加GEB或修改邻居仓库。

## 10. 已有上游测试证据与执行记录

以下测试存在于固定官方0.1.8源码，**仅阅读，未运行**：

- [plugin_test.go `spawnSource` / `TestSpawnNeedsPermissionAndGrant` / `TestSpawnOnlyNamedPrograms`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin_test.go#L201-L267)：write、closeStdin、readLine返回 `echo:hi`/null、wait为0、权限与授权错误。
- [同文件 `TestCloseEndsPrograms`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin_test.go#L311-L346)：Close清登记表并等待测试子进程死亡；Windows明确skip，不能声称覆盖Windows清理。
- [同文件 `TestProgramSaysWhyItStopped`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin_test.go#L523-L544)：wait为1且errorOutput有诊断。
- [同文件 `TestSignInPrompt` / `TestMinAppVersion`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/plugin_test.go#L569-L612)：提示数据传递和最低版本加载检查。
- [install_test.go `TestPickAsset`](https://github.com/egoist/mygo-music/blob/2e269a9bbcb017be036e42dd2e506c1bd1391247/internal/plugin/install_test.go#L305-L320)：平台zip优先、通用zip、其他平台/非zip无匹配。

实际执行的调查方式：本地文件读取；`rg`定位现有符号；官方ref/release/tree API与固定commit raw源码GET；内存中diff比较本地与官方接口文件；上述只读git与App元数据命令。官方文件在Python内存中读取，未克隆/checkout/落盘到宿主。一次grep工具错误空结果已通过 `report_issue`报告，再用shell `rg`完成定位。

**下一步实施验收前提：** 按0.1.8现有接口实现唯一wait Promise、读EOF、显式事务取消与期限、候选账号验证、具体权限路径和完整无symlink平台包；原版App运行证据留待授权的验收任务，不由本报告伪造。
