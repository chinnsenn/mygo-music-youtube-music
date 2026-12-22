# sweetcookie v0.1.0：YouTube Music 本地安全适配

上游基线：github.com/steipete/sweetcookie v0.1.0，commit 13aa486754edf46a3985a5918023f1eba2fecec4，MIT LICENSE原文随源码保留。helper require仍为v0.1.0，唯一replace指向此目录，不包含MyGo、Go缓存、上游CLI或数据库。

保留原AES-CBC、PBKDF2、AES-GCM和Windows DPAPI算法；仅收紧前缀、错误、host hash绑定和源选择。复制原types.go/chromium_crypto.go/chromium_vendor.go、Windows保护原语及go.mod，移除不被本插件采用的多浏览器合并、Inline、路径猜测和磁盘快照实现。

- Get仅接收固定music.youtube.com URL、十二名称及一个浏览器的唯一绝对来源。元数据筛选后才逐rowid读取value/encrypted_value；不把其他名称、过期、host-only父域、非默认Firefox容器或partition行解密。Chromium受支持schema的空top_frame_site_key是未分区，不以has_cross_site_ancestor=0限制；非空site无论ancestor位为0或1均在取值/解密前排除。
- 使用modernc.org/sqlite v1.58.0原生VFS；只把MAIN_DB/WAL打开改READONLY、禁止CREATE/DELETE，保留原SQLite锁/WAL解析。Unix readonly_shm=1只读SHM；缺sidecar/恢复失败拒绝。Windows `_winHandleOpen`即使只读仍用OPEN_ALWAYS，因此Windows WAL在预检和VFS开WAL时都拒绝；root WAL也拒绝（避免原生fchown）。无WAL来源保留，没有immutable=1、checkpoint或全站磁盘复制。
- Chromium未知prefix和v20明确拒绝；v24解密后检查原始host_key的SHA256绑定；目标行失败不以部分结果成功或warning返回。
- macOS只调用/usr/bin/security；Linux权限工具带父ctx和期限；Windows保留用户DPAPI保护。不存在GOOKIE密码/测试环境读取分支；真实凭据不写诊断或argv。
- Safari仍仅支持已发现的旧式binarycookies来源，按记录元数据后读取匹配值，不伪造现代命名Profile能力。

此文件说明代码适配，不是读取真实浏览器凭据、确认权限或操作账号的授权。验证与限制以../../../docs/helper-evidence.md为准。

## 一手来源与单位/参数

- Mozilla [CookiePersistentStorage.cpp](https://github.com/mozilla-firefox/firefox/blob/main/netwerk/cookie/CookiePersistentStorage.cpp)，2026-11-23读取，COOKIES_SCHEMA_VERSION=17。升级`case 15`执行`UPDATE moz_cookies SET expiry = expiry * 1000`，因此schema16起为毫秒；`case 16`只新增updateTime，schema17仍为毫秒。本地只识别<=15秒、16/17毫秒，未来schema拒绝，不以合成fixture推导单位。
- go-keyring [v0.2.8/keyring_unix.go:findItem](https://github.com/zalando/go-keyring/blob/v0.2.8/keyring_unix.go#L54-L77)的属性是`service`和`username`，不是account；本地保留该原API定位参数。标准Chrome/Chromium使用原生application属性，依据[Chromium147 key_storage_libsecret.cc](https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/components/os_crypt/sync/key_storage_libsecret.cc)的schema与[固定Chromium提交8ba1bad:CreateServiceInternal](https://chromium.googlesource.com/chromium/src/+/8ba1bad80dc22235693a0dd41fe55c0fd2dbdabd/components/os_crypt/key_storage_linux.cc)的默认chrome/chromium名称；自定义Linux发行版/其它fork原生匹配未实机验证。
- KWallet folder/key沿用原v0.1.0的account+' Keys'/Safe Storage service，并读取networkWallet而不是硬编码wallet。原[Chromium147 key_storage_linux.cc](https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/components/os_crypt/sync/key_storage_linux.cc)定义Chrome Keys/Chrome Safe Storage、Chromium Keys/Chromium Safe Storage；[key_storage_kwallet.cc:GetKeyImpl](https://chromium.googlesource.com/chromium/src/+/refs/tags/147.0.7727.118/components/os_crypt/sync/key_storage_kwallet.cc)按该folder/key读取。argv仅用合成工具验证，未读真实keyring，没有空key fallback。
- modernc v1.58.0：Unix `_unixOpenSharedMemory`的readonly_shm分支跳过O_RDWR|O_CREAT，改O_RDONLY|O_NOFOLLOW；`_unixShmMap`使用PROT_READ；无DMS时READONLY_CANTINIT不truncate。Windows `_winHandleOpen`使用GENERIC_READ但OPEN_ALWAYS，`_winShmMap`虽PAGE_READONLY仍不能保证绝不创建，因此本地拒绝Windows WAL。DB/WAL另由本地xOpen禁止CREATE/WRITE，避免仅靠mode=ro的错误承诺。
- Safari按记录四个字符串offset确定独立section，用128字节固定块读取至NUL；metadata的范围不跨入value。ReaderAt访问范围回归证明不匹配Cookie不读取value；不复制page/record或无条件解析全站values。
- 缺工具=keyringUnavailable；ENOENT/损坏来源=databaseUnreadable；明确权限错误=permissionDenied；未知工具退出/无法取可用secret=cookieUnavailable；ctx取消保持ctx错误。诊断不输出密码、原stderr或路径。

## Chromium未分区ancestor位契约修正

固定Chromium157提交`5cb0fce6746acfc926045c45b23d811d479c49b9`的[CookiePartitionKey::Serialize/FromStorage](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/cookies/cookie_partition_key.cc?format=HTML#114)将未分区Cookie序列化为`('',true)`，空site装载返回无partition key；[DoCommit](https://chromium.googlesource.com/chromium/src/+/5cb0fce6746acfc926045c45b23d811d479c49b9/net/extras/sqlite/sqlite_persistent_cookie_store.cc?format=HTML#1345)原样绑定这两个字段。因此移除metadata SQL中错误的ancestor=0限制，不放行任何非空partition site。

旧TestChromiumFiltersBeforePermissionAndDecryption的cross=1排除项改为真正非空site，原host/path/expiry/白名单/权限保护断言保留。新增唯一合法v10签名行经真实CBC/host hash与现有合成secrettool的Get回归，以及仅plain合成值的公共DiscoverProfiles→ImportSession回归；cross=0正例保留，非空site的两个ancestor值用NULL value/unsupported cipher锁住取值前排除。确切红绿/race命令见../../../docs/cookie-import-fix.md。没有真实Cookie/Keychain/账号/浏览器验证，不增加生产testenv、保护绕过或密码学变更。
