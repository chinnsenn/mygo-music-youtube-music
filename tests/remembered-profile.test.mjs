import assert from "node:assert/strict";
import test from "node:test";
import { harness, success, accountBody, response, plain, observe, turn, deferred, OLD_COOKIE, NEW_COOKIE, OTHER_COOKIE, LOGIN_TIMEOUT_MS } from "./support/harness.mjs";
import { diskSession } from "./support/disk-session.mjs";

const SOURCE = { browser: "chrome", profile: "a".repeat(64) };

function trackedStorage(record) {
  const values = new Map([["authSession", structuredClone(record)]]);
  const writes = [];
  return {
    writes,
    has: (key) => values.has(key),
    get: (key) => structuredClone(values.get(key)),
    set(key, value) {
      writes.push({ key, value: structuredClone(value) });
      values.set(key, structuredClone(value));
    },
    delete: (key) => values.delete(key),
  };
}

test("remembered profile: first account refreshes the selected source and commits the validated record atomically", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const storage = trackedStorage(previous);
  const h = await harness(t, {
    storage,
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }],
    fetch: (request) => {
      assert.ok(request.headers.cookie === NEW_COOKIE, "Candidate validation must use the freshly imported synthetic session");
      assert.deepEqual(storage.get("authSession"), previous, "Candidate validation must not publish a partial or unvalidated record");
      return response(accountBody("retained"));
    },
  });

  const account = await h.plugin.account();
  assert.ok(account && account.id === "@fixture-retained", "A saved source must produce a validated Account on its first authenticated read");
  assert.equal(account.name, "Fixture retained");
  assert.equal(h.procs.length, 1, "One authenticated read must import one explicit source");
  const process = h.procs[0];
  assert.deepEqual(await process.request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
  assert.equal(process.waitCalls, 1);
  assert.equal(process.transportError, null);
  assert.equal(await process.completion, 0);
  assert.equal(h.fetches.length, 1, "The first account call must reuse the candidate-validated Account");
  assert.equal(h.prompts.length, 0, "Remembered-source import must not open the manual picker prompt");
  assert.equal(h.webCalls.length, 0);
  assert.equal(storage.writes.length, 1, "Publish cookie, source and account identity as one record");
  assert.equal(storage.writes[0].key, "authSession");
  const committed = storage.get("authSession");
  assert.ok(committed.cookie === NEW_COOKIE, "The successful record must contain the fresh synthetic session");
  assert.deepEqual(plain(committed.source), SOURCE);
  assert.equal(committed.accountHandle, "@fixture-retained");
  assert.deepEqual(Object.keys(committed).sort(), ["accountHandle", "cookie", "source"]);
});

test("remembered profile: concurrent account home and playlists share one refresh and validated Account", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const storage = trackedStorage(previous);
  const h = await harness(t, {
    storage,
    allowEndpoints: ["browse"],
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE }, gated: true }],
    fetch: (request) => {
      assert.ok(request.headers.cookie === NEW_COOKIE, "All first-boot requests must use the freshly imported session");
      if (new URL(request.url).pathname.endsWith("/account/account_menu")) {
        assert.deepEqual(storage.get("authSession"), previous);
        return response(accountBody("retained"));
      }
      assert.ok(storage.get("authSession").cookie === NEW_COOKIE, "Browse must follow the atomic validated commit");
      return response({});
    },
  });
  const pending = observe(Promise.all([h.plugin.account(), h.plugin.home(), h.plugin.playlists()]));
  const process = await h.nextProcess();
  assert.deepEqual(await process.request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
  assert.equal(h.fetches.length, 0, "No authenticated endpoint may race ahead of source refresh");
  process.release();
  await pending.done;
  assert.equal(pending.status, "fulfilled");
  const [account, home, playlists] = pending.value;
  assert.equal(account.id, "@fixture-retained");
  assert.equal(account.name, "Fixture retained");
  assert.deepEqual(plain(home), { title: "Home", sections: [] });
  assert.deepEqual(plain(playlists), []);
  assert.equal(h.procs.length, 1);
  assert.equal(storage.writes.length, 1);
  assert.equal(h.fetches.filter((request) => new URL(request.url).pathname.endsWith("/account/account_menu")).length, 1);
  assert.deepEqual(h.fetches.filter((request) => request.body.browseId).map((request) => request.body.browseId).sort(), ["FEmusic_home", "FEmusic_liked_playlists"]);
  assert.equal(h.prompts.length, 0);
  assert.equal(h.webCalls.length, 0);
  assert.equal(process.waitCalls, 1);
});

