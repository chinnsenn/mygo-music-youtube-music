import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { createReadStream } from "node:fs";
import fs from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("../", import.meta.url));
const HELPER = path.join(ROOT, "helper");
const DIST = path.join(ROOT, "dist");
const TOOLCHAIN = "go1.27.4";
const MYGO = "v0.9.0";
const ENTRY = "./cmd/browser-session";
const IDENTITY = "com.chinnsenn.ytm-go.browser-session";
const OWNED_BIN = "ytm-browser-session-build-v1";
const GOOS = { darwin: "darwin", linux: "linux", win32: "windows" }[process.platform];
const GOARCH = { arm64: "arm64", x64: "amd64" }[process.arch];
const nativePlatform = `${GOOS}/${GOARCH}`;
const executable = {
  darwin: "browser-session.app/Contents/MacOS/browser-session",
  linux: "browser-session",
  windows: "browser-session.exe",
};

function options(args) {
  const value = { platform: nativePlatform, signIdentity: "-", release: false, packageOnly: false, checkOnly: false, cross: false };
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === "--help") {
      console.log(`Usage: build-helper.sh [--platform GOOS/GOARCH] [--release] [--sign-identity NAME]\n       build-helper.sh --package-only [--platform GOOS/GOARCH]\n       build-helper.sh --check-only\n       build-helper.sh --cross-compile-only --platform GOOS/GOARCH\nWindows: build-helper.ps1 accepts the same arguments.\nDefault: native development zip in dist/development; also prepares bin for source installation.\nCross compilation: metadata validation only; no runnable claim, source bin installation or plugin zip.\nToolchain: ${TOOLCHAIN}; MyGo: ${MYGO}; entry: ${ENTRY}.`);
      return null;
    }
    if (["--platform", "--sign-identity"].includes(arg)) {
      const next = args[++i];
      if (!next || next.startsWith("--")) throw new Error(`Missing value for ${arg}`);
      value[arg === "--platform" ? "platform" : "signIdentity"] = next;
    } else if (arg === "--release") value.release = true;
    else if (arg === "--package-only") value.packageOnly = true;
    else if (arg === "--check-only") value.checkOnly = true;
    else if (arg === "--cross-compile-only") value.cross = true;
    else throw new Error(`Unknown argument: ${arg}`);
  }
  if (!/^(darwin|linux|windows)\/(arm64|amd64)$/.test(value.platform)) throw new Error("Supported targets: darwin/linux/windows with arm64 or amd64");
  if (value.cross && (value.release || value.packageOnly || value.checkOnly)) throw new Error("Cross compilation is compile-only, not a release/package/check operation");
  if (!value.cross && value.platform !== nativePlatform) throw new Error(`Native validation requires ${value.platform}; this runner is ${nativePlatform}. Use --cross-compile-only for compilation without a zip.`);
  if (value.platform.startsWith("darwin/") && process.platform !== "darwin") throw new Error("A complete signed macOS helper requires a macOS runner");
  if (value.signIdentity !== "-" && !value.platform.startsWith("darwin/")) throw new Error("--sign-identity is only for macOS");
  return value;
}

// 只传递工具需要的非凭据路径/区域设置，不读取密码、token或签名密码变量。
function environment(extra = {}) {
  const env = {};
  for (const key of ["PATH", "Path", "HOME", "USERPROFILE", "SystemRoot", "SYSTEMROOT", "WINDIR", "TEMP", "TMP", "TMPDIR", "APPDATA", "LOCALAPPDATA", "LANG", "LC_ALL"]) {
    if (process.env[key] !== undefined) env[key] = process.env[key];
  }
  return {
    ...env, GOTOOLCHAIN: TOOLCHAIN, GOWORK: "off", GOENV: "off", GOFLAGS: "-mod=readonly",
    GOPROXY: "https://proxy.golang.org,direct", GOSUMDB: "sum.golang.org", GOAUTH: "off",
    CGO_ENABLED: "0", MYGO_INSPECTOR: "0", ...extra,
  };
}

function run(program, args, settings = {}) {
  const result = spawnSync(program, args, {
    cwd: settings.cwd || ROOT, env: environment(), timeout: 600_000, maxBuffer: 8 * 1024 * 1024,
    stdio: settings.capture ? "pipe" : "inherit", encoding: settings.capture ? "utf8" : undefined,
    ...settings,
  });
  if (result.error) throw new Error(`${program} failed: ${result.error.message}`);
  if (result.status !== 0) throw new Error(`${program} failed with exit ${result.status}${settings.capture ? `: ${result.stderr || ""}` : ""}`);
  return result.stdout;
}

