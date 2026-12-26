import assert from "node:assert/strict";
import { fork } from "node:child_process";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import vm from "node:vm";

export const ROOT = fileURLToPath(new URL("../../", import.meta.url));
const FIXTURE = fileURLToPath(new URL("../fixtures/browser-session.cjs", import.meta.url));
export const OLD_COOKIE = "SID=fixture-old-not-a-credential; SAPISID=fixture-old-sapisid";
export const NEW_COOKIE = "SID=fixture-new-not-a-credential; SAPISID=fixture-new-sapisid";
export const OTHER_COOKIE = "SID=fixture-other-not-a-credential; SAPISID=fixture-other-sapisid";
export const HELPER_TIMEOUT_MS = 240_000;
export const LOGIN_TIMEOUT_MS = 270_000;
export const MAX_STDOUT_BYTES = 64 * 1024;
export const MAX_COOKIE_BYTES = 32 * 1024;
export const PATHS = {
  darwin: "bin/browser-session.app/Contents/MacOS/browser-session",
  linux: "bin/browser-session",
  windows: "bin/browser-session.exe",
};
export const turn = () => new Promise((resolve) => setImmediate(resolve));
export const plain = (value) => JSON.parse(JSON.stringify(value));

export function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}

export function observe(promise) {
  const state = { status: "pending" };
  state.done = Promise.resolve(promise).then(
    (value) => Object.assign(state, { status: "fulfilled", value }),
    (error) => Object.assign(state, { status: "rejected", error }),
  );
  return state;
}

export function success(cookie = NEW_COOKIE) {
  return { protocol: 2, status: "ok", cookie, browser: "firefox", profile: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" };
}

export function paddedSuccess(bytes = MAX_STDOUT_BYTES) {
  const result = success();
  const json = JSON.stringify(result);
  return { result, raw: json + " ".repeat(bytes - Buffer.byteLength(json) - 1) + "\n" };
}

// 故意保留原始 JSON 字节，重复键不能经 JSON.parse/stringify 预先消失。
export const RAW_PROTOCOL_CASES = [
  ["unknown success field", { raw: JSON.stringify({ ...success(), extra: "fixture-only" }) + "\n", exitCode: 0 }],
  ["unknown cancelled field", { raw: '{"protocol":2,"status":"cancelled","extra":"fixture-only"}\n', exitCode: 0 }],
  ["unknown error field", { raw: '{"protocol":2,"status":"error","code":"permissionDenied","message":"Fixture denied","extra":"fixture-only"}\n', exitCode: 1 }],
  ["duplicate protocol key", { raw: JSON.stringify(success()).replace('{"protocol":2,', '{"protocol":2,"protocol":2,') + "\n", exitCode: 0 }],
  ["error message over 512 UTF-8 bytes", { raw: JSON.stringify({ protocol: 2, status: "error", code: "permissionDenied", message: "あ".repeat(171) }) + "\n", exitCode: 1 }],
];

export function accountBody(id = "new") {
  return { actions: [{ activeAccountHeaderRenderer: {
    accountName: { runs: [{ text: `Fixture ${id}` }] },
    channelHandle: { simpleText: `@fixture-${id}` },
    accountPhoto: { thumbnails: [{ url: `https://fixtures.invalid/${id}.png` }] },
  } }] };
}

export function response(body, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } });
}

export function clock(now = 1_700_000_000_000) {
  let serial = 0;
  const timers = new Map();
  const DateClass = class extends Date {
    constructor(...args) { super(...(args.length ? args : [now])); }
    static now() { return now; }
  };
  return {
    Date: DateClass,
    setTimeout(fn, ms = 0, ...args) {
      const id = ++serial;
      timers.set(id, { due: now + Number(ms), fn, args });
      return id;
    },
    clearTimeout(id) { timers.delete(id); },
    async advance(ms) {
      const target = now + ms;
      while (true) {
        const next = [...timers].filter(([, timer]) => timer.due <= target).sort((a, b) => a[1].due - b[1].due)[0];
        if (!next) break;
        now = next[1].due;
        timers.delete(next[0]);
        next[1].fn(...next[1].args);
        await turn();
      }
      now = target;
      await turn();
    },
    clear() { timers.clear(); },
  };
}

