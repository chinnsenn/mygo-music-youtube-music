import assert from "node:assert/strict";
import test from "node:test";
import {
  fixtureProgram, consume, success, NEW_COOKIE, MAX_STDOUT_BYTES,
  HELPER_TIMEOUT_MS, harness, observe, turn,
  paddedSuccess, RAW_PROTOCOL_CASES,
} from "./support/harness.mjs";

const request = '{"protocol":2,"operation":"signIn","language":"en"}\n';
function start(t, config, input = request) {
  const record = fixtureProgram(config);
  t.after(async () => {
    if (!record.finished) record.proc.kill();
    await record.completion;
  });
  record.proc.write(input);
  record.proc.closeStdin();
  return record;
}

test("fixture: real stdin request, one result, EOF and successful exit", { timeout: 5000 }, async (t) => {
  const record = start(t, { result: success() });
  assert.deepEqual(await record.request, { protocol: 2, operation: "signIn", language: "en" });
  const { lines, code } = await consume(record);
  assert.equal(code, 0);
  assert.deepEqual(lines.map(JSON.parse), [{ protocol: 2, status: "ok", cookie: NEW_COOKIE, browser: "firefox", profile: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" }]);
  assert.equal(record.transportError, null);
  assert.equal(record.waitCalls, 1);
});

for (const [result, exitCode] of [
  [{ protocol: 2, status: "cancelled" }, 0],
  [{ protocol: 2, status: "error", code: "permissionDenied", message: "Fixture access denied" }, 1],
]) {
  test(`fixture: ${result.status} survives actual stdout transport`, { timeout: 5000 }, async (t) => {
    const record = start(t, { result });
    const output = await consume(record);
    assert.deepEqual(JSON.parse(output.lines[0]), result);
    assert.equal(output.code, exitCode);
    assert.equal(record.transportError, null);
  });
}

for (const [mode, expected] of [
  ["eof", []],
  ["badJSON", ["{invalid fixture JSON}"]],
  ["extraLine", [JSON.stringify(success()), "unexpected extra line"]],
]) {
  test(`fixture: deliberate ${mode}, not a transport failure`, { timeout: 5000 }, async (t) => {
    const record = start(t, { mode, result: success() });
    const output = await consume(record);
    assert.deepEqual(output.lines, expected);
    assert.equal(output.code, 0);
    assert.equal(record.transportError, null);
  });
}

test("fixture: nonzero exit and stderr remain distinguishable from EOF", { timeout: 5000 }, async (t) => {
  const record = start(t, { result: success(), exitCode: 7, stderr: "Fixture synthetic crash\n" });
  const output = await consume(record);
  assert.equal(output.code, 7);
  assert.equal(JSON.parse(output.lines[0]).status, "ok");
  assert.equal(record.proc.errorOutput(), "Fixture synthetic crash\n");
});

test("fixture: gate really delays output until the synthetic window action", { timeout: 5000 }, async (t) => {
  const record = start(t, { result: success(), gated: true });
  await record.request;
  const pending = observe(record.proc.readLine());
  await turn();
  assert.equal(pending.status, "pending");
  record.release();
  await pending.done;
  assert.equal(JSON.parse(pending.value).cookie, NEW_COOKIE);
  assert.equal(await record.proc.readLine(), null);
  assert.equal(await record.proc.wait(), 0);
});

test("fixture: 240s helper deadline emits a real protocol error and exits", { timeout: 5000 }, async (t) => {
  const record = start(t, { mode: "hang" });
  await record.request;
  const pending = observe(consume(record));
  await record.advanceHelper(HELPER_TIMEOUT_MS - 1);
  await turn();
  assert.equal(pending.status, "pending");
  await record.advanceHelper(1);
  await pending.done;
  assert.equal(pending.value.code, 1);
  assert.deepEqual(JSON.parse(pending.value.lines[0]), { protocol: 2, status: "error", code: "timeout", message: "Browser session helper timed out" });
});

test("fixture: oversized stdout is delivered, not silently clipped by adapter", { timeout: 5000 }, async (t) => {
  const record = start(t, { raw: "x".repeat(MAX_STDOUT_BYTES + 1) + "\n" });
  const output = await consume(record);
  assert.equal(output.lines[0], "x".repeat(MAX_STDOUT_BYTES + 1));
  assert.equal(record.stdoutBytes, MAX_STDOUT_BYTES + 2);
  assert.equal(output.code, 0);
});

test("fixture: invalid stdin is a specific fixture input failure", { timeout: 5000 }, async (t) => {
  const record = fixtureProgram({ result: success() });
  t.after(async () => { if (!record.finished) record.proc.kill(); await record.completion; });
  record.proc.write('{"protocol":9}\n');
  record.proc.closeStdin();
  const output = await consume(record);
  assert.equal(output.code, 1);
  assert.deepEqual(JSON.parse(output.lines[0]), { protocol: 2, status: "error", code: "invalidRequest", message: "Fixture request invalid" });
});

test("fixture: the actual plugin account export loads and authenticates offline", { timeout: 5000 }, async (t) => {
  const h = await harness(t);
  const account = await h.plugin.account();
  assert.equal(account.id, "@fixture-old");
  assert.equal(account.name, "Fixture old");
  assert.equal(h.fetches[0].headers.cookie, h.storage.get("authSession")?.cookie);
  assert.equal(h.webCalls.length, 0);
});

test("synthetic host disable kills the actual waiting child, without onDisable", { timeout: 5000 }, async (t) => {
  const h = await harness(t, { fixtures: [{ mode: "hang" }] });
  // 直接验证 adapter 的宿主侧 Close：不调用任何虚构的插件生命周期导出。
  const record = fixtureProgram({ mode: "hang" });
  h.procs.push(record);
  record.proc.write(request);
  record.proc.closeStdin();
  await record.request;
  const output = observe(consume(record));
  await h.closeHost();
  await output.done;
  assert.equal(record.finished, true);
  assert.equal(record.killCalls, 1);
  assert.equal(output.value.code, -1);
  assert.deepEqual(output.value.lines, []);
});

test("export/fixture integration reaches the synthesized account response", { timeout: 5000 }, async (t) => {
  const h = await harness(t);
  const account = await h.plugin.signIn();
  assert.equal(account.id, "@fixture-new");
  assert.equal(account.name, "Fixture new");
  assert.equal(h.fetches[0].headers.cookie, NEW_COOKIE);
  assert.equal(h.procs[0].finished, true);
  assert.equal(h.procs[0].transportError, null);
  assert.equal(h.procs[0].origin, "host.spawn");
  assert.equal(h.procs[0].waitCalls, 1);
  assert.equal(h.webCalls.length, 0);
  assert.deepEqual(await h.procs[0].request, { protocol: 2, operation: "signIn", language: "en" });
});

test("fixture: legal success with trailing JSON whitespace fills exactly 64KiB", { timeout: 5000 }, async (t) => {
  const config = paddedSuccess();
  const record = start(t, config);
  const output = await consume(record);
  assert.equal(record.stdoutBytes, MAX_STDOUT_BYTES);
  assert.deepEqual(output.lines, [config.raw.slice(0, -1)]);
  assert.deepEqual(JSON.parse(output.lines[0]), success());
  assert.equal(output.code, 0);
  assert.equal(record.transportError, null);
});

for (const [name, config] of RAW_PROTOCOL_CASES) {
  test(`fixture: raw ${name} remains byte-faithful on real stdout`, { timeout: 5000 }, async (t) => {
    const record = start(t, config);
    const output = await consume(record);
    assert.deepEqual(output.lines, [config.raw.slice(0, -1)]);
    assert.equal(output.code, config.exitCode);
    assert.equal(record.stdoutBytes, Buffer.byteLength(config.raw));
    assert.equal(record.transportError, null);
  });
}

test("fixture: explicit error plus exit 0 is preserved for consumer rejection", { timeout: 5000 }, async (t) => {
  const record = start(t, {
    result: { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture denied" },
    exitCode: 0,
  });
  const output = await consume(record);
  assert.equal(JSON.parse(output.lines[0]).status, "error");
  assert.equal(output.code, 0);
  assert.equal(record.transportError, null);
});

for (const operation of ["signIn", "importSelected"]) {
  test(`fixture: protocol2 ${operation} carries one opaque selected source`, { timeout: 5000 }, async (t) => {
    const source = { browser: "chrome", profile: "b".repeat(64) };
    const selectedRequest = { protocol: 2, operation, language: "zh-CN", ...source };
    const record = start(t, { result: { ...success(), ...source } }, JSON.stringify(selectedRequest) + "\n");
    const output = await consume(record);
    assert.equal(output.code, 0);
    const result = JSON.parse(output.lines[0]);
    assert.equal(result.status, "ok");
    assert.deepEqual({ browser: result.browser, profile: result.profile }, source);
    assert.deepEqual(await record.request, selectedRequest);
    assert.equal(record.transportError, null);
  });
}

for (const [name, input] of [
  ["legacy protocol", '{"protocol":1,"operation":"signIn","language":"en"}\n'],
  ["arbitrary source path", JSON.stringify({ protocol: 2, operation: "importSelected", language: "en", browser: "chrome", profile: "a".repeat(64), path: "/synthetic/never-open" }) + "\n"],
  ["missing selected source", '{"protocol":2,"operation":"importSelected","language":"en"}\n'],
  ["partial preselection", '{"protocol":2,"operation":"signIn","language":"en","browser":"chrome"}\n'],
  ["duplicate operation", '{"protocol":2,"operation":"signIn","operation":"importSelected","language":"en"}\n'],
]) {
  test(`fixture: strict protocol2 rejects ${name}`, { timeout: 5000 }, async (t) => {
    const record = start(t, { result: success() }, input);
    const output = await consume(record);
    assert.equal(output.code, 1);
    assert.deepEqual(JSON.parse(output.lines[0]), { protocol: 2, status: "error", code: "invalidRequest", message: "Fixture request invalid" });
    assert.equal(record.transportError, null);
  });
}
