# YouTube Music for MyGo Music

Plays YouTube Music in [MyGo Music](https://github.com/egoist/mygo-music). It isn't affiliated with or endorsed by YouTube or Google, uses YouTube's private API, and may stop working at any time.

## Install

Requires unmodified [MyGo Music](https://github.com/egoist/mygo-music) **0.1.8 or later**. The plugin includes its own browser-session helper; no custom host build or new host API is required.

Install [ffmpeg](https://ffmpeg.org), and [yt-dlp](https://github.com/yt-dlp/yt-dlp) as a playback fallback. On macOS:

```bash
brew install ffmpeg yt-dlp
```

yt-dlp needs a JavaScript runtime (Deno, Node or Bun) to solve YouTube's challenges; Homebrew includes Deno. Keep yt-dlp up to date, as YouTube changes often.

Install this fork with [mygo-music://install-plugin?repo=chinnsenn/mygo-music-youtube-music](mygo-music://install-plugin?repo=chinnsenn/mygo-music-youtube-music), or paste [the repository URL](https://github.com/chinnsenn/mygo-music-youtube-music) in Settings > Plugins.

Use a **complete** release asset named `plugin-<platform>-<arch>.zip`, such as `plugin-darwin-arm64.zip`. Its root contains `plugin.json`, `index.js`, `locales` and `bin` with the helper and all its runtime resources. MyGo may fall back to downloading repository source when a matching release asset is absent; source without a built helper is not an installable login product. Missing helpers report an incomplete installation, never fall back to an embedded browser or an unrelated executable.

In Settings > Plugins, allow YouTube Music to start programs. This permission covers the existing ffmpeg/yt-dlp paths and the three fixed helper paths:

```text
bin/browser-session.app/Contents/MacOS/browser-session
bin/browser-session
bin/browser-session.exe
```

Program permission grants user-level machine capabilities, not a website-level Cookie sandbox. Cookie restrictions are enforced by the YouTube-specific helper. Updates adding program paths use the host's existing permission confirmation; OS/Keychain authorization remains the user's choice.

### Installing from source

Build before importing the source directory into MyGo. The scripts use Go `1.27.4`, the helper's independent MyGo `v0.9.0` module and its `./cmd/browser-session` entry; no host build is involved:

```bash
# On a native macOS arm64 machine
bash scripts/build-helper.sh --platform darwin/arm64

# On a native Linux amd64 machine
bash scripts/build-helper.sh --platform linux/amd64
```

On Windows amd64, use `powershell -NoProfile -File scripts/build-helper.ps1 --platform windows/amd64`. The scripts prepare `bin` for source installation and create a verified development zip under `dist/development`. Integrated release builds use `--release` and write to `dist/release`. Cross-compile-only outputs are not runtime-verified plugin packages. macOS's default ad hoc signature is verifiable but is **not Developer ID signing or notarization**; system execution restrictions may still apply.

## Signing in

1. Click **Sign In**. Select the installed browser and exact Profile in the plugin's helper window. An existing authorized source is preselected when it can still be found; selecting a Profile alone never reads credentials or changes the active session.
2. Click **Import and remember** to import that Profile and authorize one automatic read from the same source on the first authenticated request in each later plugin session. The window states this permission explicitly; its cached email is not the YouTube Music identity. Finish any browser/Passkey sign-in yourself before importing.
3. Browser opening is enabled only when the helper can reliably target the selected Profile. Otherwise open that browser/Profile yourself; no default-browser fallback is used. Automatic reading never opens a browser or the selection window, but OS/Keychain permission may still appear.
4. The plugin validates the candidate account before atomically replacing its Cookie/source/account-handle record. Cancellation, source/read failure, invalid results and account/network failures preserve the previous record. A changed or missing account handle requires a new explicit manual import, not a silent account switch; a handle is not claimed to be permanent. Manual import may succeed without a handle, but its next automatic attempt requires manual identity confirmation.

Cancel or close the **helper window** to cancel the request. The host does not notify the plugin when its sign-in prompt is closed: closing that prompt alone does not cancel the helper. The helper has a 240-second total deadline; the plugin's 270-second deadline also covers account validation. Normal plugin disable/App exit uses the host's existing direct-child cleanup; this is not a claim of recursive process-tree or crash cleanup.

The helper reads only the selected or explicitly remembered source and the fixed YouTube Music URL/name whitelist. Account, Home and library requests share the first automatic task instead of reading credentials per request. Missing or ambiguous remembered sources fail without trying another Profile. Failed automatic attempts are remembered for that plugin session, with no loop or old-Cookie fallback. It never logs cookies or passes them on the command line. OS/Keychain/file permissions remain yours to approve; unavailable tools, inaccessible stores and unsupported encryption are reported. It does not close browsers, erase browser cookies, install browsers or change account/security settings.

### Security and limitations

The imported Cookie header is equivalent to a login credential. **`host.storage` persists the entire `authSession` record as unencrypted JSON** in the plugin's data on this machine: Cookie, browser/opaque Profile ID and verified account handle. It is used for YouTube Music requests, the existing YouTube history endpoint and the existing yt-dlp playback path. The legacy `cookie` key is migrated once on first authentication or manual sign-in, without granting automatic reading: the new record is saved successfully before the old key is removed. Storage failures are reported, not silently ignored.

The host updates its in-memory storage before its disk write. If replacing `authSession` fails, the plugin compensates through the same storage interface by restoring the previous record (or removing a newly created record). Both save and compensation failures report `storage`. A successful save uses one complete-record write; this is not an absolute multi-key transaction or a guarantee that compensation succeeds when storage itself is unavailable.

Cookies remain a rotating snapshot, not permanent credentials. A normal 401 is reported without deleting the saved record or starting a second refresh; explicitly re-import the intended Profile if needed. Missing sources, a browser already signed out, denied permissions or incompatible responses are not repaired by remembering a Profile. **Sign Out** deletes both new and residual legacy records, revokes automatic reading and invalidates pending results, so the next session cannot automatically sign back in. It does not sign out the browser/Google account. There is no scanning of other accounts, periodic renewal or OAuth fallback.

Discovery targets Chrome, Chromium, Edge, Brave, Arc, Vivaldi, Opera, Firefox and Safari where their actual platform/storage layout is supported. On macOS, the installed Chrome bundle's selected-Profile launch is enabled after a Chrome 157 temporary Profile2 launch proof; other browser/OS launch actions remain disabled unless independently verified. That launch proof is not a real-account Cookie-reading test.

**Modern Safari named Profiles are not supported**: only explicitly supported legacy single-source Safari storage is considered, not named-Profile discovery. **Windows WAL-backed Cookie stores are explicitly refused** by the read-only adapter; Windows/Linux browser decryption has not been verified on real accounts. Windows app-bound encryption, unavailable Linux keyring/secret-tool/KWallet and OS file/Keychain protections can prevent import. Native builds and cross-compilation do not prove browser reading or successful account login. Current verification and remaining limits are recorded in `docs/helper-evidence.md` and `docs/release-evidence.md`.

## What works

- Signed out: playing, Home, charts, new releases, search, albums, artists, playlists and timed lyrics.
- Search keeps the existing songs/albums/artists/playlists API for older hosts. Hosts with All and Videos search support can also use ordered mixed YouTube Music results and playable video results; no new permissions or login flow are required.
- Signed in: your library, playlists, liked songs, recently played, liking songs, a personal Home, listening history and radio.
- Not available: editing playlists, saving albums, following artists, podcasts and comments.

## How it plays

Tracks are fetched the way YouTube's Vision Pro app fetches them, then ffmpeg converts them to MP3 on the fly. If that fails, yt-dlp is used instead; it can take up to 15 seconds to start, and needs you signed in from a VPN or server network. The audio is lossy.

## Lyrics

From [Better Lyrics](https://github.com/better-lyrics/better-lyrics) when available, otherwise from YouTube Music.
