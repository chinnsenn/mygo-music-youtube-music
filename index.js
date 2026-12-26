// YouTube Music, for personal use. The catalog comes from the API its website
// calls. A track's audio is found as YouTube's app for the Vision Pro asks for
// it, which is given addresses that play as they are, and ffmpeg turns it into
// the MP3 the app can play, as neither AAC nor Opus is something it decodes.
// Should YouTube stop answering that app, yt-dlp finds the audio instead, if
// it's installed. Your library uses the browser Profile you explicitly import
// and authorize the helper to read once in each later plugin session.

const site = "https://music.youtube.com";
const webUA =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36";

// What the plugin says is in the listener's language, from locales/zh-CN.json.
const t = host.t;

function fail(code, message) {
  const e = new Error(message);
  e.code = code;
  return e;
}

// 认证记录一次替换；只有明确手动导入的source才授权下次同源读取。
let sessionEpoch = 0;
let storageReady = false;
let authReady = false;
let authTask = null;
const cookie = () => storedAuth()?.cookie || "";

function validSource(source) {
  return source !== null && typeof source === "object" && !Array.isArray(source)
    && typeof source.browser === "string" && /^(chrome|chromium|edge|brave|arc|vivaldi|opera|firefox|safari)$/.test(source.browser)
    && typeof source.profile === "string" && /^[0-9a-f]{64}$/.test(source.profile);
}

function storedAuth() {
  let record;
  try {
    record = host.storage.get("authSession");
  } catch {
    throw signInError("storage");
  }
  if (record == null) return null;
  if (typeof record !== "object" || Array.isArray(record) || typeof record.cookie !== "string"
    || typeof record.accountHandle !== "string" || record.source !== null && !validSource(record.source)) throw signInError("storage");
  return record;
}

function writeAuth(record) {
  const previous = storedAuth();
  try {
    host.storage.set("authSession", record);
  } catch {
    // 宿主set先改内存再落盘；保存失败补偿旧值，补偿失败也明确报storage。
    try {
      if (previous === null) host.storage.remove("authSession");
      else host.storage.set("authSession", previous);
    } catch {
      throw signInError("storage");
    }
    throw signInError("storage");
  }
}

// 首次认证或手动登录才迁移；模块加载及普通getter不读旧键、不授予auto。
function migrateAuth() {
  if (storageReady) return;
  if (!storedAuth()) {
    let old;
    try {
      old = host.storage.get("cookie");
    } catch {
      throw signInError("storage");
    }
    if (old != null && old !== "") {
      if (typeof old !== "string") throw signInError("storage");
      writeAuth({ cookie: old, source: null, accountHandle: "" });
      try {
        host.storage.remove("cookie");
      } catch {
        throw signInError("storage");
      }
    }
  }
  storageReady = true;
}

function commitAuth(record) {
  writeAuth(record);
  sessionEpoch++;
  likedSet = null;
  storageReady = true;
  authReady = true;
  authTask = null;
}

function currentSession(epoch, session) {
  if (sessionEpoch !== epoch || cookie() !== session) throw fail("unavailable", t("The session request is no longer current"));
}

function ensureAuth() {
  if (signingIn?.operation === "signIn") return Promise.resolve(null);
  if (authReady) return Promise.resolve(null);
  if (authTask) return authTask;
  try {
    migrateAuth();
    const record = storedAuth();
    if (!record?.source) {
      authReady = true;
      return Promise.resolve(null);
    }
    if (!record.accountHandle) throw signInError("identityRequired");
    authTask = importSession("importSelected", record.source, record);
  } catch (error) {
    authTask = Promise.reject(error);
  }
  return authTask;
}

function cookieValue(name, session = cookie()) {
  for (const part of session.split(";")) {
    const at = part.indexOf("=");
    if (part.slice(0, at).trim() === name) return part.slice(at + 1).trim();
  }
  return "";
}

async function needAccount() {
  await ensureAuth();
  if (!cookie()) throw fail("signIn");
}

function sha1(text) {
  const bytes = [...new TextEncoder().encode(text)];
  const bits = bytes.length * 8;
  bytes.push(0x80);
  while (bytes.length % 64 !== 56) bytes.push(0);
  for (let i = 7; i >= 0; i--) bytes.push(i >= 4 ? 0 : (bits >>> (i * 8)) & 0xff);
  const rotl = (x, n) => (x << n) | (x >>> (32 - n));
  const h = [0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476, 0xc3d2e1f0];
  for (let at = 0; at < bytes.length; at += 64) {
    const w = [];
    for (let i = 0; i < 16; i++) {
      w[i] = (bytes[at + i * 4] << 24) | (bytes[at + i * 4 + 1] << 16) | (bytes[at + i * 4 + 2] << 8) | bytes[at + i * 4 + 3];
    }
    for (let i = 16; i < 80; i++) w[i] = rotl(w[i - 3] ^ w[i - 8] ^ w[i - 14] ^ w[i - 16], 1);
    let [a, b, c, d, e] = h;
    for (let i = 0; i < 80; i++) {
      const [f, k] =
        i < 20 ? [(b & c) | (~b & d), 0x5a827999]
        : i < 40 ? [b ^ c ^ d, 0x6ed9eba1]
        : i < 60 ? [(b & c) | (b & d) | (c & d), 0x8f1bbcdc]
        : [b ^ c ^ d, 0xca62c1d6];
      const t = (rotl(a, 5) + f + e + k + w[i]) | 0;
      [e, d, c, b, a] = [d, c, rotl(b, 30), a, t];
    }
    [a, b, c, d, e].forEach((v, i) => (h[i] = (h[i] + v) | 0));
  }
  return h.map((v) => (v >>> 0).toString(16).padStart(8, "0")).join("");
}

// What the website sends to say whose session this is, to the site at origin.
function authHeaders(origin = site, session = cookie()) {
  const sapisid = cookieValue("__Secure-3PAPISID", session) || cookieValue("SAPISID", session);
  if (!sapisid) return {};
  const now = Math.floor(Date.now() / 1000);
  return {
    cookie: session,
    authorization: `SAPISIDHASH ${now}_${sha1(`${now} ${sapisid} ${origin}`)}`,
    "x-goog-authuser": "0",
  };
}

function clientVersion() {
  const d = new Date().toISOString().slice(0, 10).replaceAll("-", "");
  return `1.${d}.01.00`;
}

// The apps the service tells apart, as a request says it's from one of them.
const remix = {
  get client() {
    // YouTube's own titles, such as its shelves', come in the listener's language.
    return { clientName: "WEB_REMIX", clientVersion: clientVersion(), hl: host.language() === "zh-CN" ? "zh-CN" : "en" };
  },
};

// Its Android app, which is told when each line of the lyrics is sung, where
// the website only gets the words.
const android = {
  client: { clientName: "ANDROID_MUSIC", clientVersion: "7.21.50", androidSdkVersion: 34 },
  headers: { "user-agent": "com.google.android.apps.youtube.music/7.21.50 (Linux; U; Android 14) gzip" },
};

// YouTube's app for the Vision Pro, which is given audio at addresses that need
// no signature worked out, nor YouTube's JavaScript run. It asks as a visitor:
// a session is turned down.
const visionUA =
  "Mozilla/5.0 (Macintosh; Intel Mac OS X 15_7_3) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15";
const visionOS = (visitor) => ({
  client: {
    clientName: "VISIONOS",
    clientVersion: "1.02",
    deviceMake: "Apple",
    deviceModel: "RealityDevice17,1",
    userAgent: visionUA,
    osName: "visionOS",
    osVersion: "26.5.23O471",
    visitorData: visitor,
  },
  headers: {
    "user-agent": visionUA,
    "x-goog-visitor-id": visitor,
    "x-youtube-client-name": "101",
    "x-youtube-client-version": "1.02",
  },
  anonymous: true,
});

// 普通认证请求先等待首次同源读取；显式候选及匿名请求不等待该任务。
async function call(endpoint, body, as = remix, session, completedWrite = false) {
  const candidate = session !== undefined;
  if (!candidate && !as.anonymous) {
    await ensureAuth();
    session = cookie();
  }
  const epoch = sessionEpoch;
  let res;
  try {
    res = await fetch(`${site}/youtubei/v1/${endpoint}?prettyPrint=false`, {
      method: "POST",
      headers: {
        "content-type": "application/json",
        "user-agent": webUA,
        origin: site,
        "x-origin": site,
        ...(as.anonymous ? {} : authHeaders(site, session)),
        ...as.headers,
      },
      body: JSON.stringify({ context: { client: as.client }, ...body }),
    });
  } catch (error) {
    if (!candidate && !as.anonymous) currentSession(epoch, session);
    if (candidate) throw accountDiagnostic("YTM_NETWORK");
    throw error;
  }
  if (candidate) {
    const status = res.status;
    if (status === 401) throw accountDiagnostic("YTM_AUTH", status);
    if (!res.ok) throw accountDiagnostic("YTM_HTTP", status);
    let answer;
    try {
      answer = await res.json();
    } catch {
      throw accountDiagnostic("YTM_JSON", status);
    }
    return { answer, status };
  }
  if (!as.anonymous && (!completedWrite || !res.ok)) currentSession(epoch, session);
  if (res.status === 401) {
    if (!as.anonymous) {
      sessionEpoch++;
      likedSet = null;
    }
    throw fail("signIn", t("YouTube Music rejected this session: import the intended profile again"));
  }
  if (!res.ok) throw new Error(`${endpoint}: ${res.status}`);
  // 写操作只需要发送时账号的成功确认；切换后的旧200不改判失败或重发。
  if (completedWrite) return null;
  const answer = await res.json();
  if (!as.anonymous) currentSession(epoch, session);
  return answer;
}