async function json(file) { return JSON.parse(await fs.readFile(file, "utf8")); }
async function regular(file, description) {
  let info;
  try { info = await fs.lstat(file); } catch (error) {
    if (error.code === "ENOENT") throw new Error(`Missing ${description}: ${file}`);
    throw error;
  }
  if (!info.isFile()) throw new Error(`${description} must be a regular, non-symlink file: ${file}`);
}
function inside(root, file) {
  const rel = path.relative(root, file);
  return rel === "" || (!rel.startsWith(`..${path.sep}`) && rel !== ".." && !path.isAbsolute(rel));
}

// MyGo 可能生成 framework 链接；仅在最后签名前展开内部链接，拒绝越界与环。
async function materialize(source, target, boundary = source, ancestors = new Set()) {
  const real = await fs.realpath(source);
  if (!inside(await fs.realpath(boundary), real)) throw new Error(`Resource symlink escapes build payload: ${source}`);
  const info = await fs.stat(source);
  if (info.isDirectory()) {
    if (ancestors.has(real)) throw new Error(`Resource symlink cycle: ${source}`);
    const next = new Set(ancestors).add(real);
    await fs.mkdir(target, { recursive: true, mode: 0o755 });
    for (const name of await fs.readdir(source)) await materialize(path.join(source, name), path.join(target, name), boundary, next);
  } else if (info.isFile()) {
    await fs.mkdir(path.dirname(target), { recursive: true, mode: 0o755 });
    await fs.copyFile(source, target);
    await fs.chmod(target, info.mode & 0o111 ? 0o755 : 0o644);
  } else throw new Error(`Non-regular resource: ${source}`);
}

async function copyModule(target) {
  await fs.mkdir(target, { recursive: true });
  const omitted = new Set([".git", ".mygo", "build", "dist", "bin", "node_modules"]);
  for (const name of await fs.readdir(HELPER)) {
    if (!omitted.has(name)) await materialize(path.join(HELPER, name), path.join(target, name), HELPER);
  }
}

async function files(root) {
  const result = [];
  async function walk(dir) {
    for (const name of await fs.readdir(dir)) {
      const file = path.join(dir, name);
      const info = await fs.lstat(file);
      if (info.isSymbolicLink()) throw new Error(`Symlink forbidden in final payload: ${file}`);
      if (info.isDirectory()) await walk(file);
      else if (info.isFile()) result.push(file);
      else throw new Error(`Non-regular final payload: ${file}`);
    }
  }
  await walk(root);
  return result.sort();
}

async function digest(file) {
  const hash = createHash("sha256");
  for await (const chunk of createReadStream(file)) hash.update(chunk);
  return hash.digest("hex");
}
async function snapshot(root) {
  const entries = [];
  for (const file of await files(root)) entries.push([path.relative(root, file), await digest(file)]);
  return JSON.stringify(entries);
}

async function signApp(app, identity) {
  const sign = (file) => run("codesign", ["--force", "--sign", identity, "--preserve-metadata=entitlements,requirements,flags,runtime", identity === "-" ? "--timestamp=none" : "--timestamp", file]);
  const payload = await files(app);
  // 内层代码先签；bundle 根最后签，不用 --deep 隐式补签。
  for (const file of payload) {
    const handle = await fs.open(file);
    const header = Buffer.alloc(4);
    try { await handle.read(header, 0, 4, 0); } finally { await handle.close(); }
    if ([0xfeedfacf, 0xcffaedfe, 0xcafebabe, 0xbebafeca].includes(header.readUInt32BE())) sign(file);
  }
  const bundles = new Set();
  for (const file of payload) {
    for (let parent = path.dirname(file); inside(app, parent) && parent !== app; parent = path.dirname(parent)) {
      if (/\.(app|framework|xpc|bundle)$/.test(parent)) bundles.add(parent);
    }
  }
  for (const bundle of [...bundles].sort((a, b) => b.split(path.sep).length - a.split(path.sep).length)) sign(bundle);
  sign(app);
  verifyApp(app);
}

