import { mkdtempSync, readFileSync, writeFileSync, renameSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

export function openDiskStorage(file) {
  const read = () => JSON.parse(readFileSync(file, "utf8"));
  const commit = (value) => {
    const next = `${file}.next`;
    writeFileSync(next, JSON.stringify(value), { mode: 0o600 });
    renameSync(next, file);
  };
  return {
    has: (key) => Object.hasOwn(read(), key),
    get: (key) => read()[key],
    set(key, value) {
      const record = read();
      record[key] = structuredClone(value);
      commit(record);
    },
    delete(key) {
      const record = read();
      delete record[key];
      commit(record);
    },
  };
}

export function diskSession(t, record) {
  const dir = mkdtempSync(path.join(tmpdir(), "ytm-session-fixture-"));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const file = path.join(dir, "storage.json");
  writeFileSync(file, JSON.stringify({ authSession: record }), { mode: 0o600 });
  return { file, storage: openDiskStorage(file), reopen: () => openDiskStorage(file) };
}