const browseId = (id) => call("browse", { browseId: id });

// Answers are deep and change shape, so what's in them is found by name.

function findAll(node, name, out = []) {
  if (Array.isArray(node)) {
    for (const item of node) findAll(item, name, out);
  } else if (node && typeof node === "object") {
    for (const key of Object.keys(node)) {
      if (key === name) out.push(node[key]);
      else findAll(node[key], name, out);
    }
  }
  return out;
}
const findOne = (node, name) => findAll(node, name)[0];

const textOf = (t) => (t ? t.simpleText || (t.runs || []).map((r) => r.text).join("") : "");

// Covers come in the size asked for in their address.
function imageOf(node) {
  const list = node && findOne(node, "thumbnails");
  const url = list && list.length ? list[list.length - 1].url : "";
  if (!url) return undefined;
  return url.replace(/=w\d+-h\d+[^/]*$/, "=w544-h544-l90-rj");
}

function msOf(text) {
  if (!text || !/^\d+(:\d+)+$/.test(text)) return 0;
  return text.split(":").reduce((sum, n) => sum * 60 + Number(n), 0) * 1000;
}

const pageTypeOf = (nav) =>
  nav?.browseEndpoint?.browseEndpointContextSupportedConfigs?.browseEndpointContextMusicConfig?.pageType || "";

const plainPlaylistId = (id) => (id || "").replace(/^VL/, "");

const creditLabels = /^(songs?|videos?|music video|single|album|ep|artist|playlist|episodes?|podcasts?|歌曲|歌手|音乐人|音樂人|音乐视频|音樂影片|影片|视频|專輯|专辑|單曲|单曲|播放清單|播放列表|歌单|歌單|分集|播客)$/i;
const creditSeparator = /^\s*[•·]\s*$/;
const countValue = /[0-9０-９]+(?:[.,，．\s][0-9０-９]+)*(?:\s*[KMBT千万萬亿億兆])?/;
const countLabel = /plays?|views?|subscribers?|(?:次\s*)?(?:播放|观看|觀看)(?:次数|次數|量)?|(?:位\s*|个\s*|個\s*)?(?:订阅者|訂閱者)/;
const creditCount = new RegExp(`^(?:${countValue.source}\\s*(?:${countLabel.source})|(?:${countLabel.source})\\s*[:：]?\\s*${countValue.source})$`, "i");

const textRuns = (text) => text?.runs || (text?.simpleText ? text.simpleText.split(/(\s+[•·]\s+)/).map((text) => ({ text })) : []);
const rowCreditRuns = (columns) => columns.slice(1).flatMap((column) => [...textRuns(column), { text: "•" }]);

// What a line of credits names: who, on which album, and for how long.
function creditsOf(runs) {
  const out = { artists: [], album: null, duration: 0, names: [] };
  for (const run of runs || []) {
    const text = run.text;
    if (!text || /^\s*[•·,&]\s*$/.test(text)) continue;
    const nav = run.navigationEndpoint;
    const type = pageTypeOf(nav);
    if (type === "MUSIC_PAGE_TYPE_ARTIST" || type === "MUSIC_PAGE_TYPE_USER_CHANNEL") {
      out.artists.push({ id: nav.browseEndpoint.browseId, name: text });
    } else if (type === "MUSIC_PAGE_TYPE_ALBUM" || type === "MUSIC_PAGE_TYPE_AUDIOBOOK") {
      out.album = { id: nav.browseEndpoint.browseId, name: text };
    } else {
      const duration = msOf(text);
      if (duration) out.duration = duration;
      else out.names.push(text);
    }
  }
  return out;
}

// Unlinked artist text can span several runs within one bullet-separated field.
function plainArtistOf(runs) {
  let name = "";
  let linked = false;
  for (let i = 0; i <= runs.length; i++) {
    const run = runs[i];
    if (run && !creditSeparator.test(run.text || "")) {
      linked ||= Boolean(run.navigationEndpoint?.browseEndpoint);
      if (!linked) name += run.text || "";
      continue;
    }
    const candidate = name.trim();
    if (!linked && candidate && !/^[,&]$/.test(candidate) && !creditLabels.test(candidate) &&
      !msOf(candidate) && !/^\d{4}$/.test(candidate) && !creditCount.test(candidate)) return candidate;
    name = "";
    linked = false;
  }
  return "";
}

function trackCredits(runs, fallbackArtist) {
  const credits = creditsOf(runs);
  if (!credits.artists.length) {
    const name = plainArtistOf(runs);
    if (name) credits.artists.push({ id: "", name });
    else if (fallbackArtist) credits.artists.push(fallbackArtist);
  }
  return credits;
}

function trackFrom(id, name, credits, image, unavailable) {
  return {
    id,
    name,
    artists: credits.artists,
    album: credits.album ? { ...credits.album, imageUrl: image } : { id: "", name: "", imageUrl: image },
    duration: credits.duration,
    url: `${site}/watch?v=${id}`,
    unavailable: unavailable || undefined,
  };
}

// A row of a list: a song, or what a search for other things finds.
function rowOf(r) {
  const columns = (r.flexColumns || []).map((c) => c.musicResponsiveListItemFlexColumnRenderer?.text);
  const name = textOf(columns[0]);
  const nav = columns[0]?.runs?.[0]?.navigationEndpoint;
  const videoId = r.playlistItemData?.videoId || nav?.watchEndpoint?.videoId;
  const runs = rowCreditRuns(columns);
  const image = imageOf(r.thumbnail);
  if (videoId) {
    const credits = trackCredits(runs);
    const fixed = r.fixedColumns?.[0]?.musicResponsiveListItemFixedColumnRenderer?.text;
    credits.duration = credits.duration || msOf(textOf(fixed));
    const grey = r.musicItemRendererDisplayPolicy === "MUSIC_ITEM_RENDERER_DISPLAY_POLICY_GREY_OUT";
    return { kind: "track", value: trackFrom(videoId, name, credits, image, grey) };
  }
  const target = r.navigationEndpoint;
  return collectionOf(target, name, runs, image);
}

// A card: anything at all, by where it leads.
function cardOf(r) {
  const name = textOf(r.title);
  const runs = textRuns(r.subtitle);
  const image = imageOf(r.thumbnailRenderer);
  const nav = r.navigationEndpoint;
  if (nav?.watchEndpoint?.videoId) {
    return { kind: "track", value: trackFrom(nav.watchEndpoint.videoId, name, trackCredits(runs), image) };
  }
  return collectionOf(nav, name, runs, image);
}

function collectionOf(nav, name, runs, image) {
  const id = nav?.browseEndpoint?.browseId;
  if (!id) return null;
  const credits = creditsOf(runs);
  switch (pageTypeOf(nav)) {
    case "MUSIC_PAGE_TYPE_ARTIST":
    case "MUSIC_PAGE_TYPE_USER_CHANNEL":
      return { kind: "artist", value: { id, name, imageUrl: image } };
    case "MUSIC_PAGE_TYPE_ALBUM":
    case "MUSIC_PAGE_TYPE_AUDIOBOOK":
      return { kind: "album", value: { id, name, imageUrl: image, artists: credits.artists, released: credits.names.find((n) => /^\d{4}$/.test(n)) } };
    case "MUSIC_PAGE_TYPE_PLAYLIST":
      return { kind: "playlist", value: { id: plainPlaylistId(id), name, imageUrl: image, owner: credits.artists[0]?.name || credits.names[1] || "" } };
  }
  return null;
}

function itemsOf(list) {
  const out = [];
  for (const item of list || []) {
    const row = item.musicResponsiveListItemRenderer;
    const card = item.musicTwoRowItemRenderer;
    const got = row ? rowOf(row) : card ? cardOf(card) : null;
    if (got) out.push(got);
  }
  return out;
}

const ofKind = (items, kind) => items.filter((i) => i.kind === kind).map((i) => i.value);

// Some lists leave out how long a song is, and the app needs that to seek and
// to know when it ends. The queue answers for many at once.
async function withDurations(tracks) {
  const missing = tracks.filter((t) => !t.duration).map((t) => t.id);
  if (!missing.length) return tracks;
  const known = {};
  try {
    const r = await call("music/get_queue", { videoIds: [...new Set(missing)].slice(0, 100) });
    for (const v of findAll(r, "playlistPanelVideoRenderer")) known[v.videoId] = msOf(textOf(v.lengthText));
  } catch (e) {
    console.warn(`get_queue: ${e.message}`);
  }
  for (const t of tracks) t.duration = t.duration || known[t.id] || 0;
  return tracks;
}