for (const [name, result, body, code] of [
  ["different source with the same account", { ...success(NEW_COOKIE), ...SOURCE, profile: "b".repeat(64) }, accountBody("retained"), "protocol"],
  ["same source and same Cookie with a different handle", { ...success(OLD_COOKIE), ...SOURCE }, { actions: [{ activeAccountHeaderRenderer: { accountName: { simpleText: "Fixture retained" }, channelHandle: { simpleText: "@fixture-other" } } }] }, "accountChanged"],
  ["same display name cannot replace a missing handle", { ...success(NEW_COOKIE), ...SOURCE }, { actions: [{ activeAccountHeaderRenderer: { accountName: { simpleText: "Fixture retained" } } }] }, "identityRequired"],
]) {
  test(`remembered profile: rejects ${name} without changing the saved record`, { timeout: 5000 }, async (t) => {
    const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
    const storage = trackedStorage(previous);
    const h = await harness(t, { storage, fixtures: [{ result }], fetch: () => response(body) });
    const state = observe(h.plugin.account());
    await state.done;
    assert.equal(state.status, "rejected", "Source and independently parsed channel handle must both match before accepting a refresh");
    assert.equal(state.error.code, code);
    assert.deepEqual(storage.get("authSession"), previous);
    assert.equal(storage.writes.length, 0);
    assert.equal(h.procs.length, 1);
    assert.deepEqual(await h.procs[0].request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
    if (name.startsWith("different source")) assert.equal(h.fetches.length, 0, "An unexpected source must not enter candidate validation");
    const repeated = observe(h.plugin.account());
    await repeated.done;
    assert.equal(repeated.status, "rejected");
    assert.equal(h.procs.length, 1, "A failed boot refresh must be memoized, not retried");
    assert.equal(h.webCalls.length, 0);
  });
}

test("remembered profile: signOut cancels an in-flight auto validation and its late success cannot restore authorization", { timeout: 5000 }, async (t) => {
  const storage = trackedStorage({ cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" });
  let gate;
  const h = await harness(t, { storage, fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }], fetch: () => gate.promise });
  gate = h.hold();
  const refresh = observe(h.plugin.account());
  await h.nextFetch();
  h.plugin.signOut();
  await refresh.done;
  assert.equal(refresh.status, "rejected");
  assert.equal(storage.has("authSession"), false);
  assert.equal(storage.has("cookie"), false);
  gate.resolve(response(accountBody("retained")));
  await turn();
  assert.equal(storage.has("authSession"), false, "A late candidate must not restore the removed authorization");
  assert.equal(await h.plugin.account(), null);
  assert.deepEqual(plain(await h.plugin.playlists()), []);
  assert.equal(h.procs.length, 1, "Signed-out reads must not launch another automatic helper");
  assert.equal(storage.writes.length, 0);
});

test("remembered profile: seven-day disk restart reimports the same source in a fresh VM and signOut survives the next boot", { timeout: 10000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const disk = diskSession(t, previous);
  const initialTime = 1_700_000_000_000;
  const first = await harness(t, {
    storage: disk.storage,
    now: initialTime,
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }],
    fetch: (request) => {
      assert.ok(request.headers.cookie === NEW_COOKIE);
      return response(accountBody("retained"));
    },
  });
  assert.equal((await first.plugin.account()).id, "@fixture-retained");
  assert.equal(first.procs.length, 1);
  assert.deepEqual(await first.procs[0].request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
  await first.closeHost();

  const rebootStorage = disk.reopen();
  assert.ok(rebootStorage.get("authSession").cookie === NEW_COOKIE, "The next VM must load the actual prior disk commit, without Map reseeding");
  const second = await harness(t, {
    storage: rebootStorage,
    now: initialTime + 7 * 24 * 60 * 60 * 1000,
    fixtures: [{ result: { ...success(OTHER_COOKIE), ...SOURCE } }],
    fetch: (request) => {
      assert.ok(request.headers.cookie === OTHER_COOKIE, "A new boot must validate the newly read Profile session, not the previous disk Cookie");
      return response(accountBody("retained"));
    },
  });
  assert.equal((await second.plugin.account()).id, "@fixture-retained");
  assert.equal((await second.plugin.account()).name, "Fixture retained");
  assert.equal(second.procs.length, 1, "Subsequent reads in this VM must not import again");
  assert.deepEqual(await second.procs[0].request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
  const persisted = disk.reopen().get("authSession");
  assert.ok(persisted.cookie === OTHER_COOKIE);
  assert.deepEqual(persisted.source, SOURCE);
  assert.equal(persisted.accountHandle, "@fixture-retained");
  second.plugin.signOut();
  await second.closeHost();

  const third = await harness(t, { storage: disk.reopen(), now: initialTime + 8 * 24 * 60 * 60 * 1000 });
  assert.equal(await third.plugin.account(), null);
  assert.deepEqual(plain(await third.plugin.playlists()), []);
  assert.equal(third.procs.length, 0, "Disk-persisted signOut must revoke automatic source import on a fresh boot");
  assert.equal(third.fetches.length, 0);
});

test("remembered profile edge: legacy Cookie migrates once on real disk without granting automatic source import", { timeout: 5000 }, async (t) => {
  const disk = diskSession(t, undefined);
  disk.storage.set("cookie", OLD_COOKIE);
  const writes = [];
  const storage = {
    ...disk.storage,
    set(key, value) {
      writes.push({ key, value: structuredClone(value), oldStillPresent: disk.storage.has("cookie") });
      disk.storage.set(key, value);
    },
  };
  const first = await harness(t, { storage });
  assert.equal((await first.plugin.account()).id, "@fixture-old");
  assert.equal((await first.plugin.account()).name, "Fixture old");
  assert.equal(writes.length, 1, "Legacy migration must be one complete write, not a persistent read alias");
  assert.equal(writes[0].key, "authSession");
  assert.equal(writes[0].oldStillPresent, true, "The old value must remain until the new record write succeeds");
  assert.deepEqual(writes[0].value, { cookie: OLD_COOKIE, source: null, accountHandle: "" });
  assert.equal(storage.has("cookie"), false);
  assert.equal(first.procs.length, 0);
  await first.closeHost();
  const second = await harness(t, { storage: disk.reopen() });
  assert.equal((await second.plugin.account()).id, "@fixture-old");
  assert.deepEqual(second.storage.get("authSession"), { cookie: OLD_COOKIE, source: null, accountHandle: "" });
  assert.equal(second.storage.has("cookie"), false);
  assert.equal(second.procs.length, 0, "A migrated Cookie has no manual-source authorization on a later VM");
});

test("remembered profile edge: failed legacy migration preserves the disk Cookie and reports storage failure", { timeout: 5000 }, async (t) => {
  const disk = diskSession(t, undefined);
  disk.storage.set("cookie", OLD_COOKIE);
  let attempted = 0;
  const storage = {
    ...disk.storage,
    set(key, value) {
      if (key === "authSession") {
        attempted++;
        throw new Error("Fixture migration write denied");
      }
      disk.storage.set(key, value);
    },
  };
  const state = observe((async () => {
    const h = await harness(t, { storage, fetch: () => { assert.fail("A failed migration must not proceed to an account request"); } });
    return h.plugin.account();
  })());
  await state.done;
  assert.equal(state.status, "rejected");
  assert.equal(state.error.code, "storage");
  assert.equal(attempted, 1);
  assert.ok(disk.reopen().get("cookie") === OLD_COOKIE);
  assert.equal(disk.reopen().has("authSession"), false);
});

test("remembered profile edge: missing saved handle requires identity without a display-name fallback", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "" };
  const storage = trackedStorage(previous);
  const h = await harness(t, { storage, fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }], fetch: () => response(accountBody("retained")) });
  const state = observe(h.plugin.account());
  await state.done;
  assert.equal(state.status, "rejected");
  assert.equal(state.error.code, "identityRequired");
  assert.deepEqual(storage.get("authSession"), previous);
  assert.equal(storage.writes.length, 0);
  const attempts = h.procs.length;
  const repeated = observe(h.plugin.account());
  await repeated.done;
  assert.equal(repeated.status, "rejected");
  assert.equal(repeated.error.code, "identityRequired");
  assert.equal(h.procs.length, attempts, "Identity failure must be memoized, not trigger account scanning");
  assert.equal(h.webCalls.length, 0);
});