// 每个 proc 的方法都连接真实 Node 管道；没有成功输出/退出码的无操作替身。
export function fixtureProgram(config = { result: success() }) {
  const child = fork(FIXTURE, [], {
    cwd: ROOT,
    execArgv: [],
    env: { FIXTURE_CONFIG: JSON.stringify(config) },
    stdio: ["pipe", "pipe", "pipe", "ipc"],
  });
  const received = deferred();
  const completion = deferred();
  const advancements = [];
  const lines = [];
  const readers = [];
  let tail = Buffer.alloc(0);
  let pending = "";
  let eof = false;
  let stdinClosed = false;
  let finished = false;
  let waited = false;
  const record = {
    pid: child.pid,
    waitCalls: 0,
    killCalls: 0,
    stdoutBytes: 0,
    writes: [],
    request: received.promise,
    completion: completion.promise,
    transportError: null,
    get finished() { return finished; },
    release() { if (child.connected && !child.killed) child.send({ action: "release" }); },
    advanceHelper(ms) {
      const advanced = deferred();
      advancements.push(advanced);
      child.send({ action: "advance", ms });
      return advanced.promise;
    },
  };
  function deliver() {
    while (readers.length && lines.length) readers.shift()(lines.shift());
    if (eof) while (readers.length) readers.shift()(null);
  }
  child.stdout.setEncoding("utf8");
  child.stdout.on("data", (chunk) => {
    record.stdoutBytes += Buffer.byteLength(chunk);
    pending += chunk;
    for (let at; (at = pending.indexOf("\n")) >= 0;) {
      lines.push(pending.slice(0, at).replace(/\r$/, ""));
      pending = pending.slice(at + 1);
    }
    deliver();
  });
  child.stdout.on("end", () => {
    if (pending) lines.push(pending.replace(/\r$/, ""));
    pending = "";
    eof = true;
    deliver();
  });
  child.stderr.on("data", (chunk) => { tail = Buffer.concat([tail, chunk]).subarray(-8192); });
  child.stdin.on("error", (error) => { record.transportError = error; });
  child.on("error", (error) => {
    record.transportError = error;
    received.reject(error);
  });
  child.on("message", (message) => {
    if (message.event === "request") received.resolve(message.request);
    if (message.event === "advanced") advancements.shift()?.resolve(message.elapsed);
  });
  child.on("close", (code) => {
    finished = true;
    completion.resolve(code === null ? -1 : code);
  });
  // 未调用 request 的错误路径也必须没有未处理 Promise rejection。
  received.promise.catch((error) => { record.transportError = error; });
  record.proc = {
    pid: child.pid,
    write(text) {
      if (stdinClosed || child.stdin.destroyed) throw new Error("Fixture stdin already closed");
      record.writes.push(text);
      child.stdin.write(text);
    },
    closeStdin() {
      if (stdinClosed) throw new Error("Fixture stdin already closed");
      stdinClosed = true;
      child.stdin.end();
    },
    readLine() {
      if (lines.length) return Promise.resolve(lines.shift());
      if (eof) return Promise.resolve(null);
      return new Promise((resolve) => readers.push(resolve));
    },
    wait() {
      record.waitCalls++;
      // 对齐宿主单消费 done channel，不把二次 wait 美化成缓存接口。
      if (waited) return completion.promise.then(() => 0);
      waited = true;
      return completion.promise;
    },
    kill() {
      record.killCalls++;
      if (finished || !child.kill("SIGKILL")) throw new Error("Fixture process already finished");
    },
    errorOutput() { return tail.toString("utf8"); },
  };
  return record;
}

export async function consume(record) {
  const wait = record.proc.wait();
  const lines = [];
  for (let line; (line = await record.proc.readLine()) !== null;) lines.push(line);
  return { lines, code: await wait };
}