function verifyApp(app) {
  run("codesign", ["--verify", "--deep", "--strict", "--verbose=2", app]);
  const info = JSON.parse(run("plutil", ["-convert", "json", "-o", "-", path.join(app, "Contents/Info.plist")], { capture: true }));
  if (info.CFBundleIdentifier !== IDENTITY || info.CFBundleExecutable !== "browser-session") throw new Error("Helper app identity/executable mismatch");
}

function archive(root, opts, module, output, unpack) {
  const args = ["run", path.join(ROOT, "scripts/plugin-archive.go"), "-root", root, "-platform", opts.platform, "-module", module];
  if (output) args.push("-output", output, "-unpack", unpack);
  run("go", args);
}

function probe(exe) {
  for (const [code, input] of [
    ["invalidRequest", '{"operation":"signIn","language":"en"}\n'],
    ["unsupportedProtocol", '{"protocol":0,"operation":"signIn","language":"en"}\n'],
  ]) {
    const result = spawnSync(exe, [], { cwd: path.dirname(exe), env: environment(), input, timeout: 10_000, maxBuffer: 65_536 });
    if (result.error || result.status !== 1) throw new Error(`Bad-request probe failed: ${code}, exit=${result.status}, error=${result.error?.code || "none"}`);
    if (result.stderr.length > 4096) throw new Error("Bad-request probe stderr exceeds 4096 bytes");
    run("go", ["run", path.join(ROOT, "scripts/plugin-archive.go"), "-probe-code", code], { input: result.stdout, capture: true });
    console.log(`native bad-request probe: ${code}, error result + exit 1`);
  }
}

async function preflight(opts) {
  const manifest = await json(path.join(ROOT, "plugin.json"));
  const config = await json(path.join(HELPER, "mygo.json"));
  const mod = await fs.readFile(path.join(HELPER, "go.mod"), "utf8");
  const module = /^module\s+(\S+)$/m.exec(mod)?.[1];
  if (!module || !module.endsWith("/helper")) throw new Error("Expected independent helper module");
  const goos = opts.platform.split("/")[0];
  if (opts.packageOnly) await regular(path.join(ROOT, "bin", executable[goos]), "packaged production helper");
  else await regular(path.join(HELPER, "cmd/browser-session/main.go"), `production entry ${ENTRY}`);
  if (config.main !== ENTRY) throw new Error(`helper owner must set mygo.json "main": "${ENTRY}"; scripts never build the library root`);
  if (config.name !== "browser-session" || config.slug !== "browser-session" || config.identifier !== IDENTITY) throw new Error("Helper must use its own fixed browser-session app identity");
  if (config.linux?.webview !== false || !Array.isArray(config.linux?.formats) || config.linux.formats.length !== 0) throw new Error("Helper config must disable Linux WebView and standalone installers");
  if (config.updates || config.buildCommand || config.devCommand || config.frontendDist || config.i18n || config.windows?.certificate || config.windows?.signCommand) throw new Error("Helper packaging cannot run frontend/updater/credential signing commands");
  if (manifest.id !== "ytm-go" || manifest.main !== "index.js") throw new Error("Unexpected plugin ID/main");
  if (!/^\d+\.\d+\.\d+$/.test(manifest.version) || config.version !== manifest.version) throw new Error("Plugin and helper must have matching versions");
  if (opts.release && !manifest.permissions?.process?.includes(`bin/${executable[goos]}`)) throw new Error("Release manifest does not authorize its packaged helper path");
  await regular(path.join(ROOT, "index.js"), "plugin JavaScript");
  await regular(path.join(ROOT, "locales/zh-CN.json"), "plugin locale");
  return { manifest, config, module, goos };
}

