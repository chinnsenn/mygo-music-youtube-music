import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";
import {
  harness, observe, success, accountBody, response, plain, turn,
  OLD_COOKIE, NEW_COOKIE, OTHER_COOKIE, PATHS,
  HELPER_TIMEOUT_MS, LOGIN_TIMEOUT_MS, MAX_COOKIE_BYTES, MAX_STDOUT_BYTES,
  paddedSuccess, RAW_PROTOCOL_CASES,
} from "./support/harness.mjs";

const options = { timeout: 5000 };
const isTimeout = (error) => /timed?\s*out|timeout|超时/i.test(error?.message || "");
const isCancellation = (error) => /cancel|取消/i.test(error?.message || "");

const DIAGNOSTIC_PRIVATE_DETAILS = [
  "fixture-private-response-detail", "fixture-private-exception-detail",
  "SAPISIDHASH fixture-private-authorization", "fixture-private-session-json",
  "/fixture-private-path/account-menu.js", "fixture-private-stack-detail", "987654321",
];
const DIAGNOSTIC_PRIVATE_DATA = [OLD_COOKIE, NEW_COOKIE, OTHER_COOKIE, ...DIAGNOSTIC_PRIVATE_DETAILS].join("\n");
const DIAGNOSTIC_PRIVATE_BODY = { fixturePrivateDetail: DIAGNOSTIC_PRIVATE_DATA };

function diagnosticException() {
  const error = new Error(DIAGNOSTIC_PRIVATE_DATA);
  error.stack = `Error: ${error.message}\n    at fixture-private-stack-detail (/fixture-private-path/account-menu.js:1:2)`;
  return error;
}

function diagnosticAccountBody(accountName) {
  const body = accountBody("new");
  body.actions[0].activeAccountHeaderRenderer.accountName = accountName;
  body.fixturePrivateDetail = DIAGNOSTIC_PRIVATE_DATA;
  return body;
}

function unreadableJSON(status) {
  const answer = response(DIAGNOSTIC_PRIVATE_BODY, status);
  answer.json = async () => { throw diagnosticException(); };
  return answer;
}

function invalidHTTPStatus(status) {
  const answer = response(DIAGNOSTIC_PRIVATE_BODY, 500);
  Object.defineProperty(answer, "status", { value: status });
  return answer;
}

function assertDiagnostic(state, h, token, status, language) {
  assertSafeError(state, h);
  const message = state.error.message;
  assert.match(message, new RegExp(`\\b${token}\\b`), "The visible message must retain a stable diagnostic token");
  if (status === null) {
    assert.doesNotMatch(message, /\bHTTP\b/i, "Failures without a valid response status must not invent HTTP details");
  } else {
    assert.match(message, new RegExp(`\\bHTTP ${status}\\b`), "The visible message must report the actual response status");
    for (const match of message.matchAll(/\bHTTP\s+(\d{3})\b/g)) assert.equal(Number(match[1]), status);
  }
  const guidance = message.replace(/\bYTM_[A-Z]+\b/g, "").replace(/\bHTTP\s+\d{3}\b/g, "");
  assert.match(guidance, language === "zh-CN" ? /\p{Script=Han}/u : /\p{Script=Latin}/u, "Diagnostics must include guidance in the requested language");
  for (const detail of DIAGNOSTIC_PRIVATE_DETAILS) {
    assert.ok(!message.includes(detail), "Visible diagnostics must not expose synthetic private response or exception details");
    assert.ok(!h.logs.some((line) => line.includes(detail)), "Logs must not expose synthetic private response or exception details");
  }
}

async function assertHelperRoute(h, language = "en") {
  assert.equal(h.webCalls.length, 0, "Login must not enter the original WebView path");
  assert.ok(h.procs.length > 0, "Login must run the packaged helper, not a process substitute");
  for (const record of h.procs) {
    const paths = h.platform === "windows" ? path.win32 : path.posix;
    assert.equal(paths.resolve(h.dir, record.command), paths.resolve(h.dir, PATHS[h.platform]));
    assert.deepEqual(record.args, [], "Only the fixed executable path; request and session stay off argv");
    assert.equal(record.origin, "host.spawn");
    assert.deepEqual(await record.request, { protocol: 2, operation: "signIn", language });
    assert.equal(record.waitCalls, 1, "Real host wait() consumes its exit result only once");
    assert.equal(record.transportError, null, "Failure must not be a fixture pipe error");
  }
}

function assertSafeError(state, h) {
  assert.equal(state.status, "rejected", "Failure/cancellation must throw, not return null or an account");
  assert.notEqual(state.error?.code, "LEGACY_WEBVIEW", "Original login still routes to the forbidden WebView");
  assert.ok(state.error?.message, "A rejected login must explain the failure safely");
  for (const cookie of [OLD_COOKIE, NEW_COOKIE, OTHER_COOKIE]) {
    assert.ok(!state.error.message.includes(cookie), "Error contains a synthetic session header");
    assert.ok(!h.logs.some((line) => line.includes(cookie)), "Console contains a synthetic session header");
  }
}