export async function harness(t, options = {}) {
  const platform = options.platform || "darwin";
  const paths = platform === "windows" ? path.win32 : path.posix;
  const dir = platform === "windows" ? "C:\\fixture plugin\\日本語" : "/fixture plugin/日本語";
  const expected = paths.resolve(dir, PATHS[platform]);
  const storage = options.storage || new Map(options.signedOut ? [] : [["authSession", { cookie: OLD_COOKIE, source: null, accountHandle: "@fixture-old" }]]);
  const time = clock(options.now);
  const procs = [];
  const attempts = [];
  const fetches = [];
  const prompts = [];
  const logs = [];
  const webCalls = [];
  const started = [];
  const fetched = [];
  const cleanup = [];
  const configs = options.fixtures || [{ result: success() }];
  let fixtureIndex = 0;
  let closed = false;
  const h = { storage, time, procs, attempts, fetches, prompts, logs, webCalls, dir, platform };
  function start(command, args, origin) {
    attempts.push({ command, args: plain(args), origin });
    if (closed) throw new Error("Synthetic host stopped");
    if (options.granted === false) throw new Error("the listener hasn't allowed this plugin to start programs");
    if (paths.resolve(dir, command) !== expected) throw new Error(`${command} isn't one of the programs in the plugin's process permission`);
    if (options.missing) throw new Error(`fork/exec ${command}: no such file or directory`);
    const config = configs[fixtureIndex++];
    assert.ok(config, "Fixture configuration exhausted: unexpected extra spawn");
    const record = Object.assign(fixtureProgram(config), { command, args: plain(args), origin });
    procs.push(record);
    started.splice(0).forEach((entry) => entry.resolve());
    return record;
  }
  async function awaitCount(list, waiters, count) {
    while (list.length < count) {
      const next = deferred();
      waiters.push(next);
      await next.promise;
    }
    return list[count - 1];
  }
  h.nextProcess = (count = 1) => awaitCount(procs, started, count);
  h.nextFetch = (count = 1) => awaitCount(fetches, fetched, count);
  h.hold = () => {
    const gate = deferred();
    cleanup.push(() => gate.reject(new Error("Synthetic fetch stopped")));
    return gate;
  };
  h.closeHost = async () => {
    closed = true;
    time.clear();
    for (const record of procs) if (!record.finished) record.proc.kill();
    cleanup.splice(0).forEach((close) => close());
    await Promise.all(procs.map((record) => record.completion));
  };
  t.after(h.closeHost);
  const host = {
    platform, arch: "arm64", dir, dataDir: `${dir}/synthetic-data`,
    t: options.t || ((text) => text),
    language: () => options.language || "en",
    setting: () => "",
    storage: {
      get: (key) => storage.has(key) ? structuredClone(storage.get(key)) : undefined,
      set: (key, value) => { if (closed) throw new Error("Synthetic host stopped"); storage.set(key, plain(value)); },
      remove: (key) => { if (closed) throw new Error("Synthetic host stopped"); storage.delete(key); },
    },
    signInPrompt: (prompt) => { prompts.push(plain(prompt)); },
    spawn: (command, args = []) => start(command, args, "host.spawn").proc,
    webSignIn() {
      webCalls.push(true);
      const error = new Error("Legacy WebView login is forbidden by the browser-session contract");
      error.code = "LEGACY_WEBVIEW";
      throw error;
    },
  };
  async function fetchBoundary(url, init = {}) {
    const endpoint = new URL(url).pathname;
    const extra = options.allowEndpoints || [];
    assert.ok(endpoint === "/youtubei/v1/account/account_menu" || extra.some((name) => ["browse", "like/like", "like/removelike", "next", "search"].includes(name) && endpoint === `/youtubei/v1/${name}`), "Unexpected network request outside the explicitly allowed seams");
    const request = { url, headers: plain(init.headers), body: JSON.parse(init.body), storedCookie: storage.get("authSession")?.cookie, storedSession: structuredClone(storage.get("authSession")), signal: init.signal };
    fetches.push(request);
    fetched.splice(0).forEach((entry) => entry.resolve());
    if (options.fetch) return options.fetch(request, h);
    const id = request.headers.cookie === OLD_COOKIE ? "old" : request.headers.cookie === OTHER_COOKIE ? "other" : "new";
    return response(accountBody(id));
  }
  const context = vm.createContext({
    host, fetch: fetchBoundary,
    console: Object.fromEntries(["log", "info", "warn", "error"].map((key) => [key, (...args) => logs.push(args.map(String).join(" "))])),
    URL, Headers, Request, Response, TextEncoder: options.TextEncoder || TextEncoder, TextDecoder, AbortController, AbortSignal,
    Date: time.Date, setTimeout: time.setTimeout, clearTimeout: time.clearTimeout,
  });
  const module = new vm.SourceTextModule(await readFile(new URL("../../index.js", import.meta.url), "utf8"), { context, identifier: "plugin:index.js" });
  await module.link(() => { throw new Error("Plugin module import outside the tested single-module seam"); });
  await module.evaluate();
  h.plugin = module.namespace;
  return h;
}