async function buildModule(work, opts, meta) {
  const source = path.join(work, "helper");
  await copyModule(source);
  const mod = JSON.parse(run("go", ["mod", "edit", "-json"], { cwd: source, capture: true }));
  if (!mod.Require?.some((dep) => dep.Path === "github.com/egoist/mygo" && dep.Version === MYGO)) throw new Error("helper must pin MyGo v0.9.0");
  if (!mod.Require?.some((dep) => dep.Path === "github.com/steipete/sweetcookie" && dep.Version === "v0.1.0")) throw new Error("helper must pin sweetcookie v0.1.0");
  if ((mod.Replace || []).filter((replacement) => replacement.Old.Path === "github.com/steipete/sweetcookie").length !== 1) throw new Error("helper-local sweetcookie replacement is required");
  for (const replacement of mod.Replace || []) {
    if (replacement.Old.Path !== "github.com/steipete/sweetcookie" || replacement.New.Version || !inside(source, path.resolve(source, replacement.New.Path))) throw new Error("Only helper-local sweetcookie replacement is permitted; MyGo must not be vendored/replaced");
  }
  // Tool-only module metadata may be absent from the library's go.mod/go.sum.
  // Resolve it while compiling the official pinned CLI in this disposable copy.
  const cli = path.join(work, process.platform === "win32" ? "mygo.exe" : "mygo");
  run("go", ["build", "-mod=mod", "-trimpath", "-o", cli, "github.com/egoist/mygo/cmd/mygo"], { cwd: source });
  const resolvedMod = JSON.parse(run("go", ["mod", "edit", "-json"], { cwd: source, capture: true }));
  if (!resolvedMod.Require?.some((dep) => dep.Path === "github.com/steipete/sweetcookie" && dep.Version === "v0.1.0")
    || !resolvedMod.Require?.some((dep) => dep.Path === "github.com/egoist/mygo" && dep.Version === MYGO)
    || JSON.stringify(resolvedMod.Replace || []) !== JSON.stringify(mod.Replace || [])) throw new Error("CLI dependency resolution changed the pinned reading baseline");
  const selected = JSON.parse(run("go", ["list", "-m", "-json", "github.com/egoist/mygo"], { cwd: source, capture: true }));
  if (selected.Version !== MYGO || selected.Replace) throw new Error("Selected MyGo does not match v0.9.0");
  meta.readingBaselineVerified = true;
  console.log("staged baseline verified: MyGo v0.9.0 without replace; sweetcookie v0.1.0 with unchanged helper-local replace");
  const entry = JSON.parse(run("go", ["list", "-json", ENTRY], { cwd: source, capture: true }));
  if (entry.Name !== "main" || entry.ImportPath !== `${meta.module}/cmd/browser-session`) throw new Error("Expected production main package, not a fixture or library");
  const output = path.join(work, "mygo-output");
  run(cli, ["build", "-platform", opts.platform, "-o", output, "-skip-dmg", "-skip-installer", "-skip-notarize", "-skip-build-command", "-sign", "-"], { cwd: source });
  return path.join(output, opts.platform.replace("/", "-"));
}

async function copyRuntime(output, target, goos) {
  await fs.mkdir(target, { recursive: true });
  if (goos === "darwin") {
    await materialize(path.join(output, "browser-session.app"), path.join(target, "browser-session.app"), output);
  } else {
    // 固定 MyGo v0.9.0 写出的完整 installed inventory，不丢 resources/native DLL。
    const names = (await fs.readFile(path.join(output, ".mygo-files"), "utf8")).trim().split(/\r?\n/);
    if (!names.includes(executable[goos]) || new Set(names).size !== names.length) throw new Error("MyGo runtime inventory is missing/duplicated");
    for (const name of names) {
      if (!name || name === "." || name === ".." || /[/\\\0\r\n]/.test(name)) throw new Error("Unsafe MyGo runtime inventory entry");
      await materialize(path.join(output, name), path.join(target, name), output);
    }
  }
}

async function installSourceBin(bin, opts, meta) {
  const target = path.join(ROOT, "bin");
  try {
    const marker = await json(path.join(target, ".build-owner.json"));
    if (marker.owner !== OWNED_BIN) throw new Error("Refusing to replace unowned source bin directory");
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
    try { if ((await fs.readdir(target)).length) throw new Error("Refusing to replace source bin without ownership marker"); }
    catch (readError) { if (readError.code !== "ENOENT") throw readError; }
  }
  const staging = await fs.mkdtemp(path.join(DIST, ".bin-staging-"));
  try {
    await materialize(bin, staging);
    await fs.writeFile(path.join(staging, ".build-owner.json"), JSON.stringify({ owner: OWNED_BIN, platform: opts.platform, version: meta.manifest.version }) + "\n");
    if (meta.goos === "darwin") verifyApp(path.join(staging, "browser-session.app"));
    await fs.rm(target, { recursive: true, force: true });
    await fs.rename(staging, target);
  } finally { await fs.rm(staging, { recursive: true, force: true }); }
}