for (const [platform, browser] of [["darwin", "firefox"], ["linux", "firefox"], ["windows", "firefox"], ["darwin", "chrome"]]) {
  test(`login succeeds via fixed packaged path on ${platform} with synthetic ${browser}, validates then saves`, options, async (t) => {
    const h = await harness(t, { platform, fixtures: [{ result: { ...success(), browser } }] });
    const result = await h.plugin.signIn();
    assert.equal(h.fetches[0].storedCookie, OLD_COOKIE, "Candidate must not replace storage before account validation");
    assert.equal(h.fetches[0].headers.cookie, NEW_COOKIE);
    assert.equal(h.storage.get("authSession")?.cookie, NEW_COOKIE);
    assert.equal(h.storage.get("authSession")?.source.browser, browser);
    assert.deepEqual(plain(result), { id: "@fixture-new", name: "Fixture new", imageUrl: "https://fixtures.invalid/new.png" });
    assert.equal((await h.plugin.account()).id, "@fixture-new");
    await assertHelperRoute(h);
  });
}

test("storage remains old throughout pending candidate account validation", options, async (t) => {
  let gate;
  const h = await harness(t, {
    fetch: (request) => request.headers.cookie === NEW_COOKIE ? gate.promise : response(accountBody("old")),
  });
  gate = h.hold();
  const state = observe(h.plugin.signIn());
  await h.nextFetch();
  assert.equal(state.status, "pending");
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE, "Original signIn saves the unvalidated candidate too early");
  assert.equal((await h.plugin.account()).id, "@fixture-old");
  gate.resolve(response(accountBody("new")));
  await state.done;
  assert.equal(state.status, "fulfilled");
  assert.equal(h.storage.get("authSession")?.cookie, NEW_COOKIE);
  await assertHelperRoute(h);
});

for (const language of ["en", "zh-CN"]) {
  const translations = language === "zh-CN"
    ? JSON.parse(await readFile(new URL("../locales/zh-CN.json", import.meta.url), "utf8"))
    : {};
  for (const [name, answer, code, token, status] of [
    ["missing account header", () => response({ actions: [], fixturePrivateDetail: DIAGNOSTIC_PRIVATE_DATA }), "validation", "YTM_HEADER", 200],
    ["candidate 401", () => response(DIAGNOSTIC_PRIVATE_BODY, 401), "validation", "YTM_AUTH", 401],
    ["candidate 403", () => response(DIAGNOSTIC_PRIVATE_BODY, 403), "network", "YTM_HTTP", 403],
    ["candidate 429", () => response(DIAGNOSTIC_PRIVATE_BODY, 429), "network", "YTM_HTTP", 429],
    ["candidate 500", () => response(DIAGNOSTIC_PRIVATE_BODY, 500), "network", "YTM_HTTP", 500],
    ["private string HTTP status", () => invalidHTTPStatus(DIAGNOSTIC_PRIVATE_DATA), "network", "YTM_HTTP", null],
    ["out-of-range HTTP status", () => invalidHTTPStatus(987654321), "network", "YTM_HTTP", null],
    ["network failure", () => Promise.reject(diagnosticException()), "network", "YTM_NETWORK", null],
    ["invalid JSON on 200", () => new Response(`<html>${DIAGNOSTIC_PRIVATE_DATA}</html>`, { status: 200 }), "validation", "YTM_JSON", 200],
    ["empty JSON on 204", () => new Response(null, { status: 204 }), "validation", "YTM_JSON", 204],
    ["unreadable JSON on 202", () => unreadableJSON(202), "validation", "YTM_JSON", 202],
    ["missing account name", () => response(diagnosticAccountBody(undefined)), "validation", "YTM_NAME", 200],
    ["empty account name", () => response(diagnosticAccountBody({ simpleText: "" })), "validation", "YTM_NAME", 200],
    ["whitespace account name", () => response(diagnosticAccountBody({ runs: [{ text: " \t\r\n " }] })), "validation", "YTM_NAME", 200],
    ["malformed account name runs", () => response(diagnosticAccountBody({ runs: { text: DIAGNOSTIC_PRIVATE_DATA } })), "validation", "YTM_FORMAT", 200],
  ]) {
    test(`${name} has safe visible diagnostics in ${language} without changing the old account/session`, options, async (t) => {
      const h = await harness(t, {
        language,
        t: (text) => translations[text] || text,
        fixtures: [{ result: { ...success(), browser: "chrome" } }],
        fetch: (request) => request.headers.cookie === OLD_COOKIE ? response(accountBody("old")) : answer(),
      });
      const previous = structuredClone(h.storage.get("authSession"));
      const state = observe(h.plugin.signIn());
      await state.done;
      assertDiagnostic(state, h, token, status, language);
      assert.equal(state.error.code, code, "Safe diagnostics must preserve the public error classification");
      assert.deepEqual(h.storage.get("authSession"), previous, "Failed candidate must not clear or overwrite the old session record");
      assert.equal((await h.plugin.account()).id, "@fixture-old");
      assert.equal(h.fetches.filter((request) => request.headers.cookie === NEW_COOKIE).length, 1, "Candidate validation must not retry");
      await assertHelperRoute(h, language);
    });
  }
}