for (const [name, fixture, fetch, code, token, status] of [
  ["profileUnavailable", { result: { protocol: 2, status: "error", code: "profileUnavailable", message: "Fixture profile missing" } }, null, "profileUnavailable"],
  ["permissionDenied", { result: { protocol: 2, status: "error", code: "permissionDenied", message: "Fixture denied" } }, null, "permissionDenied"],
  ["network", { result: { ...success(NEW_COOKIE), ...SOURCE } }, () => Promise.reject(new Error("Fixture network failed")), "network", "YTM_NETWORK", null],
  ["candidate401", { result: { ...success(NEW_COOKIE), ...SOURCE } }, () => response({}, 401), "validation", "YTM_AUTH", 401],
  ["timeout", { result: { protocol: 2, status: "error", code: "timeout", message: "Fixture timed out" } }, null, "timeout"],
  ["invalid helper JSON", { mode: "badJSON" }, null, "protocol"],
]) {
  test(`remembered profile edge: automatic ${name} keeps the full record and cannot fall back or retry`, { timeout: 5000 }, async (t) => {
    const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
    const storage = trackedStorage(previous);
    const h = await harness(t, { storage, fixtures: [fixture], fetch: fetch || (() => { assert.fail("A helper error must not attempt account validation"); }) });
    const state = observe(h.plugin.account());
    await state.done;
    assert.equal(state.status, "rejected");
    assert.equal(state.error.code, code);
    if (token) {
      assert.match(state.error.message, new RegExp(`\\b${token}\\b`));
      if (status === null) assert.doesNotMatch(state.error.message, /\bHTTP\b/i);
      else assert.match(state.error.message, new RegExp(`\\bHTTP ${status}\\b`));
    }
    assert.deepEqual(storage.get("authSession"), previous);
    assert.equal(storage.writes.length, 0);
    assert.equal(h.procs.length, 1);
    assert.deepEqual(await h.procs[0].request, { protocol: 2, operation: "importSelected", language: "en", ...SOURCE });
    const count = h.fetches.length;
    const repeated = observe(h.plugin.account());
    await repeated.done;
    assert.equal(repeated.status, "rejected");
    assert.equal(repeated.error.code, code);
    if (token) assert.equal(repeated.error.message, state.error.message, "A repeated account read must retain the safe diagnostic");
    assert.equal(h.procs.length, 1);
    assert.equal(h.fetches.length, count);
    assert.equal(h.prompts.length, 0);
    assert.equal(h.webCalls.length, 0);
  });
}