async function main() {
  const opts = options(process.argv.slice(2));
  if (!opts) return;
  const meta = await preflight(opts);
  if (opts.checkOnly) { console.log(`entry/config preflight passed: ${opts.platform} ${ENTRY}`); return; }
  await fs.mkdir(DIST, { recursive: true });
  const work = await fs.mkdtemp(path.join(DIST, ".packaging-"));
  try {
    const root = path.join(work, "plugin");
    const bin = path.join(root, "bin");
    await fs.mkdir(root, { recursive: true });
    for (const name of ["plugin.json", "index.js", "locales"]) await materialize(path.join(ROOT, name), path.join(root, name));
    if (opts.packageOnly) {
      const marker = await json(path.join(ROOT, "bin/.build-owner.json"));
      if (marker.owner !== OWNED_BIN || marker.platform !== opts.platform || marker.version !== meta.manifest.version) throw new Error("Packaged helper provenance marker mismatch; rebuild the helper for this plugin version");
      await fs.mkdir(bin);
      for (const name of await fs.readdir(path.join(ROOT, "bin"))) if (name !== ".build-owner.json") await materialize(path.join(ROOT, "bin", name), path.join(bin, name), path.join(ROOT, "bin"));
    } else {
      await copyRuntime(await buildModule(work, opts, meta), bin, meta.goos);
    }
    const mygo = JSON.parse(run("go", ["mod", "download", "-json", `github.com/egoist/mygo@${MYGO}`], { cwd: work, capture: true }));
    await materialize(path.join(mygo.Dir, "LICENSE"), path.join(root, "licenses/mygo.txt"), mygo.Dir);
    await materialize(path.join(HELPER, "third_party/sweetcookie/LICENSE"), path.join(root, "licenses/sweetcookie.txt"), HELPER);
    const app = path.join(bin, "browser-session.app");
    if (meta.goos === "darwin") await signApp(app, opts.signIdentity);
    archive(root, opts, meta.module);
    const signed = await snapshot(bin);
    if (opts.cross) {
      const cross = path.join(DIST, "cross", opts.platform.replace("/", "-"));
      await fs.mkdir(path.dirname(cross), { recursive: true });
      await fs.rm(cross, { recursive: true, force: true });
      await fs.rename(root, cross);
      console.log(`CROSS-COMPILE ONLY: ${cross}; no plugin zip or runtime/browser support claim`);
      return;
    }
    probe(path.join(bin, executable[meta.goos]));
    const zipped = path.join(work, `plugin-${opts.platform.replace("/", "-")}.zip`);
    const unpack = path.join(work, "unpacked");
    archive(root, opts, meta.module, zipped, unpack);
    if (meta.goos === "darwin") verifyApp(path.join(unpack, "bin/browser-session.app"));
    probe(path.join(unpack, "bin", executable[meta.goos]));
    if (await snapshot(bin) !== signed || await snapshot(path.join(unpack, "bin")) !== signed) throw new Error("Final signed/runtime payload changed during probe/archive transport");
    if (!opts.packageOnly) await installSourceBin(bin, opts, meta);
    const mode = opts.release ? "release" : "development";
    const destination = path.join(DIST, mode);
    await fs.mkdir(destination, { recursive: true });
    const asset = path.join(destination, path.basename(zipped));
    const evidence = {
      mode, pluginId: meta.manifest.id, pluginVersion: meta.manifest.version, helperVersion: meta.config.version,
      platform: opts.platform, toolchain: TOOLCHAIN, mygo: MYGO, entry: ENTRY,
      ...(meta.readingBaselineVerified ? { sweetcookie: "v0.1.0", helperLocalSweetcookieReplaceVerified: true } : {}),
      appIdentity: IDENTITY, signature: meta.goos === "darwin" ? opts.signIdentity === "-" ? "verified-adhoc" : "verified-configured-identity" : "not-applicable",
      notarized: false, nativeBadRequestProbes: ["invalidRequest", "unsupportedProtocol"],
      archiveRoundTripVerified: true, realBrowserCookieReadingVerified: false,
      sha256: await digest(zipped),
    };
    await fs.rename(zipped, asset);
    await fs.writeFile(`${asset}.evidence.json`, JSON.stringify(evidence, null, 2) + "\n");
    console.log(`${mode.toUpperCase()} PACKAGE: ${asset}`);
    if (!opts.release) console.log("Development package only; use --release for the integrated release artifact.");
    if (meta.goos === "darwin" && opts.signIdentity === "-") console.log("Ad hoc signature verified; NOT Developer ID signed or notarized.");
  } finally { await fs.rm(work, { recursive: true, force: true }); }
}

main().catch((error) => { console.error(`build/package rejected: ${error.message}`); process.exitCode = 1; });