for (const [name, cookie, sapisid] of [
  ["SAPISID fallback", NEW_COOKIE, "fixture-new-sapisid"],
  ["secure cookie priority", "SAPISID=fixture-fallback; __Secure-3PAPISID=fixture-primary; SID=fixture-only", "fixture-primary"],
  ["base64 Cookie octets", "SID=fixture-only; SAPISID=+/8=", "+/8="],
]) {
  test(`candidate authentication uses ${name} without reading the old cookie`, options, async (t) => {
    const h = await harness(t, { fixtures: [{ result: success(cookie) }] });
    await h.plugin.signIn();
    const request = h.fetches[0];
    const timestamp = Math.floor(h.time.Date.now() / 1000);
    const digest = createHash("sha1").update(`${timestamp} ${sapisid} https://music.youtube.com`).digest("hex");
    assert.equal(request.headers.authorization, `SAPISIDHASH ${timestamp}_${digest}`);
    assert.equal(request.headers.cookie, cookie);
    assert.equal(request.headers["x-goog-authuser"], "0");
    assert.equal(request.storedCookie, OLD_COOKIE);
    await assertHelperRoute(h);
  });
}

test("signOut during the helper window rejects its late result and never re-signs in", options, async (t) => {
  const h = await harness(t, { fixtures: [{ result: success(), gated: true }] });
  const state = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  await record.request;
  await h.plugin.signOut();
  record.release();
  await state.done;
  assert.equal(state.status, "rejected", "Late helper success after signOut must be invalidated");
  assert.equal(h.storage.has("authSession"), false);
  assert.equal(h.storage.has("cookie"), false);
  assert.equal(await h.plugin.account(), null);
  assert.ok(record.killCalls > 0, "signOut must stop the waiting real helper");
  await assertHelperRoute(h);
});

test("signOut during fetch invalidates the candidate even when fetch later succeeds", options, async (t) => {
  let gate;
  const h = await harness(t, { fetch: () => gate.promise });
  gate = h.hold();
  const state = observe(h.plugin.signIn());
  await h.nextFetch();
  await h.plugin.signOut();
  gate.resolve(response(accountBody("new")));
  await state.done;
  assert.equal(state.status, "rejected", "Account validation must not return a late login after signOut");
  assert.equal(h.storage.has("authSession"), false);
  assert.equal(h.storage.has("cookie"), false);
  assert.equal(await h.plugin.account(), null);
  await assertHelperRoute(h);
});

test("second login cancels the earlier real helper and rejects its late result", options, async (t) => {
  const h = await harness(t, {
    fixtures: [{ result: success(), gated: true }, { result: success(OTHER_COOKIE) }],
  });
  const first = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  await record.request;
  const second = observe(h.plugin.signIn());
  await second.done;
  assert.equal(second.status, "fulfilled");
  record.release();
  await first.done;
  assert.equal(first.status, "rejected", "Earlier helper must not become the active account");
  assert.equal(h.storage.get("authSession")?.cookie, OTHER_COOKIE);
  assert.equal((await h.plugin.account()).id, "@fixture-other");
  assert.ok(record.killCalls > 0);
  await assertHelperRoute(h);
});

test("second login rejects the earlier pending account validation", options, async (t) => {
  let gate;
  const h = await harness(t, {
    fixtures: [{ result: success() }, { result: success(OTHER_COOKIE) }],
    fetch: (request) => request.headers.cookie === NEW_COOKIE ? gate.promise : response(accountBody("other")),
  });
  gate = h.hold();
  const first = observe(h.plugin.signIn());
  await h.nextFetch();
  const second = observe(h.plugin.signIn());
  await second.done;
  assert.equal(second.status, "fulfilled");
  gate.resolve(response(accountBody("new")));
  await first.done;
  assert.equal(first.status, "rejected", "A late first account cannot count as a successful new login");
  assert.equal(h.storage.get("authSession")?.cookie, OTHER_COOKIE);
  await assertHelperRoute(h);
});