function shelfTitle(shelf) {
  return textOf(shelf.title) || textOf(findOne(shelf.header, "title"));
}

// The sections of a page of shelves, in their order.
async function sectionsOf(answer) {
  const sections = [];
  for (const list of findAll(answer, "sectionListRenderer").concat(findAll(answer, "sectionListContinuation"))) {
    for (const entry of list.contents || []) {
      const shelf =
        entry.musicCarouselShelfRenderer || entry.musicShelfRenderer || entry.musicPlaylistShelfRenderer || entry.gridRenderer;
      if (!shelf) continue;
      const items = itemsOf(shelf.contents || shelf.items);
      if (!items.length) continue;
      sections.push({
        title: shelfTitle(shelf),
        tracks: await withDurations(ofKind(items, "track")),
        albums: ofKind(items, "album"),
        artists: ofKind(items, "artist"),
        playlists: ofKind(items, "playlist"),
      });
    }
  }
  return sections;
}

// A next page's token, in either of the ways it's given.
function nextToken(node) {
  if (!node) return "";
  const old = findOne(node, "nextContinuationData");
  if (old?.continuation) return old.continuation;
  return findOne(node, "continuationCommand")?.token || "";
}

// The app asks for pages by how much it has, the service by a token: this is
// which token goes with how much.
const tokens = new Map();
function pageToken(key, offset) {
  return offset > 0 ? tokens.get(`${key}\0${offset}`) : null;
}
function keepToken(key, offset, token) {
  if (token) tokens.set(`${key}\0${offset}`, token);
  return Boolean(token);
}

// What a page's rows are, and its next token. Those of a next page aren't where
// the first page's are.
function rowsOf(answer) {
  const further = findOne(answer, "onResponseReceivedActions") || findOne(answer, "musicShelfContinuation") || findOne(answer, "musicPlaylistShelfContinuation");
  if (further) {
    const list = findAll(further, "continuationItems")[0] || further.contents || [];
    return { items: itemsOf(list), token: nextToken(further) };
  }
  const shelf = findOne(answer, "musicPlaylistShelfRenderer") || findOne(answer, "musicShelfRenderer");
  return { items: itemsOf(shelf?.contents), token: nextToken(shelf) };
}

// Account.

// 公共Account不带认证绑定字段；handle只取明确的channelHandle，绝不回退昵称。
function accountFromHeader(header, name) {
  const accountHandle = textOf(header.channelHandle);
  return { account: { id: accountHandle || name, name, imageUrl: imageOf(header.accountPhoto) }, accountHandle };
}

async function readAccount() {
  await ensureAuth();
  const session = cookie();
  const epoch = sessionEpoch;
  if (!session) return null;
  const answer = await call("account/account_menu", {});
  if (sessionEpoch !== epoch || cookie() !== session) throw fail("unavailable", t("The account request is no longer current"));
  const header = findOne(answer, "activeAccountHeaderRenderer");
  return header ? accountFromHeader(header, textOf(header.accountName)) : null;
}

async function validateCandidateAccount(session) {
  const { answer, status } = await call("account/account_menu", {}, remix, session);
  try {
    if (!answer || typeof answer !== "object" || Array.isArray(answer)) throw accountDiagnostic("YTM_FORMAT", status);
    const header = findOne(answer, "activeAccountHeaderRenderer");
    if (header == null) throw accountDiagnostic("YTM_HEADER", status);
    if (typeof header !== "object" || Array.isArray(header)) throw accountDiagnostic("YTM_FORMAT", status);
    const accountName = header.accountName;
    if (accountName != null && (typeof accountName !== "object" || Array.isArray(accountName))) {
      throw accountDiagnostic("YTM_FORMAT", status);
    }
    const { simpleText, runs } = accountName ?? {};
    if (simpleText != null && typeof simpleText !== "string" ||
        !simpleText && runs != null && (!Array.isArray(runs) || runs.some(run => typeof run?.text !== "string"))) {
      throw accountDiagnostic("YTM_FORMAT", status);
    }
    const name = textOf(accountName);
    if (!name.trim()) throw accountDiagnostic("YTM_NAME", status);
    const account = accountFromHeader(header, name);
    if (typeof account.accountHandle !== "string") throw accountDiagnostic("YTM_FORMAT", status);
    return account;
  } catch (error) {
    if (error instanceof SignInFailure) throw error;
    throw accountDiagnostic("YTM_FORMAT", status);
  }
}

export async function account() {
  const initializing = !authReady;
  const me = await ensureAuth();
  if (initializing && me) return me;
  return (await readAccount())?.account || null;
}

const sessionProgram = {
  darwin: "bin/browser-session.app/Contents/MacOS/browser-session",
  linux: "bin/browser-session",
  windows: "bin/browser-session.exe",
};
const sessionCookieNames = new Set([
  "SID", "HSID", "SSID", "APISID", "SAPISID", "LOGIN_INFO",
  "__Secure-1PSID", "__Secure-3PSID", "__Secure-1PAPISID", "__Secure-3PAPISID", "__Secure-1PSIDTS", "__Secure-3PSIDTS",
]);
const sessionEncoder = new TextEncoder();
const sessionControls = /[\u0000-\u001f\u007f-\u009f\u2028\u2029\u202a-\u202e\u2066-\u2069]/;
const signInMessages = {
  cancelled: "Browser session sign-in was cancelled",
  timeout: "Browser session sign-in timed out; your previous account is unchanged",
  protocol: "The browser session helper returned an invalid result",
  noResult: "The browser session helper stopped without a result",
  extraResult: "The browser session helper returned more than one result",
  process: "The browser session helper exited unexpectedly",
  install: "The browser session helper is missing or cannot start; install the complete plugin package",
  grant: "Allow YTM Go to start programs in its settings",
  storage: "The saved browser session could not be read or updated",
  unsupportedProtocol: "The browser session helper uses an unsupported protocol; update the complete plugin package",
  invalidRequest: "The browser session helper rejected the session request",
  unsupportedPlatform: "Browser session sign-in is not available on this platform",
  noProfiles: "No readable browser profiles were found",
  profileUnavailable: "The remembered browser profile is unavailable; select and import a profile manually",
  identityRequired: "The remembered account has no reliable handle; import the profile manually to confirm the account",
  accountChanged: "The account in the remembered profile has changed; import it manually to confirm the account",
  permissionDenied: "Browser permission was denied; allow access and try again",
  keyringUnavailable: "The browser keyring or keyring tool is unavailable",
  databaseUnreadable: "The selected browser session database could not be read",
  unsupportedEncryption: "The selected browser session encryption is not supported",
  cookieUnavailable: "No usable YouTube Music session could be imported; it may be signed out, expired, or unreadable",
  ambiguousCookies: "The selected profile has conflicting session cookies",
  inputClosed: "The browser session helper input pipe closed unexpectedly",
  uiUnavailable: "The browser profile selection window could not open",
  internalError: "The browser session helper could not complete sign-in",
};
const sessionErrorCodes = new Set([
  "unsupportedProtocol", "invalidRequest", "unsupportedPlatform", "noProfiles", "permissionDenied",
  "databaseUnreadable", "unsupportedEncryption", "cookieUnavailable", "ambiguousCookies", "timeout", "inputClosed", "uiUnavailable", "internalError",
  "keyringUnavailable", "profileUnavailable",
]);
let signInGeneration = 0;
let signingIn = null;

class SignInFailure extends Error {
  constructor(reason, message) {
    super(message);
    this.code = reason === "install" || reason === "grant" ? "setup" : reason;
    this.sessionFailure = reason;
  }
}

function signInError(reason) {
  if (!Object.prototype.hasOwnProperty.call(signInMessages, reason)) reason = "process";
  return new SignInFailure(reason, t(signInMessages[reason]));
}

const accountDiagnosticMessages = {
  YTM_AUTH: "YouTube Music rejected the imported session",
  YTM_HTTP: "YouTube Music returned an account service error",
  YTM_NETWORK: "Could not reach the YouTube Music account service",
  YTM_JSON: "Could not read the YouTube Music account response as JSON",
  YTM_HEADER: "YouTube Music did not return an active account",
  YTM_NAME: "YouTube Music did not return an account name",
  YTM_FORMAT: "YouTube Music returned an unexpected account format",
};

function accountDiagnostic(token, status) {
  const reason = token === "YTM_HTTP" || token === "YTM_NETWORK" ? "network" : "validation";
  const http = Number.isInteger(status) && status >= 100 && status <= 599 ? ` · HTTP ${status}` : "";
  return new SignInFailure(reason, `[${token}${http}] ${t(accountDiagnosticMessages[token])}`);
}

function stopSessionProgram(job) {
  if (!job.proc || job.exited || job.stopped) return;
  job.stopped = true;
  try {
    job.proc.kill();
  } catch {
    if (!job.outputError) job.outputError = signInError("process");
  }
}

