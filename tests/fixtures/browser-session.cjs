const config = JSON.parse(process.env.FIXTURE_CONFIG);
const HELPER_TIMEOUT_MS = 240_000;
let requestReceived = false;
let finished = false;
let elapsed = 0;
let deadline;

// IPC 仅为离线测试的时钟与窗口动作，不属于 helper 的标准输入协议。
function notify(event, fields = {}) {
  if (process.connected) process.send({ event, ...fields });
}

function finish(raw, exitCode = 0) {
  if (finished) return;
  finished = true;
  clearTimeout(deadline);
  process.stderr.write(config.stderr || "", () => {
    process.stdout.write(raw, () => process.exit(exitCode));
  });
}

function expire() {
  finish(JSON.stringify({
    protocol: 2,
    status: "error",
    code: "timeout",
    message: "Browser session helper timed out",
  }) + "\n", 1);
}

function emit() {
  if (finished || !requestReceived) return;
  if (config.mode === "hang") return;
  if (config.mode === "eof") return finish("");
  if (config.mode === "badJSON") return finish("{invalid fixture JSON}\n");
  const raw = config.raw === undefined ? JSON.stringify(config.result) + "\n" : config.raw;
  const exitCode = config.exitCode ?? (config.result?.status === "error" ? 1 : 0);
  finish(config.mode === "extraLine" ? raw + "unexpected extra line\n" : raw, exitCode);
}

process.on("message", (message) => {
  if (message.action === "advance") {
    elapsed += message.ms;
    notify("advanced", { elapsed });
    if (requestReceived && elapsed >= HELPER_TIMEOUT_MS) expire();
  } else if (message.action === "release") {
    emit();
  }
});

process.stdin.on("error", () => {
  finish(JSON.stringify({ protocol: 2, status: "error", code: "inputClosed", message: "Fixture input pipe failed" }) + "\n", 1);
});

function readRequest(raw) {
  const newline = raw.indexOf("\n");
  if (newline < 0 || raw.slice(newline + 1).trim()) throw new Error("Fixture request framing invalid");
  const text = raw.slice(0, newline).trim();
  const token = /"(?:[^"\\\u0000-\u001f]|\\(?:["\\/bfnrt]|u[0-9a-fA-F]{4}))*"|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null/y;
  let at = 0;
  const space = () => { while (/[ \t\r\n]/.test(text[at] || "")) at++; };
  const take = (character) => {
    space();
    if (text[at++] !== character) throw new Error("Fixture request JSON invalid");
  };
  const next = () => {
    space();
    token.lastIndex = at;
    const match = token.exec(text);
    if (!match) throw new Error("Fixture request token invalid");
    at = token.lastIndex;
    return match[0];
  };
  const keys = new Set();
  take("{");
  space();
  if (text[at] !== "}") {
    for (;;) {
      const keyToken = next();
      if (!keyToken.startsWith('"')) throw new Error("Fixture request key invalid");
      const key = JSON.parse(keyToken);
      if (keys.has(key)) throw new Error("Fixture request duplicate key");
      keys.add(key);
      take(":");
      const value = next();
      if (key === "protocol" && value !== "2") throw new Error("Fixture request protocol invalid");
      space();
      if (text[at] === "}") break;
      take(",");
    }
  }
  take("}");
  space();
  if (at !== text.length) throw new Error("Fixture request trailing JSON");
  const request = JSON.parse(text);
  const selected = keys.has("browser") || keys.has("profile");
  const fields = selected ? ["protocol", "operation", "language", "browser", "profile"] : ["protocol", "operation", "language"];
  if (keys.size !== fields.length || !fields.every((key) => keys.has(key))
    || !["en", "zh-CN"].includes(request.language)
    || !["signIn", "importSelected"].includes(request.operation)
    || (request.operation === "importSelected" && !selected)) throw new Error("Fixture request fields invalid");
  if (selected && (typeof request.browser !== "string" || !/^(chrome|chromium|edge|brave|arc|vivaldi|opera|firefox|safari)$/.test(request.browser)
    || typeof request.profile !== "string" || !/^[0-9a-f]{64}$/.test(request.profile))) throw new Error("Fixture request source invalid");
  return request;
}

(async () => {
  let raw = "";
  for await (const chunk of process.stdin) {
    raw += chunk.toString("utf8");
    if (Buffer.byteLength(raw) > 4096) throw new Error("Fixture request too large");
  }
  const request = readRequest(raw);
  requestReceived = true;
  notify("request", { request });
  deadline = setTimeout(expire, HELPER_TIMEOUT_MS);
  if (elapsed >= HELPER_TIMEOUT_MS) expire();
  else if (!config.gated) emit();
})().catch(() => {
  finish(JSON.stringify({ protocol: 2, status: "error", code: "invalidRequest", message: "Fixture request invalid" }) + "\n", 1);
});