test("helper deadline is 240s and preserves the old session on its timeout result", options, async (t) => {
  const h = await harness(t, { fixtures: [{ mode: "hang" }] });
  const state = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  await record.request;
  await h.time.advance(HELPER_TIMEOUT_MS - 1);
  await record.advanceHelper(HELPER_TIMEOUT_MS - 1);
  await turn();
  assert.equal(state.status, "pending");
  await h.time.advance(1);
  await record.advanceHelper(1);
  await state.done;
  assert.equal(state.status, "rejected");
  assert.ok(isTimeout(state.error));
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
  await assertHelperRoute(h);
});

test("270s whole-login deadline includes pending fetch and rejects its late success", options, async (t) => {
  let gate;
  const h = await harness(t, { fetch: () => gate.promise });
  gate = h.hold();
  const state = observe(h.plugin.signIn());
  await h.nextFetch();
  await h.time.advance(LOGIN_TIMEOUT_MS - 1);
  assert.equal(state.status, "pending", "Login must still be allowed immediately before its total deadline");
  await h.time.advance(1);
  assert.equal(state.status, "rejected", "Pending fetch must not outlive the entire login transaction");
  assert.ok(isTimeout(state.error));
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
  gate.resolve(response(accountBody("new")));
  await turn();
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE, "Late fetch success after timeout must not commit");
  await assertHelperRoute(h);
});