test("remembered profile edge: manual cancel preselects the remembered source without losing its record", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const storage = trackedStorage(previous);
  const h = await harness(t, { storage, fixtures: [{ result: { protocol: 2, status: "cancelled" } }] });
  const state = observe(h.plugin.signIn());
  await state.done;
  assert.equal(state.status, "rejected");
  assert.equal(state.error.code, "cancelled");
  assert.deepEqual(await h.procs[0].request, { protocol: 2, operation: "signIn", language: "en", ...SOURCE });
  assert.deepEqual(storage.get("authSession"), previous);
  assert.equal(storage.writes.length, 0);
  assert.equal(h.fetches.length, 0);
  assert.equal(h.procs.length, 1);
});

test("remembered profile edge: successful manual selection replaces source and account without an extra same-VM auto import", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const nextSource = { browser: "chrome", profile: "b".repeat(64) };
  const storage = trackedStorage(previous);
  const h = await harness(t, { storage, fixtures: [{ result: { ...success(OTHER_COOKIE), ...nextSource } }] });
  const account = await h.plugin.signIn();
  assert.equal(account.id, "@fixture-other");
  assert.equal(account.name, "Fixture other");
  assert.deepEqual(await h.procs[0].request, { protocol: 2, operation: "signIn", language: "en", ...SOURCE });
  assert.deepEqual(storage.get("authSession"), { cookie: OTHER_COOKIE, source: nextSource, accountHandle: "@fixture-other" });
  assert.equal(storage.writes.length, 1);
  assert.equal((await h.plugin.account()).id, "@fixture-other");
  assert.equal(h.procs.length, 1);
  assert.equal(h.fetches.every((request) => request.headers.cookie === OTHER_COOKIE), true);
});