function invalidateSignIn(reason = signInError("cancelled")) {
  signInGeneration++;
  const job = signingIn;
  signingIn = null;
  if (!job) return;
  job.reason = reason;
  job.reject(reason);
  stopSessionProgram(job);
}

function currentSignIn(job) {
  if (job.reason || signingIn !== job || signInGeneration !== job.generation) throw job.reason || signInError("cancelled");
  if (job.operation === "importSelected" && !job.committed) {
    const current = storedAuth();
    if (sessionEpoch !== job.epoch || !current || current.cookie !== job.before.cookie || current.accountHandle !== job.before.accountHandle
      || current.source?.browser !== job.source.browser || current.source?.profile !== job.source.profile) throw signInError("cancelled");
  }
}

// Scan flat JSON tokens before parsing so even escaped duplicate keys fail.
function sessionResult(line) {
  const token = /"(?:[^"\\\u0000-\u001f]|\\(?:["\\/bfnrt]|u[0-9a-fA-F]{4}))*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null/y;
  const keys = new Set();
  let at = 0;
  const space = () => { while (/[ \t\r\n]/.test(line[at] || "")) at++; };
  const take = (character) => {
    space();
    if (line[at++] !== character) throw signInError("protocol");
  };
  const next = () => {
    space();
    token.lastIndex = at;
    const match = token.exec(line);
    if (!match) throw signInError("protocol");
    at = token.lastIndex;
    return match[0];
  };
  try {
    take("{");
    space();
    if (line[at] !== "}") {
      for (;;) {
        const rawKey = next();
        if (!rawKey.startsWith('"')) throw signInError("protocol");
        const key = JSON.parse(rawKey);
        if (keys.has(key)) throw signInError("protocol");
        keys.add(key);
        take(":");
        const value = next();
        if (key === "protocol" && value !== "2") throw signInError("protocol");
        space();
        if (line[at] === "}") break;
        take(",");
      }
    }
    take("}");
    space();
    if (at !== line.length) throw signInError("protocol");
    const result = JSON.parse(line);
    const fields = result.status === "ok" ? ["protocol", "status", "cookie", "browser", "profile"]
      : result.status === "cancelled" ? ["protocol", "status"]
      : result.status === "error" ? ["protocol", "status", "code", "message"] : [];
    if (result.protocol !== 2 || keys.size !== fields.length || !fields.every((key) => keys.has(key))) throw signInError("protocol");
    if (result.status === "ok") {
      if (!/^(chrome|chromium|edge|brave|arc|vivaldi|opera|firefox|safari)$/.test(result.browser) || typeof result.browser !== "string"
        || typeof result.profile !== "string" || !/^[0-9a-f]{64}$/.test(result.profile)
        || typeof result.cookie !== "string" || !result.cookie || sessionEncoder.encode(result.cookie).length > 32768 || sessionControls.test(result.cookie)) throw signInError("protocol");
      const names = new Set();
      for (const part of result.cookie.split(";")) {
        const pair = part.replace(/^ +/, "");
        const equal = pair.indexOf("=");
        const name = pair.slice(0, equal);
        const value = pair.slice(equal + 1);
        if (equal < 1 || !sessionCookieNames.has(name) || names.has(name) || !/^[\x21\x23-\x2b\x2d-\x3a\x3c-\x5b\x5d-\x7e]+$/.test(value)) throw signInError("protocol");
        names.add(name);
      }
    } else if (result.status === "error") {
      if (!sessionErrorCodes.has(result.code) || typeof result.message !== "string" || !result.message
        || sessionEncoder.encode(result.message).length > 512 || sessionControls.test(result.message)) throw signInError("protocol");
    }
    return result;
  } catch {
    throw signInError("protocol");
  }
}

async function drainSessionProgram(job) {
  let result;
  let lines = 0;
  try {
    for (let line; (line = await job.proc.readLine()) !== null;) {
      if (job.outputError) continue;
      lines++;
      // UTF-8 cannot be shorter than the UTF-16 length. Reject cheaply before
      // allocating bytes; readLine cannot expose whether the final LF existed.
      if (lines > 1 || line.length > 65535 || sessionEncoder.encode(line).length + 1 > 65536) {
        job.outputError = signInError(lines > 1 ? "extraResult" : "protocol");
        result = undefined;
        stopSessionProgram(job);
        continue;
      }
      result = line;
    }
  } catch {
    if (!job.outputError) job.outputError = signInError("process");
    stopSessionProgram(job);
  }
  return result;
}

export async function signIn() {
  invalidateSignIn();
  migrateAuth();
  return importSession("signIn", storedAuth()?.source);
}

// 两个操作共用一次spawn/drain/wait和270秒取消边界，自动操作没有登录提示。
function importSession(operation, source, before) {
  const job = {
    operation, generation: signInGeneration, epoch: sessionEpoch,
    source: source ? { browser: source.browser, profile: source.profile } : null,
    before: before ? { cookie: before.cookie, accountHandle: before.accountHandle } : null,
    exited: false, stopped: false, committed: false, reason: null,
  };
  const cancelled = new Promise((_, reject) => { job.reject = reject; });
  signingIn = job;
  job.timer = setTimeout(() => {
    if (signingIn === job) invalidateSignIn(signInError("timeout"));
  }, 270000);
  // 先登记共享promise再执行提示/进程动作，避免同步回调看到半个任务。
  const work = Promise.resolve().then(async () => {
    try {
      currentSignIn(job);
      const program = sessionProgram[host.platform];
      if (!program) throw signInError("unsupportedPlatform");
      if (operation === "signIn") host.signInPrompt({ text: t("Choose a browser profile, then Import and remember to authorize future automatic reads. Closing this prompt does not cancel sign-in.") });
      try {
        job.proc = host.spawn(program, []);
      } catch (error) {
        throw signInError(/hasn't allowed|needs the process permission|isn't one of the programs/.test(error.message || "") ? "grant" : "install");
      }
      try {
        job.wait = job.proc.wait().then((code) => { job.exited = true; return code; }, () => {
          job.outputError = signInError("process");
          stopSessionProgram(job);
          return null;
        });
        job.output = drainSessionProgram(job);
        const request = { protocol: 2, operation, language: host.language() };
        if (job.source) {
          request.browser = job.source.browser;
          request.profile = job.source.profile;
        }
        job.proc.write(JSON.stringify(request) + "\n");
        job.proc.closeStdin();
      } catch {
        throw signInError("inputClosed");
      }
      const line = await job.output;
      const code = await job.wait;
      currentSignIn(job);
      if (job.outputError) throw job.outputError;
      if (line === undefined) throw signInError("noResult");
      const result = sessionResult(line);
      if (code !== (result.status === "error" ? 1 : 0)) throw signInError("process");
      if (result.status === "cancelled") throw signInError("cancelled");
      if (result.status === "error") throw signInError(result.code);
      if (operation === "importSelected" && (result.browser !== job.source.browser || result.profile !== job.source.profile)) throw signInError("protocol");
      const me = await validateCandidateAccount(result.cookie);
      currentSignIn(job);
      if (operation === "importSelected") {
        if (!me.accountHandle) throw signInError("identityRequired");
        if (me.accountHandle !== job.before.accountHandle) throw signInError("accountChanged");
      }
      commitAuth({ cookie: result.cookie, source: { browser: result.browser, profile: result.profile }, accountHandle: me.accountHandle });
      job.committed = true;
      return me.account;
    } catch (error) {
      job.failure = job.reason || (error instanceof SignInFailure ? error : signInError("process"));
      throw job.failure;
    } finally {
      stopSessionProgram(job);
      for (const pending of [job.output, job.wait]) {
        if (!pending) continue;
        try { await pending; } catch {
          if (!job.failure && !job.reason && !job.outputError) job.outputError = signInError("process");
        }
      }
      clearTimeout(job.timer);
      if (!job.failure && !job.reason && !job.outputError) currentSignIn(job);
      if (signingIn === job) signingIn = null;
      if (!job.failure && !job.reason && job.outputError) throw job.outputError;
    }
  });
  job.promise = Promise.race([work, cancelled]);
  return job.promise;
}

export function signOut() {
  endSession();
}


function endSession() {
  invalidateSignIn();
  sessionEpoch++;
  likedSet = null;
  storageReady = true;
  authReady = true;
  authTask = null;
  let error;
  for (const key of ["cookie", "authSession"]) {
    try {
      host.storage.remove(key);
    } catch {
      error = signInError("storage");
    }
  }
  if (error) throw error;
}

// Pages.

export async function home() {
  await ensureAuth();
  const epoch = sessionEpoch, session = cookie();
  const answer = await browseId("FEmusic_home");
  const sections = await sectionsOf(answer);
  // It comes in a few pages. Two more make a page that's worth scrolling.
  let token = nextToken(findOne(answer, "sectionListRenderer"));
  for (let i = 0; token && i < 2; i++) {
    const more = await call("browse", { continuation: token });
    sections.push(...(await sectionsOf(more)));
    token = nextToken(findOne(more, "sectionListContinuation"));
  }
  currentSession(epoch, session);
  return { title: t("Home"), sections };
}

export async function browse({ page }) {
  const ids = { charts: ["FEmusic_charts", "Charts"], new: ["FEmusic_new_releases", "New Releases"] };
  const known = ids[page];
  if (known) return { title: t(known[1]), sections: await sectionsOf(await browseId(known[0])) };
  throw fail("unavailable", t("no such page"));
}

// Search stays separate from browse/library parsing and their continuation map.
// WEB_REMIX's chips select songs, albums, artists, all playlists and videos.
const filters = {
  tracks: "EgWKAQIIAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
  albums: "EgWKAQIYAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
  artists: "EgWKAQIgAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
  playlists: "Eg-KAQwIABAAGAAgACgBMABqChAEEAMQCRAFEAo=",
  videos: "EgWKAQIQAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
};
const searchKinds = { track: "tracks", album: "albums", artist: "artists", playlist: "playlists" };
const searchHeadings = { track: "Songs", album: "Albums", artist: "Artists", playlist: "Playlists" };

function searchItem(renderer, card = false, artist) {
  const columns = (renderer.flexColumns || []).map((c) => c.musicResponsiveListItemFlexColumnRenderer?.text);
  const title = card ? renderer.title : columns[0];
  const name = textOf(title);
  const titleNav = title?.runs?.find((r) => r.navigationEndpoint)?.navigationEndpoint;
  const play = renderer.overlay?.musicItemThumbnailOverlayRenderer?.content?.musicPlayButtonRenderer?.playNavigationEndpoint;
  const nav = renderer.onTap || renderer.navigationEndpoint || titleNav;
  const watch = play?.watchEndpoint || nav?.watchEndpoint || titleNav?.watchEndpoint;
  const id = renderer.playlistItemData?.videoId || watch?.videoId;
  const runs = card ? textRuns(renderer.subtitle) : rowCreditRuns(columns);
  const image = imageOf(renderer.thumbnailRenderer || renderer.thumbnail);
  const target = titleNav?.browseEndpoint ? titleNav : renderer.navigationEndpoint?.browseEndpoint ? renderer.navigationEndpoint : nav;
  const collection = collectionOf(target, name, runs, image);
  if (collection) {
    if (collection.kind === "album" && !collection.value.artists.length) collection.value.artists = trackCredits(runs, artist).artists;
    return collection;
  }
  if (id) {
    const credits = trackCredits(runs, artist);
    const fixed = renderer.fixedColumns?.[0]?.musicResponsiveListItemFixedColumnRenderer?.text;
    credits.duration = credits.duration || msOf(textOf(fixed));
    const value = trackFrom(id, name, credits, image,
      renderer.musicItemRendererDisplayPolicy === "MUSIC_ITEM_RENDERER_DISPLAY_POLICY_GREY_OUT");
    const videoType = watch?.watchEndpointMusicSupportedConfigs?.watchEndpointMusicConfig?.musicVideoType || renderer.playlistItemData?.musicVideoType || "";
    const label = runs[0]?.text?.trim() || "";
    return { kind: "track", value, videoType, label: creditLabels.test(label) ? label : "" };
  }
  return null;
}

function searchRoots(answer) {
  const tabs = answer.contents?.tabbedSearchResultsRenderer?.tabs;
  if (tabs) {
    const active = tabs.find((tab) => tab.tabRenderer?.selected) || tabs.find((tab) => tab.tabRenderer?.content);
    return active?.tabRenderer?.content ? [active.tabRenderer.content] : [];
  }
  if (answer.continuationContents) return [answer.continuationContents];
  if (answer.continuationItems) return [{ appendContinuationItemsAction: { continuationItems: answer.continuationItems } }];
  return answer.onResponseReceivedActions || answer.onResponseReceivedEndpoints || (answer.contents ? [answer.contents] : []);
}

function searchAccepts(item, kind) {
  if (!item) return false;
  if (kind === "all") return true;
  if (kind === "videos") return item.kind === "track" && item.videoType !== "MUSIC_VIDEO_TYPE_ATV";
  return searchKinds[item.kind] === kind;
}

function searchSections(roots, kind, ids, offset, seen) {
  const sections = [];
  let run = null;
  function add(item, title) {
    if (!searchAccepts(item, kind)) return;
    const field = searchKinds[item.kind];
    title = title || item.label || t(item.kind === "track" && /^(MUSIC_VIDEO_TYPE_OMV|MUSIC_VIDEO_TYPE_UGC)$/.test(item.videoType) ? "Videos" : searchHeadings[item.kind]);
    const key = `${item.kind}\0${item.value.id}`;
    if ((ids.has(key) && ids.get(key) < offset) || seen.has(key)) return;
    seen.add(key);
    // Mixed shelves are split into consecutive runs: grouping by kind would
    // move a top artist behind its child songs, or reorder a mixed grid.
    if (!run || run.title !== title || !run[field]) {
      run = { title, [field]: [] };
      sections.push(run);
    }
    run[field].push(item.value);
  }
  function visit(node, title = "", artist) {
    if (Array.isArray(node)) {
      for (const child of node) visit(child, title, artist);
      return;
    }
    if (!node || typeof node !== "object") return;
    if (node.musicResponsiveListItemRenderer) return add(searchItem(node.musicResponsiveListItemRenderer, false, artist), title);
    if (node.musicTwoRowItemRenderer) return add(searchItem(node.musicTwoRowItemRenderer, true, artist), title);
    if (node.musicCardShelfRenderer) {
      const card = node.musicCardShelfRenderer;
      const heading = textOf(findOne(card.header, "title")) || title || t("Top result");
      const item = searchItem(card, true, artist);
      add(item, heading);
      visit(card.contents, "", item?.kind === "artist" ? { id: item.value.id, name: item.value.name } : artist);
      return;
    }
    if (node.itemSectionRenderer || node.itemSectionContinuation) {
      const list = node.itemSectionRenderer || node.itemSectionContinuation;
      const heading = shelfTitle(list);
      if (heading) run = null;
      visit(list.contents, heading || title, artist);
      if (heading) run = null;
      return;
    }
    for (const key of ["musicShelfRenderer", "musicShelfContinuation", "musicPlaylistShelfRenderer", "musicPlaylistShelfContinuation", "musicCarouselShelfRenderer", "gridRenderer", "gridContinuation"]) {
      if (!node[key]) continue;
      const shelf = node[key];
      run = null;
      visit(shelf.contents || shelf.items, shelfTitle(shelf) || title, artist);
      run = null;
      return;
    }
    for (const key of ["sectionListRenderer", "sectionListContinuation", "appendContinuationItemsAction", "reloadContinuationItemsCommand"]) {
      if (node[key]) {
        visit(node[key].contents || node[key].continuationItems, title, artist);
        return;
      }
    }
  }
  visit(roots);
  return sections;
}

// Only direct continuations belong to a list. Recursive nextToken would pick
// a Songs shelf's "more" token as the next page of an unfiltered search.
function searchOwnToken(list) {
  for (const continuation of list?.continuations || []) {
    const token = continuation.nextContinuationData?.continuation || continuation.reloadContinuationData?.continuation;
    if (token) return token;
  }
  for (const item of list?.contents || list?.continuationItems || list?.items || []) {
    const token = item.continuationItemRenderer?.continuationEndpoint?.continuationCommand?.token;
    if (token) return token;
  }
  return "";
}

function searchContinuation(roots, kind) {
  let shelfToken = "";
  function visit(node) {
    if (Array.isArray(node)) {
      for (const child of node) {
        const token = visit(child);
        if (token) return token;
      }
      return "";
    }
    if (!node || typeof node !== "object") return "";
    for (const key of ["sectionListRenderer", "sectionListContinuation", "appendContinuationItemsAction", "reloadContinuationItemsCommand"]) {
      if (!node[key]) continue;
      const list = node[key];
      const token = searchOwnToken(list);
      if (token) return token;
      return visit(list.contents || list.continuationItems);
    }
    for (const key of ["musicShelfRenderer", "musicShelfContinuation", "musicPlaylistShelfRenderer", "musicPlaylistShelfContinuation", "gridRenderer", "gridContinuation", "musicCarouselShelfRenderer"]) {
      if (!node[key]) continue;
      if (kind !== "all" && !shelfToken) shelfToken = searchOwnToken(node[key]);
      return "";
    }
    if (node.itemSectionRenderer || node.itemSectionContinuation) {
      const list = node.itemSectionRenderer || node.itemSectionContinuation;
      return searchOwnToken(list) || visit(list.contents);
    }
    return "";
  }
  return visit(roots) || shelfToken;
}

// The host owns result caching. Keep only pagination metadata, scoped to the
// active session; offset zero is always a fresh request, even for the same query.
const searchCache = new Map();
const searchCacheAtMost = 12;
const searchEmptyPagesAtMost = 32;

function searchState(query, kind, offset) {
  const key = JSON.stringify([sessionEpoch, host.language(), kind, query]);
  for (const [oldKey, state] of searchCache) if (state.epoch !== sessionEpoch) searchCache.delete(oldKey);
  let state = offset > 0 ? searchCache.get(key) : null;
  if (!state && offset > 0) throw fail("unavailable", t("Search pagination is no longer available; refresh the search"));
  searchCache.delete(key);
  if (!state) state = { epoch: sessionEpoch, tokens: new Map([[0, ""]]), ids: new Map(), used: new Map(), task: Promise.resolve() };
  searchCache.set(key, state);
  while (searchCache.size > searchCacheAtMost) searchCache.delete(searchCache.keys().next().value);
  return state;
}

async function searchPage(query, kind, offset = 0) {
  await ensureAuth();
  const state = searchState(query, kind, offset);
  const load = async () => {
    if (!state.tokens.has(offset)) throw fail("unavailable", t("Search pagination is no longer available; refresh the search"));
    let token = state.tokens.get(offset);
    if (offset > 0 && !token) return { sections: [], more: false };
    // Repeat requests can emit their own page again. Only IDs from earlier
    // offsets are excluded; the local set also catches duplicates in this call.
    const seen = new Set();
    const used = new Set();
    for (let page = 0; page < searchEmptyPagesAtMost; page++) {
      if (token && used.has(token)) return { sections: [], more: false };
      if (token) used.add(token);
      const body = token ? { continuation: token } : kind === "all" ? { query } : { query, params: filters[kind] };
      const answer = await call("search", body);
      const roots = searchRoots(answer);
      const sections = searchSections(roots, kind, state.ids, offset, seen);
      const count = seen.size;
      const next = searchContinuation(roots, kind);
      const more = Boolean(next && !used.has(next) && (!state.used.has(next) || state.used.get(next) >= offset));
      if (count) {
        const tracks = sections.flatMap((section) => section.tracks || []);
        if (tracks.length) await withDurations(tracks);
        for (const id of seen) if (!state.ids.has(id)) state.ids.set(id, offset);
        for (const usedToken of used) state.used.set(usedToken, offset);
        while (state.used.size > 128) state.used.delete(state.used.keys().next().value);
        if (offset > 0) state.tokens.set(offset, token);
        state.tokens.set(offset + count, more ? next : "");
        // Repeating a recent page is supported without retaining result objects.
        while (state.tokens.size > 128) state.tokens.delete(state.tokens.keys().next().value);
        return { sections, more };
      }
      if (!more) {
        state.tokens.set(offset, "");
        return { sections: [], more: false };
      }
      token = next;
    }
    throw fail("unavailable", t("Search pagination did not produce new results"));
  };
  const task = state.task.then(load);
  state.task = task.then(() => {}, () => {});
  return task;
}

export async function search({ query, kind, offset = 0 }) {
  if (!Object.prototype.hasOwnProperty.call(filters, kind) || kind === "videos") return { [kind]: [], more: false };
  const page = await searchPage(query, kind, offset);
  return { [kind]: page.sections.flatMap((section) => section[kind] || []), more: page.more };
}

export async function searchAll({ query, offset = 0 }) {
  return searchPage(query, "all", offset);
}

export async function searchVideos({ query, offset = 0 }) {
  const page = await searchPage(query, "videos", offset);
  return { tracks: page.sections.flatMap((section) => section.tracks || []), more: page.more };
}

export async function suggest({ query }) {
  const r = await call("music/get_search_suggestions", { input: query });
  return findAll(r, "searchSuggestionRenderer").map((s) => textOf(s.suggestion)).filter(Boolean);
}

// Albums and artists.

function headerOf(answer) {
  return findOne(answer, "musicResponsiveHeaderRenderer") || findOne(answer, "musicDetailHeaderRenderer") || {};
}

async function albumPage({ id }) {
  const answer = await browseId(id);
  const header = headerOf(answer);
  const credits = trackCredits([...textRuns(header.straplineTextOne), { text: "•" }, ...textRuns(header.subtitle)]);
  const album = {
    id,
    name: textOf(header.title),
    imageUrl: imageOf(header.thumbnail),
    artists: credits.artists,
    released: textOf(header.subtitle).match(/\b\d{4}\b/)?.[0],
  };
  const shelf = findOne(answer, "musicShelfRenderer");
  const tracks = ofKind(itemsOf(shelf?.contents), "track").map((t) => ({
    ...t,
    artists: t.artists.length ? t.artists : album.artists,
    album: { id, name: album.name, imageUrl: album.imageUrl },
  }));
  return { album, tracks: await withDurations(tracks) };
}

async function artistPage({ id }) {
  const answer = await browseId(id);
  const header = findOne(answer, "musicImmersiveHeaderRenderer") || findOne(answer, "musicVisualHeaderRenderer") || {};
  const sections = await sectionsOf(answer);
  return {
    artist: { id, name: textOf(header.title), imageUrl: imageOf(header.thumbnail || header.foregroundThumbnail) },
    tracks: sections.flatMap((s) => s.tracks).slice(0, 20),
    albums: sections.flatMap((s) => s.albums),
  };
}

export { albumPage as album, artistPage as artist };

// Playlists and the library.

// A long playlist comes in pages: this many is thousands of songs.
const pagesAtMost = 30;

async function tracksOfAll(answer) {
  const out = [];
  let { items, token } = rowsOf(answer);
  out.push(...ofKind(items, "track"));
  for (let i = 0; token && i < pagesAtMost; i++) {
    ({ items, token } = rowsOf(await call("browse", { continuation: token })));
    out.push(...ofKind(items, "track"));
  }
  return out;
}

async function playlistPage({ id }) {
  const answer = await browseId(`VL${id}`);
  const header = headerOf(answer);
  const tracks = await withDurations(await tracksOfAll(answer));
  return {
    id,
    name: textOf(header.title),
    imageUrl: imageOf(header.thumbnail),
    description: textOf(findOne(header.description, "description") || header.description),
    owner: textOf(header.straplineTextOne),
    trackCount: tracks.length,
    tracks,
  };
}
export { playlistPage as playlist };

// The app loads this for its sidebar as it starts: no account is no playlists,
// rather than asking someone who's only browsing to sign in.
export async function playlists() {
  await ensureAuth();
  if (!cookie()) return [];
  const epoch = sessionEpoch, session = cookie();
  const items = (await sectionsOf(await browseId("FEmusic_liked_playlists"))).flatMap((s) => s.playlists);
  currentSession(epoch, session);
  // Liked Music has an entry of its own, and episodes for later aren't songs.
  return items.filter((p) => p.id !== "LM" && p.id !== "SE").map((p) => ({ ...p, saved: true }));
}

export async function liked({ offset }) {
  await needAccount();
  const epoch = sessionEpoch, session = cookie();
  const token = pageToken("liked", offset);
  if (offset > 0 && !token) return { tracks: [], more: false };
  const answer = token ? await call("browse", { continuation: token }) : await browseId("VLLM");
  const { items, token: next } = rowsOf(answer);
  const tracks = await withDurations(ofKind(items, "track"));
  currentSession(epoch, session);
  return { tracks, more: keepToken("liked", offset + tracks.length, next) };
}

// The service can't say of many songs at once which are liked, so the first few
// pages of liked songs answer, for a few minutes at a time.
let likedSet = null;
let likedAt = 0;
const likedFor = 5 * 60 * 1000;

async function likedIds() {
  const epoch = sessionEpoch;
  if (likedSet && Date.now() - likedAt < likedFor) return likedSet;
  const set = new Set();
  let answer = await browseId("VLLM");
  if (sessionEpoch !== epoch) throw fail("unavailable", t("The likes request is no longer current"));
  let { items, token } = rowsOf(answer);
  for (let i = 0; ; i++) {
    for (const t of ofKind(items, "track")) set.add(t.id);
    if (!token || i >= 5) break;
    answer = await call("browse", { continuation: token });
    if (sessionEpoch !== epoch) throw fail("unavailable", t("The likes request is no longer current"));
    ({ items, token } = rowsOf(answer));
  }
  if (sessionEpoch !== epoch) throw fail("unavailable", t("The likes request is no longer current"));
  likedSet = set;
  likedAt = Date.now();
  return set;
}

export async function isLiked({ ids }) {
  const generation = signInGeneration;
  await ensureAuth();
  if (signInGeneration !== generation) throw fail("unavailable", t("The likes request is no longer current"));
  const epoch = sessionEpoch;
  const set = cookie() ? await likedIds() : new Set();
  if (sessionEpoch !== epoch) throw fail("unavailable", t("The likes request is no longer current"));
  return Object.fromEntries(ids.map((id) => [id, set.has(id)]));
}

export async function like({ id, on }) {
  await needAccount();
  const epoch = sessionEpoch;
  await call(on ? "like/like" : "like/removelike", { target: { videoId: id } }, remix, undefined, true);
  if (sessionEpoch === epoch && likedSet) {
    if (on) likedSet.add(id);
    else likedSet.delete(id);
  }
}

export async function recent() {
  await ensureAuth();
  if (!cookie()) return [];
  const epoch = sessionEpoch, session = cookie();
  const sections = await sectionsOf(await browseId("FEmusic_history"));
  currentSession(epoch, session);
  return sections.flatMap((s) => s.tracks).slice(0, 50);
}

// Radio: songs like the one last played.

const radio = { id: "radio", name: "Radio", description: "Songs like the one you played last." };

export function stations() {
  return [radio];
}

// What's played also goes in your history on YouTube Music, which its
// recommendations are made from, as its own player would put it there.
export async function played({ id }) {
  host.storage.set("lastPlayed", id);
  await ensureAuth();
  if (!cookie()) return;
  try {
    await report(id);
  } catch (e) {
    console.warn(`reporting ${id} as played: ${e.message}`);
  }
}

async function report(id) {
  const epoch = sessionEpoch, session = cookie();
  const r = await call("player", { videoId: id, playbackContext: { contentPlaybackContext: {} } });
  const base = r.playbackTracking?.videostatsPlaybackUrl?.baseUrl;
  if (!base) throw new Error(t("YouTube gave no address to report it to"));
  const url = new URL(base);
  // The session goes with it, so it goes to YouTube alone.
  if (url.protocol !== "https:" || !/(^|\.)youtube\.com$/.test(url.hostname)) {
    throw new Error(`not sending your session to ${url.hostname}`);
  }
  url.searchParams.set("ver", "2");
  url.searchParams.set("c", "WEB_REMIX");
  url.searchParams.set("cpn", playbackNonce());
  currentSession(epoch, session);
  const res = await fetch(url.href, {
    headers: { "user-agent": webUA, referer: `${site}/`, ...authHeaders(url.origin, session) },
  });
  currentSession(epoch, session);
  if (!res.ok) throw new Error(`${res.status}`);
}

// The 16 characters a player sends to tell one playback from another.
function playbackNonce() {
  const alphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_";
  let out = "";
  for (let i = 0; i < 16; i++) out += alphabet[Math.floor(Math.random() * 64)];
  return out;
}

function panelTrack(v) {
  const credits = trackCredits(textRuns(v.longBylineText));
  credits.duration = msOf(textOf(v.lengthText));
  return trackFrom(v.videoId, textOf(v.title), credits, imageOf(v.thumbnail));
}

// Each batch starts from what's playing by then, so a radio drifts as a radio
// does. With nothing played yet, the first song of Home will do. Nothing to go
// on is an empty batch, which the app asks again for: Home isn't the same each time.
export async function stationNext() {
  let seed = host.storage.get("lastPlayed");
  if (!seed) {
    const { sections } = await home();
    seed = sections.flatMap((s) => s.tracks)[0]?.id;
    if (!seed) return [];
  }
  const answer = await call("next", { videoId: seed, playlistId: `RDAMVM${seed}`, isAudioOnly: true, enablePersistentPlaylistPanel: true, tunerSettingValue: "AUTOMIX_SETTING_NORMAL" });
  return findAll(answer, "playlistPanelVideoRenderer").filter((v) => v.videoId !== seed).map(panelTrack);
}

// Lyrics, which the app only shows when they're timed. Better Lyrics times each
// word, where YouTube times each line, so it goes first, and YouTube's are there
// for what it doesn't have.

export async function lyrics({ id }) {
  const next = await call("next", { videoId: id, isAudioOnly: true }, android);
  const playing = findAll(next, "playlistPanelVideoRenderer").find((v) => v.videoId === id);
  const [better, own] = await Promise.allSettled([
    playing ? betterLyrics(panelTrack(playing)) : null,
    youtubeLyrics(next),
  ]);
  if (better.status === "rejected") console.warn(`Better Lyrics: ${better.reason?.message}`);
  if (better.value?.lines.length) return better.value;
  if (own.status === "rejected") throw own.reason;
  return own.value;
}

// Better Lyrics answers only for songs it has kept, and says so with a status:
// none, not kept, or too busy are all no lyrics.
async function betterLyrics(track) {
  const query = new URLSearchParams({ s: track.name, a: track.artists.map((a) => a.name).join(", ") });
  if (track.album.name) query.set("al", track.album.name);
  if (track.duration) query.set("d", String(Math.round(track.duration / 1000)));
  const res = await fetch(`https://api.betterlyrics.org/getLyrics?${query}`, {
    headers: { "user-agent": "MyGo Music (https://github.com/egoist/mygo-music)" },
  });
  if (!res.ok) return null;
  const lines = linesOfTTML((await res.json()).ttml || "");
  return lines.length ? { lines } : null;
}

const entities = { amp: "&", lt: "<", gt: ">", quot: '"', apos: "'" };
const unescapeXML = (s) =>
  s.replace(/&(#x[0-9a-f]+|#\d+|\w+);/gi, (all, e) =>
    e[0] !== "#" ? (entities[e] ?? all) : String.fromCodePoint(e[1] === "x" || e[1] === "X" ? parseInt(e.slice(2), 16) : Number(e.slice(1))),
  );

// A time as TTML writes it, such as 1:02.500 or 62.5, in milliseconds.
function clockOf(value) {
  if (!value) return null;
  const parts = value.trim().replace(/s$/, "").split(":");
  if (parts.length > 3 || parts.some((p) => p === "" || !(Number(p) >= 0))) return null;
  return Math.round(parts.reduce((sum, p) => sum * 60 + Number(p), 0) * 1000);
}

const attrOf = (attrs, name) => attrs.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1];

// The lines of a TTML document: each <p> is a line, and each <span> in it with a
// time is a word, or part of one. The text between them is the spacing, which
// goes with the word before it. A span with no time only groups others, such
// as background vocals, and its words are the line's own.
function linesOfTTML(ttml) {
  const lines = [];
  for (const [, pAttrs, body] of ttml.matchAll(/<p\b([^>]*)>([\s\S]*?)<\/p>/g)) {
    const words = [];
    let text = "";
    let lead = ""; // what comes before the first word
    let word = null; // the word being read, and how many spans deep in it
    let depth = 0;
    for (const [, close, name, attrs, chars] of body.matchAll(/<(\/?)([\w:.-]+)([^>]*?)\/?>|([^<]+)/g)) {
      if (chars !== undefined) {
        const s = unescapeXML(chars);
        text += s;
        if (word) word.text += s;
        else if (words.length) words[words.length - 1].text += s;
        else lead += s;
        continue;
      }
      if (name !== "span") continue;
      if (close) {
        if (word && --depth === 0) {
          words.push(word);
          word = null;
        }
      } else if (word) {
        depth++;
      } else {
        const start = clockOf(attrOf(attrs, "begin"));
        if (start === null) continue;
        word = { start, end: clockOf(attrOf(attrs, "end")) ?? start, text: lead.trimStart() };
        lead = "";
        depth = 1;
      }
    }
    const start = clockOf(attrOf(pAttrs, "begin")) ?? words[0]?.start;
    const end = clockOf(attrOf(pAttrs, "end")) ?? words[words.length - 1]?.end ?? 0;
    text = text.replace(/\s+/g, " ").trim();
    // A line with no time can't be followed.
    if (text && start != null) lines.push({ start, end, text, words: words.length ? words : undefined });
  }
  return lines;
}

async function youtubeLyrics(next) {
  const lyricsId = findAll(next, "browseId").find((b) => /^MPLY/.test(b));
  if (!lyricsId) return { lines: [] };
  const r = await call("browse", { browseId: lyricsId }, android);
  const timed = findOne(r, "timedLyricsData") || [];
  return {
    lines: timed
      .filter((l) => l.lyricLine)
      .map((l) => ({
        start: Number(l.cueRange?.startTimeMilliseconds) || 0,
        end: Number(l.cueRange?.endTimeMilliseconds) || 0,
        text: l.lyricLine,
      })),
  };
}

// Playing.

const installed = {};

// GUI apps don't get a shell's PATH, so where Homebrew installs programs is
// tried too. Those are the places the process permission in plugin.json names,
// so a new one goes there as well. Starting one is the only way a plugin can
// tell it's there.
async function program(name, versionFlag) {
  if (installed[name]) return installed[name];
  const places = [name, `/opt/homebrew/bin/${name}`, `/usr/local/bin/${name}`];
  for (const path of places) {
    try {
      const proc = host.spawn(path, [versionFlag]);
      proc.closeStdin();
      while ((await proc.readLine()) !== null) {}
      if ((await proc.wait()) === 0) {
        installed[name] = path;
        return path;
      }
    } catch (e) {
      if (/allowed/.test(e.message)) {
        throw fail("setup", t("Allow YTM Go to start programs in its settings"));
      }
    }
  }
  return null;
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// Where a track's audio is, and how loud it is. Its address lasts for hours.
const located = new Map();
const locatedFor = 60 * 60 * 1000;

async function locate(id) {
  const known = located.get(id);
  if (known && Date.now() - known.at < locatedFor) return known;
  let found;
  try {
    found = await direct(id);
  } catch (e) {
    // What YouTube won't play, yt-dlp can't either.
    if (e.code === "unavailable") throw e;
    console.warn(`finding ${id}'s audio: ${e.message}`);
    visitor = "";
    found = await throughYtdlp(id, e);
  }
  found.at = Date.now();
  located.set(id, found);
  return found;
}

// A visit gets an ID before it's given any audio, or it's asked if it's a bot.
let visitor = "";

async function visitorData() {
  if (visitor) return visitor;
  const r = await call("visitor_id", {}, { ...remix, anonymous: true });
  visitor = r.responseContext?.visitorData || "";
  if (!visitor) throw new Error(t("YouTube gave this visit no ID"));
  return visitor;
}

// The audio of the highest bit rate, as yt-dlp picks it: in the track's own
// language, and as it was mixed, rather than the copy with its range
// compressed, which YouTube lists beside it.
async function direct(id) {
  const r = await call("player", { videoId: id, contentCheckOk: true, racyCheckOk: true }, visionOS(await visitorData()));
  const status = r.playabilityStatus || {};
  if (status.status !== "OK") {
    const why = status.reason || `YouTube says ${status.status || "nothing"} of this`;
    throw status.status === "UNPLAYABLE" || status.status === "ERROR" ? fail("unavailable", why) : new Error(why);
  }
  let best = null;
  for (const f of r.streamingData?.adaptiveFormats || []) {
    if (!f.mimeType?.startsWith("audio/") || !f.url || f.isDrc) continue;
    if (f.audioTrack && !f.audioTrack.audioIsDefault) continue;
    if (!best || f.bitrate > best.bitrate) best = f;
  }
  if (!best) throw new Error(t("YouTube listed no audio to play as it is"));
  return { url: best.url, http_headers: { "User-Agent": webUA }, gain: gainOf(r.playerConfig?.audioConfig), direct: true };
}

// The app's gain is ReplayGain's, which brings a track to -18 LUFS, and YouTube
// says how loud a track is.
function gainOf(audio) {
  const lkfs = audio?.trackAbsoluteLoudnessLkfs ?? audio?.perceptualLoudnessDb;
  if (typeof lkfs !== "number" || !lkfs) return undefined;
  return Math.round((-18 - lkfs) * 100) / 100;
}

// The cookie goes to yt-dlp on its standard input, as anyone on this machine can
// read the arguments of a program.
function ytdlpConfig(session) {
  return session ? `--add-headers "Cookie:${session.replace(/[\\"]/g, "\\$&")}"\n` : "";
}

const ytdlpTimeout = 25000;

// yt-dlp finds the audio as YouTube's website does, which takes it a few
// seconds, and a JavaScript runtime to work out YouTube's challenges. Without
// it, what went wrong without it stands.
async function throughYtdlp(id, why) {
  await ensureAuth();
  const epoch = sessionEpoch, session = cookie();
  const ytdlp = await program("yt-dlp", "--version");
  if (!ytdlp) throw why;
  const args = [
    "--config-locations", "-",
    "--no-warnings", "--no-playlist", "--no-progress",
    ...whatYtdlpAsks(session),
    "--print", "%(.{url,http_headers})j",
  ];
  for (const runtime of ["deno", "node", "bun"]) {
    const path = await program(runtime, "--version");
    if (path) {
      args.push("--js-runtimes", `${runtime}:${path}`);
      break;
    }
  }
  args.push(`https://www.youtube.com/watch?v=${id}`);
  currentSession(epoch, session);

  const proc = host.spawn(ytdlp, args);
  proc.write(ytdlpConfig(session));
  proc.closeStdin();
  const timer = setTimeout(() => proc.kill(), ytdlpTimeout);
  const lines = [];
  for (let line; (line = await proc.readLine()) !== null; ) lines.push(line);
  const code = await proc.wait();
  clearTimeout(timer);
  currentSession(epoch, session);
  if (code !== 0 || !lines.length) throw ytdlpFailure(proc.errorOutput(), session);
  return { ...JSON.parse(lines[lines.length - 1]), direct: false };
}

// Which of YouTube's apps yt-dlp asks as, and for what. Signed out, its own
// choice works, and the audio alone, as one file. With a session it asks as the
// embedded player, whose addresses YouTube now turns down with no token from
// its JavaScript, which yt-dlp can't make. Safari's are good, but only as HLS,
// with video: at 360p, its audio is the AAC YouTube has on its own.
function whatYtdlpAsks(session) {
  if (!session) {
    return ["--extractor-args", "youtube:skip=hls,dash", "--format", "bestaudio[protocol^=http]/bestaudio"];
  }
  return [
    "--extractor-args", "youtube:player_client=web_safari",
    "--format", "bestaudio[protocol^=m3u8]/93/94/92/95/91",
  ];
}

function ytdlpFailure(output, session) {
  const said = output.split("\n").reverse().find((l) => l.startsWith("ERROR:")) || output.trim() || "yt-dlp stopped";
  const why = said.replace(/^ERROR:\s*(\[[^\]]*\]\s*)?(\S+:\s*)?/, "");
  if (/not a bot|sign in|cookies/i.test(why)) {
    return fail("signIn", session ? t("YouTube turned down your session: sign in again") : t("YouTube asks you to sign in to play this"));
  }
  if (/unavailable|private|removed|not available|premium/i.test(why)) return fail("unavailable", why);
  return new Error(why);
}

// YouTube's own player asks for its audio a piece at a time, and serves one
// request for all of it slowly. An older ffmpeg can't ask that way.
let ranged = null;

async function asksInPieces(ffmpeg) {
  if (ranged !== null) return ranged;
  const proc = host.spawn(ffmpeg, ["-hide_banner", "-h", "protocol=http"]);
  proc.closeStdin();
  let found = false;
  for (let line; (line = await proc.readLine()) !== null; ) found ||= line.includes("-request_size");
  await proc.wait();
  return (ranged = found);
}

// ffmpeg serves the MP3 itself, to the one request that comes for it, and so
// lets the track start before all of it is there. No more than a few wait at a
// time, for what was skipped before it was ever asked for.
const serving = [];
const servingAtMost = 3;
const servedWithin = 10 * 60 * 1000;

function stopWaiting() {
  while (serving.length >= servingAtMost) serving.shift().kill();
}

async function serve(source, bitRate) {
  const ffmpeg = await program("ffmpeg", "-version");
  if (!ffmpeg) {
    throw fail("setup", t("YTM Go needs ffmpeg for playback. Install it with Homebrew or add it to your PATH."));
  }
  const pieces = await asksInPieces(ffmpeg);
  stopWaiting();
  const headers = source.http_headers || {};
  const port = 20000 + Math.floor(Math.random() * 40000);
  const proc = host.spawn(ffmpeg, [
    "-nostdin", "-hide_banner", "-nostats",
    "-reconnect", "1", "-reconnect_streamed", "1", "-reconnect_delay_max", "5",
    "-rw_timeout", "15000000",
    ...(pieces ? ["-request_size", String(10 << 20)] : []),
    ...(headers["User-Agent"] ? ["-user_agent", headers["User-Agent"]] : []),
    "-i", source.url,
    "-vn", "-c:a", "libmp3lame", "-b:a", `${bitRate}k`, "-id3v2_version", "0", "-write_xing", "0",
    "-f", "mp3", "-listen", "1", `http://127.0.0.1:${port}/`,
  ]);
  proc.closeStdin();
  let stopped = false;
  serving.push(proc);
  const timer = setTimeout(() => proc.kill(), servedWithin);
  proc.wait().then(() => {
    stopped = true;
    clearTimeout(timer);
    const at = serving.indexOf(proc);
    if (at >= 0) serving.splice(at, 1);
  });
  // It says what it's reading right before it opens the port. Trying the port
  // isn't a way to find out: it would take the one request ffmpeg answers.
  const until = Date.now() + 15000;
  while (!proc.errorOutput().includes("Input #0")) {
    if (stopped) throw new Error(`ffmpeg stopped: ${proc.errorOutput().trim().split("\n").pop()}`);
    if (Date.now() > until) {
      proc.kill();
      throw new Error(t("the audio didn't start in time"));
    }
    await sleep(30);
  }
  await sleep(100);
  return `http://127.0.0.1:${port}/`;
}

export async function stream({ id, quality }) {
  const kbps = quality === "standard" ? 128 : 192;
  let source = await locate(id);
  let url;
  try {
    url = await serve(source, kbps);
  } catch (e) {
    // An address may stop working before it said it would, and YouTube now and
    // then turns down one it just gave out: yt-dlp may find one that works.
    located.delete(id);
    if (!source.direct || e.code === "setup") throw e;
    console.warn(`playing ${id} as YouTube gave it: ${e.message}`);
    source = { ...(await throughYtdlp(id, e)), gain: source.gain, at: Date.now() };
    url = await serve(source, kbps);
    located.set(id, source);
  }
  return {
    url,
    type: "mp3",
    quality: kbps === 128 ? "standard" : "high",
    bitRate: kbps * 1000,
    gain: source.gain,
  };
}
