# Chrome 未分区 Cookie ancestor-bit 最小修复

## 一手 root 证据与修复范围

固定官方版本 Chromium `157.0.8103.80`，commit `5cb0fce6746acfc926045c45b23d811d479c49b9`：

- [CookiePartitionKey::Serialize](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_partition_key.cc?format=HTML#114) 在没有 partition key 时序列化为 `(kEmptyCookiePartitionKey, true)`；[空 sentinel](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_constants.cc?format=HTML#340) 是 `""`。
- [SQLitePersistentCookieStore::Backend::DoCommit](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/extras/sqlite/sqlite_persistent_cookie_store.cc?format=HTML#1345) 将序列化结果的 TopLevelSite 和 ancestor bit 原样写入 `top_frame_site_key` / `has_cross_site_ancestor`。
- [CookiePartitionKey::FromStorage](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_partition_key.cc?format=HTML#196) 对空 site 直接返回无 partition key，不因 ancestor=true 拒绝。非空 site 的 ancestor bit 才参与 partition key 反序列化。

原 `chromium_read.go` 即使 top_frame_site_key 为空也要求 `has_cross_site_ancestor=0`，会把正常未分区签名行在 metadata SQL 阶段筛掉。此次唯一产品行为修改是移除该 ancestor=0 子句，增加一行说明；受支持 schema 的空 site 判未分区，非空 site 无论 ancestor 位为0或1均保持排除。

保留原 schema/version 范围、必要列、唯一来源、名称白名单、host-only/domain/path/expiry、128行上限、逐row取值、全部 crypto/OS 错误和拒绝边界。没有改 AES/PBKDF2/padding、Keychain、host hash、签名材料/方案、Go依赖/schema版本或其他浏览器；没有 retry、empty-key、账号扫描、全库文件复制、生产 testenv 或新注入接口。

## 回归及旧 fixture 的契约更新

| 测试 | 公共 seam 与独立断言 |
| --- | --- |
| `TestChromiumPartitionSigningMetadata` | `sweetcookie.Get`：每个来源唯一合法签名行分别为 SAPISID / __Secure-3PAPISID，空site，ancestor分别0/1。复用已有真实CBC/PBKDF2/v10/原host SHA256 fixture 和现有合成 secret-tool 子进程；断言确切Cookie值/来源及一次secret调用，检查固定Chrome service/account argv。无cross=0签名材料兜底。 |
| 同一加密回归中的 partition 负例 | 每个来源另有非空 `https://youtube.com` 的两个ancestor值，value=NULL且cipher为unsupported v20。若读值或解密就会失败；成功仅返回唯一合法行锁住这些负例在取值前被排除。 |
| `TestCookieChromePartitionSigningSelection` | 通过公共 `DiscoverProfiles→ImportSession`，唯一合成Chrome签名plain行；空site的ancestor0/1均预期ok及确切候选header。非空site的两个ancestor值用NULL value/unsupported cipher，精确预期cookieUnavailable而不是值读取失败。检查临时DB digest不变且不创建sidecar。仅此metadata消费回归使用plain，避免跨模块Keychain访问。 |
| `TestChromiumFiltersBeforePermissionAndDecryption` | 旧fixture把空site/cross=1的SID视作无效，是错误契约。只将此项改为真正非空 `https://youtube.com` / cross=1；所有原host/path/expiry/白名单/坏密文/禁止权限工具断言保留。合法空site/cross=1已由前两条唯一签名行公共回归明确覆盖，不是删弱负例让测试变绿。 |

所有来源都是`t.TempDir()`下的合成SQLite/Profile元数据与dummy executable，不调用SystemDiscoveryConfig，不启动浏览器。加密测试的`execCommandContext`仅在同包测试中替换为已有测试二进制并cleanup恢复；没有执行真实`/usr/bin/security`。helper测试无可进入Keychain的有效加密目标。

## 红：先新增回归并实际失败，产品代码未修改

### 嵌套库，工作目录 `helper/third_party/sweetcookie`

```sh
go test -count=1 -run '^TestChromiumPartitionSigningMetadata$' -v .
```

实际退出1。SAPISID/cross0与__Secure-3PAPISID/cross0通过；两个cross1正例分别失败：

```text
sole unpartitioned signing row: cookies=0 secretCalls=0 err=<nil>
```

零secret调用和零Cookie结果将本次合成失败定位到取值/解密之前的metadata筛空，而不是合成密文、host hash或secret-tool配置失败；同一fixture的cross0加密正例已通过。

### helper，工作目录 `helper`

```sh
go test -count=1 -run '^TestCookieChromePartitionSigningSelection$' -v .
```

实际退出1。unpartitioned_cross0、partitioned_cross0及partitioned_cross1通过；唯一unpartitioned_cross1失败：

```text
expected ok for sole unpartitioned signing row, got ProtocolError.Code="cookieUnavailable"
```

这是实际公共发现/读取/聚合路径的精确红；不是UI模拟或不合法来源失败。完整红输出由测试工具保存于`$HOME/Library/Application Support/rtk/tee/1795562913_go_test.log`及`1795562914_go_test.log`，本次已读取确认上述完整失败内容。

## 绿与race：单点修复后各模块仅跑一次聚焦race命令

绿验证直接带`-race`执行，不另跑重复的无race绿测试，也没有运行wide suite。

### 嵌套库，工作目录 `helper/third_party/sweetcookie`

```sh
go test -race -count=1 -run '^(TestChromiumPartitionSigningMetadata|TestChromiumFiltersBeforePermissionAndDecryption|TestChromiumInvalidTargetEncryptionFailsClosed|TestChromiumCipherAndHostHashBinding|TestEncryptedUnknownPrefixCannotBecomePlaintext|TestSecretToolMissingIsNotPermissionDenial|TestSecretToolUnknownExitDoesNotInventPermissionDenial|TestPermissionCommandCancellationReapsChild)$' -v .
```

实际退出0，工具汇总`12 passed`，耗时13.96秒。唯一签名cross1回归、cross0控制、partition过滤、host hash拒绝、未知prefix/v20拒绝、缺工具/未知退出分类、取消回收子进程均通过；无race失败。

### helper，工作目录 `helper`

```sh
go test -race -count=1 -run '^(TestCookieChromePartitionSigningSelection|TestBrowserMetadataProfilesAreIsolated)$' -v .
```

实际退出0，工具汇总`6 passed`，耗时14.20秒。公共Chrome import与发现来源隔离通过；无race失败。

两个模块独立运行是因为sweetcookie为嵌套Go模块，helper的递归测试不能替代它。LSP定义查询已尝试，但环境没有gopls；未安装工具、未运行额外repo审计、构建、格式器或git验证。

## 源稳定交接与证据限制

本次改动仅为：

- `helper/third_party/sweetcookie/chromium_read.go`
- `helper/third_party/sweetcookie/chromium_partition_test.go`
- `helper/third_party/sweetcookie/chromium_read_test.go`（仅旧partition fixture契约更新）
- `helper/cookies_chrome_test.go`
- `helper/third_party/sweetcookie/PATCHES.md`
- `docs/helper-contract.md`
- `docs/cookie-import-fix.md`

当前过滤契约文档已更新，没有改写历史已记录命令。未修改index/locales、版本、GoMod、脚本、bin/dist、宿主/邻居/GEB，也未提交或push。源与聚焦红绿/race证据已稳定，可交fast打包；本worker没有进行打包。

**证据等级：真实产品公共seam上的合成回归与race，非用户实站。** 用户0.1.3失败仍是groundtruth；已确定代码缺陷并完成此单点修复，但用户该次实际分支、真实Cookie存在性、Keychain权限/解密、账号验证和最终安装后的实站导入仍未观察。没有读取真实Cookie/Keychain/ProfileDB/Local State密钥，没有重跑用户导入或进行OS授权。不能声称用户真实会话已恢复。

## 最终0.1.3 darwin/arm64产物记录（2026-11-25）

主控确认源码与聚焦红绿/race、英文/中文消费者证明稳定后放行，实际一次执行：

```sh
bash scripts/build-helper.sh --platform darwin/arm64 --release
```

**exit0，5.54秒**。重新编译并生成完整 `browser-session 0.1.3` app 与 `dist/release/plugin-darwin-arm64.zip`，源码安装 `bin/browser-session.app/` 同步由构建脚本 ownership 流程替换。zip实际plugin.json的version、归档app与bin app的CFBundleVersion/CFBundleShortVersionString均实读为**0.1.3**；minAppVersion仍0.1.8，未升版本或仅改sidecar。

- 新zip size：**6,310,634 bytes**。
- 新zip SHA-256：**`f88eae2a5b7038f65ae34a32f1554348cd2cb553ae75ebe90af07a0f490d8c68`**。
- 签名：**verified-adhoc**，identity=`com.chinnsenn.ytm-go.browser-session`，Mach-O thin arm64；CDHash=`4ffbccd0ace776f0c361aa7e95b8a2eaa2466518`。不是Developer ID，未公证。
- 脚本对原bundle和zip解包副本分别运行invalidRequest/unsupportedProtocol，共**4个真实生产bad-request probes**，全部安全error result + exit1；严格签名、无symlink、执行位、production provenance、归档内容/逐文件hash往返检查完成，archiveRoundTripVerified=true。

本次只生成bin/dist与追加本最终产物记录及release-evidence第10节，没有改写以上root/红绿历史或修改其他源码/配置。没有额外wide suite、合法signIn、真实GUI/Chrome/Keychain/Cookie读取、实站账号验证、权限操作、提交或发布。用户须替换为此新包后自行重试一次；构建/合成回归不证明用户该次真实失败的唯因，更不证明用户会话已恢复。