test("remembered profile edge: manual success without a handle stays explicit and the next VM requires identity", { timeout: 5000 }, async (t) => {
  const storage = trackedStorage({ cookie: OLD_COOKIE, source: null, accountHandle: "" });
  const body = { actions: [{ activeAccountHeaderRenderer: { accountName: { simpleText: "Fixture named account" } } }] };
  const first = await harness(t, { storage, fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }], fetch: () => response(body) });
  const account = await first.plugin.signIn();
  assert.equal(account.name, "Fixture named account");
  assert.deepEqual(storage.get("authSession"), { cookie: NEW_COOKIE, source: SOURCE, accountHandle: "" });
  await first.closeHost();
  const writes = storage.writes.length;
  const second = await harness(t, { storage });
  const refresh = observe(second.plugin.account());
  await refresh.done;
  assert.equal(refresh.status, "rejected");
  assert.equal(refresh.error.code, "identityRequired");
  assert.equal(storage.writes.length, writes);
  assert.deepEqual(storage.get("authSession"), { cookie: NEW_COOKIE, source: SOURCE, accountHandle: "" });
});

test("remembered profile edge: manual replacement invalidates an in-flight auto candidate and its late success", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const nextSource = { browser: "chrome", profile: "b".repeat(64) };
  const storage = trackedStorage(previous);
  let gate;
  const h = await harness(t, {
    storage,
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }, { result: { ...success(OTHER_COOKIE), ...nextSource } }],
    fetch: (request) => request.headers.cookie === NEW_COOKIE ? gate.promise : response(accountBody("other")),
  });
  gate = deferred();
  t.after(() => gate.resolve(response(accountBody("retained"))));
  const automatic = observe(h.plugin.account());
  await turn();
  assert.equal(automatic.status, "pending", "A saved-source account call must await its candidate before manual replacement");
  await h.nextFetch();
  const manual = await h.plugin.signIn();
  assert.equal(manual.id, "@fixture-other");
  await automatic.done;
  assert.equal(automatic.status, "rejected");
  assert.deepEqual(await h.procs[1].request, { protocol: 2, operation: "signIn", language: "en", ...SOURCE });
  gate.resolve(response(accountBody("retained")));
  await turn();
  assert.deepEqual(storage.get("authSession"), { cookie: OTHER_COOKIE, source: nextSource, accountHandle: "@fixture-other" });
  assert.equal(storage.writes.length, 1, "The canceled automatic candidate must never commit before or after manual success");
  assert.equal((await h.plugin.account()).id, "@fixture-other");
  assert.equal(h.procs.length, 2);
});