const invalidResults = [
  ["EOF without result", { mode: "eof" }],
  ["extra stdout line", { mode: "extraLine", result: success() }],
  ["invalid JSON", { mode: "badJSON" }],
  ["nonzero exit with success-shaped result", { result: success(), exitCode: 7, stderr: "Fixture stopped unexpectedly\n" }],
  ["unknown protocol", { result: { ...success(), protocol: 3 } }],
  ["legacy protocol", { result: { ...success(), protocol: 1 } }],
  ["unknown status", { result: { protocol: 2, status: "pending" } }],
  ["empty browser ID", { result: { ...success(), browser: "" } }],
  ["empty profile ID", { result: { ...success(), profile: "" } }],
  ["display whitespace instead of stable ID", { result: { ...success(), profile: "  " } }],
  ["non-hex profile ID", { result: { ...success(), profile: "g".repeat(64) } }],
  ["short profile ID", { result: { ...success(), profile: "a".repeat(63) } }],
  ["long profile ID", { result: { ...success(), profile: "a".repeat(65) } }],
  ["uppercase profile ID", { result: { ...success(), profile: "A".repeat(64) } }],
  ["unknown browser slug", { result: { ...success(), browser: "fixture-browser" } }],
  ["missing cookie", { result: { protocol: 2, status: "ok", browser: "firefox", profile: success().profile } }],
  ["empty cookie", { result: success("") }],
  ["cookie is not a string", { result: { ...success(), cookie: [NEW_COOKIE] } }],
  ["non-whitelisted cookie", { result: success("SAPISID=fixture-only; unrelated_cookie=fixture-only") }],
  ["oversized cookie by bytes", { result: success("SAPISID=" + "あ".repeat(Math.floor(MAX_COOKIE_BYTES / 3))) }],
  ["oversized stdout", paddedSuccess(MAX_STDOUT_BYTES + 1)],
  ["cookie in cancelled result", { result: { protocol: 2, status: "cancelled", cookie: NEW_COOKIE } }],
  ["cookie in error result", { result: { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture denied", cookie: NEW_COOKIE } }],
  ["error with exit 0", { result: { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture denied" }, exitCode: 0 }],
  ...RAW_PROTOCOL_CASES,
];
for (const character of ["\0", "\t", "\n", "\r", "\x7f", "\u0085"]) {
  invalidResults.push([`cookie control U+${character.codePointAt(0).toString(16).padStart(4, "0")}`, { result: success(`SAPISID=fixture${character}only`) }]);
}
for (const [name, fixture] of invalidResults) {
  test(`protocol rejects ${name} before account fetch and preserves the old session`, options, async (t) => {
    const h = await harness(t, { fixtures: [fixture] });
    const state = observe(h.plugin.signIn());
    await state.done;
    assertSafeError(state, h);
    assert.equal(h.fetches.length, 0, "Invalid helper result must not be sent to account validation");
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    await assertHelperRoute(h);
  });
}

for (const [name, fixture, predicate] of [
  ["user cancellation", { result: { protocol: 2, status: "cancelled" } }, isCancellation],
  ["helper permission denial", { result: { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture browser access denied" } }, (error) => /denied|permission|拒绝|权限/i.test(error.message)],
  ["helper keyring unavailable", { result: { protocol: 2, status: "error", code: "keyringUnavailable", message: "Fixture keyring unavailable" } }, (error) => /keyring|密钥环/i.test(error.message) && error.code === "keyringUnavailable"],
  ["helper profile unavailable", { result: { protocol: 2, status: "error", code: "profileUnavailable", message: "Fixture source missing" } }, (error) => error.code === "profileUnavailable"],
]) {
  test(`${name} throws a safe distinct error, never returns null or clears old account`, options, async (t) => {
    const h = await harness(t, { fixtures: [fixture] });
    const state = observe(h.plugin.signIn());
    await state.done;
    assertSafeError(state, h);
    assert.ok(predicate(state.error));
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.fetches.length, 0);
    await assertHelperRoute(h);
    assert.equal((await h.plugin.account()).id, "@fixture-old");
  });
}

for (const [name, fixture] of [
  ["cookie exactly 32KiB", { result: success("SAPISID=" + "x".repeat(MAX_COOKIE_BYTES - 8)) }],
  ["stdout exactly 64KiB including newline", paddedSuccess()],
]) {
  test(`protocol accepts ${name}`, options, async (t) => {
    const h = await harness(t, { fixtures: [fixture] });
    const state = observe(h.plugin.signIn());
    await state.done;
    assert.equal(state.status, "fulfilled", "Inclusive byte limit must accept a valid boundary result");
    assert.equal(h.storage.get("authSession")?.cookie, fixture.result.cookie);
    assert.equal((await h.plugin.account()).id, "@fixture-new");
    await assertHelperRoute(h);
  });
}

for (const [name, settings, pattern, setup] of [
  ["ungranted process", { granted: false }, /allow|permission|授权|允许/i, true],
  ["missing packaged helper", { missing: true }, /install|安装|完整/i, true],
]) {
  test(`${name} is distinct and cannot silently use WebView or PATH`, options, async (t) => {
    const h = await harness(t, settings);
    const state = observe(h.plugin.signIn());
    await state.done;
    assertSafeError(state, h);
    assert.ok(pattern.test(state.error.message));
    assert.equal(state.error.code === "setup", setup, "Permission guidance must not disguise a missing installation as missing grant");
    if (settings.missing) assert.ok(!/allow.*settings|授权|允许它启动/.test(state.error.message), "Missing installation must not masquerade as an authorization problem");
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.webCalls.length, 0);
    assert.equal(h.attempts.length, 1, "Do not probe unrelated binaries or fall back");
    assert.deepEqual(h.attempts[0].args, []);
  });
}

test("ordinary account remains null when signed out", options, async (t) => {
  const h = await harness(t, { signedOut: true });
  assert.equal(await h.plugin.account(), null);
  assert.equal(h.fetches.length, 0);
});

test("ordinary account 401 requires sign-in but preserves the current session record", options, async (t) => {
  const h = await harness(t, { fetch: () => response({}, 401) });
  const state = observe(h.plugin.account());
  await state.done;
  assert.equal(state.status, "rejected");
  assert.equal(state.error.code, "signIn");
  assert.deepEqual(h.storage.get("authSession"), { cookie: OLD_COOKIE, source: null, accountHandle: "@fixture-old" });
});

test("late ordinary-account 401 cannot clear a newly validated session", options, async (t) => {
  let gate;
  const h = await harness(t, {
    fetch: (request) => request.headers.cookie === OLD_COOKIE ? gate.promise : response(accountBody("new")),
  });
  gate = h.hold();
  const staleAccount = observe(h.plugin.account());
  await h.nextFetch();
  const login = observe(h.plugin.signIn());
  await login.done;
  assert.equal(login.status, "fulfilled");
  gate.resolve(response({}, 401));
  await staleAccount.done;
  assert.equal(staleAccount.status, "rejected");
  assert.equal(staleAccount.error.code, "unavailable", "An obsolete request must not make the current account appear expired");
  assert.ok(!/ended|expired|sign in again|过期/.test(staleAccount.error.message));
  assert.equal(h.storage.get("authSession")?.cookie, NEW_COOKIE, "An old-session 401 must not clear the replacement session");
  await assertHelperRoute(h);
});

for (const [name, result, raw] of [
  ["unknown helper error code", { protocol: 2, status: "error", code: "fixtureUnknownCode", message: "Fixture detail" }],
  ["helper cannot claim local identityRequired", { protocol: 2, status: "error", code: "identityRequired", message: "Fixture detail" }],
  ["helper cannot claim local accountChanged", { protocol: 2, status: "error", code: "accountChanged", message: "Fixture detail" }],
  ["control character in error message", { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture\nsecret detail" }],
  ["conflicting duplicate cookie", success("SAPISID=fixture-a; SAPISID=fixture-b")],
  ["identical duplicate cookie", success("SAPISID=fixture-a; SAPISID=fixture-a")],
  ["small non-ASCII cookie value", success("SAPISID=fixture-あ")],
  ["double-quote cookie value", success('SAPISID=fixture"value')],
  ["trailing-space cookie value", success("SAPISID=fixture-value ")],
  ["quoted protocol version", { ...success(), protocol: "2" }],
  ["escaped duplicate JSON key", undefined, JSON.stringify(success()).replace('{"protocol":2,', '{"protocol":2,"\\u0070rotocol":2,') + "\n"],
]) {
  test(`new consumer edge rejects ${name}`, options, async (t) => {
    const h = await harness(t, { fixtures: [{ result, raw, exitCode: result?.status === "error" ? 1 : 0 }] });
    const state = observe(h.plugin.signIn());
    await state.done;
    assertSafeError(state, h);
    assert.equal(state.error.code, "protocol");
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.fetches.length, 0);
    await assertHelperRoute(h);
  });
}

test("helper errors use fixed messages, not raw stdout or stderr details", options, async (t) => {
  const detail = "fixture-raw-detail-must-not-be-shown";
  const h = await harness(t, { fixtures: [{
    result: { protocol: 2, status: "error", code: "permissionDenied", message: detail },
    stderr: detail,
  }] });
  const state = observe(h.plugin.signIn());
  await state.done;
  assertSafeError(state, h);
  assert.ok(!state.error.message.includes(detail));
  assert.ok(/permission.*denied/i.test(state.error.message));
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
  await assertHelperRoute(h);
});

for (const language of ["en", "zh-CN"]) {
  test(`cookieUnavailable preserves uncertainty and the previous session in ${language}`, options, async (t) => {
    const translations = language === "zh-CN"
      ? JSON.parse(await readFile(new URL("../locales/zh-CN.json", import.meta.url), "utf8"))
      : {};
    const detail = "fixture-secret-message-must-stay-private";
    const stderr = "fixture-secret-stderr-must-stay-private";
    const h = await harness(t, {
      language,
      t: (text) => translations[text] || text,
      fixtures: [{
        result: { protocol: 2, status: "error", code: "cookieUnavailable", message: detail },
        exitCode: 1,
        stderr,
      }],
    });
    const state = observe(h.plugin.signIn());
    await state.done;
    assertSafeError(state, h);
    assert.equal(state.error.code, "cookieUnavailable");
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.fetches.length, 0, "A failed import must not attempt candidate account validation");
    for (const secret of [detail, stderr]) {
      assert.ok(!state.error.message.includes(secret));
      assert.ok(!h.logs.some((line) => line.includes(secret)));
    }
    const message = state.error.message;
    if (language === "zh-CN") {
      assert.match(message, /无法读取|不可读/, "Import failure must allow unreadable credentials, not assert a signed-out profile");
      assert.match(message, /可能|或许/);
      assert.match(message, /未登录|未登入/);
      assert.match(message, /过期/);
      assert.match(message, /未能导入|无法导入/);
    } else {
      assert.match(message, /unreadable|cannot be read|could not be read|unable to read/i, "Import failure must allow unreadable credentials, not assert a signed-out profile");
      assert.match(message, /\b(?:may|might|possibly|possible)\b/i);
      assert.match(message, /signed out|not signed in/i);
      assert.match(message, /expir/i);
      assert.match(message, /\bimport(?:ed)?\b/i);
      assert.match(message, /no usable|could not|couldn't|unable|cannot/i);
    }
    assert.equal(h.procs.length, 1, "The error must not launch a fallback helper");
    await assertHelperRoute(h, language);
  });
}

test("request epoch protects a new login even when its Cookie snapshot is identical", options, async (t) => {
  let gate;
  let requests = 0;
  const h = await harness(t, {
    fixtures: [{ result: success(OLD_COOKIE) }],
    fetch: () => ++requests === 1 ? gate.promise : response(accountBody("old")),
  });
  gate = h.hold();
  const stale = observe(h.plugin.account());
  await h.nextFetch();
  const login = observe(h.plugin.signIn());
  await login.done;
  assert.equal(login.status, "fulfilled");
  gate.resolve(response({}, 401));
  await stale.done;
  assert.equal(stale.status, "rejected");
  assert.equal(stale.error.code, "unavailable");
  assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
  assert.equal((await h.plugin.account()).id, "@fixture-old");
  await assertHelperRoute(h);
});

test("kill failure cannot replace classified cancellation", options, async (t) => {
  const h = await harness(t, { fixtures: [{ result: success(), gated: true }] });
  const state = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  await record.request;
  const kill = record.proc.kill;
  record.proc.kill = () => { record.killCalls++; throw new Error("Fixture signal rejected"); };
  try {
    await h.plugin.signOut();
    await state.done;
    assert.equal(state.status, "rejected");
    assert.ok(isCancellation(state.error));
    assert.ok(record.killCalls > 0, "The failing signal boundary must actually be exercised");
    record.release();
    await record.completion;
    await turn();
    assert.equal(h.storage.has("authSession"), false);
    assert.equal(h.storage.has("cookie"), false);
    assert.equal(h.fetches.length, 0);
    await assertHelperRoute(h);
  } finally { record.proc.kill = kill; }
});

test("kill failure cannot replace a classified extra-result error", options, async (t) => {
  const h = await harness(t, { fixtures: [{ mode: "extraLine", result: success() }] });
  const state = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  const kill = record.proc.kill;
  record.proc.kill = () => { record.killCalls++; throw new Error("Fixture signal rejected"); };
  try {
    await state.done;
    assert.equal(state.status, "rejected");
    assert.equal(state.error.code, "extraResult");
    assert.ok(record.killCalls > 0, "The failing signal boundary must actually be exercised");
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.fetches.length, 0);
    await assertHelperRoute(h);
  } finally { record.proc.kill = kill; }
});

for (const [name, raw, code] of [
  ["oversized first line", paddedSuccess(MAX_STDOUT_BYTES + 1).raw + "fixture-discard-after-error\n", "protocol"],
  ["lines after an extra result", JSON.stringify(success()) + "\nextra\nfixture-discard-after-error\n", "extraResult"],
]) {
  test(`byte allocation guard: ${name} is rejected/drained without encoding discarded data`, options, async (t) => {
    class BoundedEncoder extends TextEncoder {
      encode(text) {
        if (text.length > MAX_STDOUT_BYTES - 1 || text === "fixture-discard-after-error") throw new Error("Unexpected allocation for discarded output");
        return super.encode(text);
      }
    }
    const h = await harness(t, { TextEncoder: BoundedEncoder, fixtures: [{ raw, exitCode: 0 }] });
    const state = observe(h.plugin.signIn());
    await state.done;
    assert.equal(state.status, "rejected");
    assert.equal(state.error.code, code);
    assert.equal(h.storage.get("authSession")?.cookie, OLD_COOKIE);
    assert.equal(h.fetches.length, 0);
    await assertHelperRoute(h);
  });
}

test("authentication race: late ordinary 200 cannot return the old account after a new login", options, async (t) => {
  let gate;
  const h = await harness(t, {
    fetch: (request) => request.headers.cookie === OLD_COOKIE ? gate.promise : response(accountBody("new")),
  });
  gate = h.hold();
  const oldAccount = observe(h.plugin.account());
  await h.nextFetch();
  const login = observe(h.plugin.signIn());
  await login.done;
  assert.equal(login.status, "fulfilled");
  gate.resolve(response(accountBody("old")));
  await oldAccount.done;
  assert.equal(oldAccount.status, "rejected", "A late old account must not overwrite the current account display");
  assert.equal(oldAccount.error.code, "unavailable");
  assert.ok(!/ended|expired|sign in again|过期/.test(oldAccount.error.message));
  assert.equal(h.storage.get("authSession")?.cookie, NEW_COOKIE);
  assert.equal((await h.plugin.account()).id, "@fixture-new");
  await assertHelperRoute(h);
});

test("authentication race: late ordinary 200 cannot return an account after signOut", options, async (t) => {
  let gate;
  const h = await harness(t, { fetch: () => gate.promise });
  gate = h.hold();
  const oldAccount = observe(h.plugin.account());
  await h.nextFetch();
  await h.plugin.signOut();
  gate.resolve(response(accountBody("old")));
  await oldAccount.done;
  assert.equal(oldAccount.status, "rejected", "Sign-out must invalidate an ordinary pending account result");
  assert.equal(oldAccount.error.code, "unavailable");
  assert.ok(!/ended|expired|sign in again|过期/.test(oldAccount.error.message));
  assert.equal(h.storage.has("authSession"), false);
  assert.equal(h.storage.has("cookie"), false);
  assert.equal(await h.plugin.account(), null);
});

test("authentication race: ordinary 401 preserves storage without cancelling the waiting import", options, async (t) => {
  const h = await harness(t, {
    fixtures: [{ result: success(), gated: true }],
    fetch: (request) => request.headers.cookie === OLD_COOKIE ? response({}, 401) : response(accountBody("new")),
  });
  const login = observe(h.plugin.signIn());
  const record = await h.nextProcess();
  await record.request;
  const oldAccount = observe(h.plugin.account());
  await oldAccount.done;
  assert.equal(oldAccount.status, "rejected");
  assert.equal(oldAccount.error.code, "signIn");
  assert.deepEqual(h.storage.get("authSession"), { cookie: OLD_COOKIE, source: null, accountHandle: "@fixture-old" }, "A 401 must preserve the saved source and session record");
  assert.equal(record.killCalls, 0, "A failed ordinary request must not kill the user's new import");
  assert.equal(login.status, "pending");
  record.release();
  await login.done;
  assert.equal(login.status, "fulfilled");
  assert.equal(h.storage.get("authSession")?.cookie, NEW_COOKIE);
  assert.equal((await h.plugin.account()).id, "@fixture-new");
  await assertHelperRoute(h);
});

function likedBody(ids, token = "") {
  return { musicShelfRenderer: {
    contents: ids.map((id) => ({ musicResponsiveListItemRenderer: {
      playlistItemData: { videoId: id },
      flexColumns: [{ musicResponsiveListItemFlexColumnRenderer: { text: { simpleText: `Fixture ${id}` } } }],
    } })),
    ...(token ? { continuations: [{ nextContinuationData: { continuation: token } }] } : {}),
  } };
}

test("liked cache owner: late old browse cannot publish cache or continue paging for a new login", options, async (t) => {
  let gate;
  const h = await harness(t, {
    allowEndpoints: ["browse"],
    fetch: (request) => {
      if (new URL(request.url).pathname.endsWith("/account/account_menu")) return response(accountBody("new"));
      return request.headers.cookie === OLD_COOKIE ? gate.promise : response(likedBody(["fixture-new-track"]));
    },
  });
  gate = h.hold();
  const ids = ["fixture-old-track", "fixture-new-track"];
  const oldLikes = observe(h.plugin.isLiked({ ids }));
  await h.nextFetch();
  await h.plugin.signIn();
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-old-track": false, "fixture-new-track": true });
  gate.resolve(response(likedBody(["fixture-old-track"], "fixture-old-continuation")));
  await oldLikes.done;
  assert.equal(oldLikes.status, "rejected", "The old browse result must not become the new account's likes cache");
  assert.equal(oldLikes.error.code, "unavailable");
  assert.equal(h.fetches.some((request) => request.body.continuation === "fixture-old-continuation"), false, "Do not continue an old account's pages after the owner changed");
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-old-track": false, "fixture-new-track": true });
  await assertHelperRoute(h);
});

test("liked cache owner: old like completion cannot change the new account's isLiked result", options, async (t) => {
  let gate;
  const h = await harness(t, {
    allowEndpoints: ["browse", "like/like"],
    fetch: (request) => {
      const endpoint = new URL(request.url).pathname;
      if (endpoint.endsWith("/account/account_menu")) return response(accountBody("new"));
      if (endpoint.endsWith("/like/like")) return gate.promise;
      return response(likedBody([]));
    },
  });
  gate = h.hold();
  const ids = ["fixture-target"];
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false });
  const oldLike = observe(h.plugin.like({ id: "fixture-target", on: true }));
  const write = await h.nextFetch(2);
  assert.equal(write.headers.cookie, OLD_COOKIE);
  assert.deepEqual(write.body.target, { videoId: "fixture-target" });
  await h.plugin.signIn();
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false });
  gate.resolve(response({}));
  await oldLike.done;
  assert.equal(oldLike.status, "fulfilled", "The original account's completed API write retains its normal return semantics");
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false }, "Old completion must not edit the current account's cache");
  await assertHelperRoute(h);
});

test("liked cache owner: a cached isLiked await rejects after signOut", options, async (t) => {
  const h = await harness(t, { allowEndpoints: ["browse"], fetch: () => response(likedBody(["fixture-target"])) });
  const ids = ["fixture-target"];
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": true });
  const pending = observe(h.plugin.isLiked({ ids }));
  h.plugin.signOut();
  await pending.done;
  assert.equal(pending.status, "rejected");
  assert.equal(pending.error.code, "unavailable");
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false });
});