test("remembered profile edge: automatic candidate deadline cancels a pending fetch and rejects its late commit", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: SOURCE, accountHandle: "@fixture-retained" };
  const storage = trackedStorage(previous);
  const gate = deferred();
  t.after(() => gate.resolve(response(accountBody("retained"))));
  const h = await harness(t, {
    storage,
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }],
    fetch: () => gate.promise,
  });
  const refresh = observe(h.plugin.account());
  await h.nextFetch();
  await h.time.advance(LOGIN_TIMEOUT_MS - 1);
  assert.equal(refresh.status, "pending", "Automatic candidate validation remains pending immediately before the shared deadline");
  assert.deepEqual(storage.get("authSession"), previous);
  assert.equal(storage.writes.length, 0);
  await h.time.advance(1);
  assert.equal(refresh.status, "rejected", "The 270s transaction deadline must include automatic candidate fetch");
  assert.equal(refresh.error.code, "timeout");
  assert.deepEqual(storage.get("authSession"), previous);
  gate.resolve(response(accountBody("retained")));
  await turn();
  assert.deepEqual(storage.get("authSession"), previous, "A successful response arriving after the deadline cannot commit");
  assert.equal(storage.writes.length, 0);
  const repeated = observe(h.plugin.account());
  await repeated.done;
  assert.equal(repeated.status, "rejected");
  assert.equal(repeated.error.code, "timeout");
  assert.equal(h.procs.length, 1, "The failed automatic transaction must remain memoized in this VM");
  assert.equal(h.fetches.length, 1);
});

test("remembered profile edge: a host write that mutates then fails restores the previous manual session and authorization", { timeout: 5000 }, async (t) => {
  const previous = { cookie: OLD_COOKIE, source: null, accountHandle: "@fixture-old" };
  const values = new Map([["authSession", structuredClone(previous)]]);
  let rejectNextWrite = true;
  let mutatedBeforeError = false;
  const storage = {
    has: (key) => values.has(key),
    get: (key) => structuredClone(values.get(key)),
    set(key, value) {
      values.set(key, structuredClone(value));
      if (key === "authSession" && rejectNextWrite) {
        rejectNextWrite = false;
        mutatedBeforeError = values.get(key).cookie === NEW_COOKIE;
        throw new Error("Fixture host persistence failed after memory mutation");
      }
    },
    delete: (key) => values.delete(key),
  };
  const h = await harness(t, {
    storage,
    fixtures: [{ result: { ...success(NEW_COOKIE), ...SOURCE } }],
    fetch: (request) => response(accountBody(request.headers.cookie === OLD_COOKIE ? "old" : "new")),
  });
  const manual = observe(h.plugin.signIn());
  await manual.done;
  assert.equal(manual.status, "rejected");
  assert.equal(manual.error.code, "storage");
  assert.equal(mutatedBeforeError, true, "The storage boundary must emulate host memory mutation before reporting persistence failure");
  assert.ok(JSON.stringify(storage.get("authSession")) === JSON.stringify(previous), "A failed host write must restore the complete previous Cookie, source authorization and account identity");
  assert.equal(storage.has("cookie"), false);
  const account = await h.plugin.account();
  assert.equal(account.id, "@fixture-old");
  assert.equal(account.name, "Fixture old");
  assert.ok(h.fetches.at(-1).headers.cookie === OLD_COOKIE, "Recovery must authenticate with the previous session, not the rejected candidate");
  assert.equal(h.procs.length, 1, "The failed new source must not acquire automatic-import authorization");
  assert.equal(h.webCalls.length, 0);
});