test("liked cache owner: normal same-account reads and like cache updates keep their API behavior", options, async (t) => {
  const h = await harness(t, {
    allowEndpoints: ["browse", "like/like", "like/removelike"],
    fetch: (request) => new URL(request.url).pathname.endsWith("/browse") ? response(likedBody(["fixture-target"])) : response({}),
  });
  const ids = ["fixture-target", "fixture-other"];
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": true, "fixture-other": false });
  assert.equal(h.fetches[0].body.browseId, "VLLM");
  await h.plugin.like({ id: "fixture-target", on: false });
  assert.deepEqual(h.fetches[1].body.target, { videoId: "fixture-target" });
  assert.ok(new URL(h.fetches[1].url).pathname.endsWith("/like/removelike"));
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false, "fixture-other": false });
  await h.plugin.like({ id: "fixture-other", on: true });
  assert.deepEqual(h.fetches[2].body.target, { videoId: "fixture-other" });
  assert.ok(new URL(h.fetches[2].url).pathname.endsWith("/like/like"));
  assert.equal(h.fetches.every((request) => request.headers.cookie === OLD_COOKIE), true);
  assert.deepEqual(plain(await h.plugin.isLiked({ ids })), { "fixture-target": false, "fixture-other": true });
  assert.equal(h.fetches.length, 3, "The cache remains effective for the same account; no automatic refresh");
});

