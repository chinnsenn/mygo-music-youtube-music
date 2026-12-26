# YTM Go

YTM Go plays YouTube Music in [MyGo Music](https://github.com/egoist/mygo-music) and [Versebay](https://github.com/chinnsenn/mygo-music). It is chinnsenn's fork of [egoist's original YouTube Music plugin](https://github.com/egoist/mygo-music-youtube-music). It uses YouTube's private API and may stop working at any time. YTM Go is independent of YouTube and Google.

## What's different in this fork

- Choose a browser profile in the native [sign-in window](#signing-in) and click **Import and remember**. Each time the plugin starts, it checks that profile once on the first request that needs your account. If the account changes, you must import it again.
- On compatible players such as Versebay, **All** shows mixed results in the order YouTube Music returns them. **Videos** lets you play the audio from video results. These tabs need no extra permissions or sign-in steps. Other players can still search for songs, albums, artists and playlists.

**The local login session is stored unencrypted.** Read [Security and limitations](#security-and-limitations) before importing a profile.

## Install

YTM Go works with upstream MyGo Music **0.1.8 or later** and compatible forks such as Versebay. The plugin includes its own browser-session helper and uses existing host APIs.

Install YTM Go (`ytm-go`) as a fresh plugin. If you already installed `youtube-music` from this fork, leave that repo-linked installation on its current version and install YTM Go separately. Both plugins can coexist. Grant program permission for YTM Go and sign in again to use account features. Saved cookies, browser profile authorizations and other private plugin data stay with the old installation.

Install [ffmpeg](https://ffmpeg.org), and [yt-dlp](https://github.com/yt-dlp/yt-dlp) as a playback fallback. On macOS:

```bash
brew install ffmpeg yt-dlp
```

yt-dlp needs a JavaScript runtime (Deno, Node or Bun) to solve YouTube's challenges; Homebrew includes Deno. Keep yt-dlp up to date, as YouTube changes often.

A public YTM Go release is pending. To install this version now, [build it from source](#installing-from-source) or use a ZIP from a successful [GitHub Actions build](https://github.com/chinnsenn/mygo-music-youtube-music/actions) of the YTM Go revision. Open **Plugins › + › From a Zip…** and select `plugin-<platform>-<arch>.zip` for your system. For example, use `plugin-darwin-arm64.zip` on an Apple Silicon Mac. The ZIP includes the manifest, JavaScript, locales, and the browser-session helper with its resources in `bin`.

Once a matching ZIP appears in [GitHub Releases](https://github.com/chinnsenn/mygo-music-youtube-music/releases), you can [install YTM Go in MyGo Music](mygo-music://install-plugin?repo=chinnsenn/mygo-music-youtube-music) or [install it in Versebay](versebay://install-plugin?repo=chinnsenn/mygo-music-youtube-music). You can also paste the [fork's repository URL](https://github.com/chinnsenn/mygo-music-youtube-music) in **Plugins › + › From GitHub…**. If the player falls back to a source download, build the helper before importing the source folder. Sign-in requires the complete package.

In **Plugins**, grant YTM Go permission to start programs. This permission covers the existing ffmpeg/yt-dlp paths and these three fixed helper paths.

```text
bin/browser-session.app/Contents/MacOS/browser-session
bin/browser-session
bin/browser-session.exe
```

Program permission grants user-level machine capabilities, not a website-level Cookie sandbox. Cookie restrictions are enforced by the YouTube-specific helper. Updates adding program paths use the host's existing permission confirmation; OS/Keychain authorization remains the user's choice.

### Installing from source

Build on a machine with the same operating system and architecture as the intended installation. The scripts use Node.js, Go `1.27.4` and the helper's own MyGo `v0.9.0` module. On Linux, the helper window needs GTK 3 at runtime. On macOS, the scripts use `codesign` and `plutil` from the system.

```bash
# On a native macOS arm64 machine
bash scripts/build-helper.sh --platform darwin/arm64

# On a native Linux amd64 machine
bash scripts/build-helper.sh --platform linux/amd64
```

On Windows amd64, use `powershell -NoProfile -File scripts/build-helper.ps1 --platform windows/amd64`. The scripts accept `amd64` and `arm64` on macOS, Windows and Linux. They prepare `bin` for **Plugins › + › From a Folder…** and create `dist/development/plugin-<platform>-<arch>.zip` for ZIP installation.

Add `--release` to build `dist/release/plugin-<platform>-<arch>.zip` and its `.zip.evidence.json` file. The GitHub Actions workflow uses this command on native runners for all six platform and architecture combinations and uploads the ZIP and evidence as one Actions artifact for each target. Extract the Actions artifact and select the inner plugin ZIP in your player. Cross-compilation produces only a compile-checked payload under `dist/cross`. macOS packages use ad hoc signing, so macOS may still restrict execution. The build does not use Developer ID or notarization.

## Signing in

1. Click **Sign In**. Select the installed browser and exact Profile in the plugin's helper window. An existing authorized source is preselected when it can still be found; selecting a Profile alone never reads credentials or changes the active session.
2. Click **Import and remember** to import that Profile and authorize one automatic read from the same source on the first authenticated request in each later plugin session. The window states this permission explicitly; its cached email is not the YouTube Music identity. Finish any browser/Passkey sign-in yourself before importing.
3. Browser opening is enabled only when the helper can reliably target the selected Profile. Otherwise open that browser/Profile yourself; no default-browser fallback is used. Automatic reading never opens a browser or the selection window, but OS/Keychain permission may still appear.
4. The plugin validates the candidate account before atomically replacing its Cookie/source/account-handle record. Cancellation, source/read failure, invalid results and account/network failures preserve the previous record. A changed or missing account handle requires a new explicit manual import, not a silent account switch; a handle is not claimed to be permanent. Manual import may succeed without a handle, but its next automatic attempt requires manual identity confirmation.

Cancel or close the **helper window** to cancel the request. The host does not notify the plugin when its sign-in prompt is closed: closing that prompt alone does not cancel the helper. The helper has a 240-second total deadline; the plugin's 270-second deadline also covers account validation. Normal plugin disable/App exit uses the host's existing direct-child cleanup; this is not a claim of recursive process-tree or crash cleanup.

The helper reads only the selected or explicitly remembered source and the fixed YouTube Music URL/name whitelist. Account, Home and library requests share the first automatic task instead of reading credentials per request. Missing or ambiguous remembered sources fail without trying another Profile. Failed automatic attempts are remembered for that plugin session, with no loop or old-Cookie fallback. It never logs cookies or passes them on the command line. OS/Keychain/file permissions remain yours to approve; unavailable tools, inaccessible stores and unsupported encryption are reported. It does not close browsers, erase browser cookies, install browsers or change account/security settings.

### Troubleshooting sign-in

YTM Go 0.1.7 shows a code at the start of the message when account validation fails after a manual or remembered import.

- `YTM_AUTH` means YouTube Music rejected the session with HTTP 401.
- `YTM_HTTP` means the account service returned another HTTP error, such as 403, 429 or 500.
- `YTM_NETWORK` means the account request failed without an HTTP response.
- `YTM_JSON` means the account response could not be read as JSON.
- `YTM_HEADER` means the response did not identify an active account.
- `YTM_NAME` means the account name was missing or blank.
- `YTM_FORMAT` means the account response had an unexpected structure.

If you report a failure, you can share the plugin version and the bracketed code with its HTTP status when present, for example `[YTM_AUTH · HTTP 401]`. Keep cookies, account details, browser profile details and request or response data private.

### Security and limitations

The imported Cookie header is equivalent to a login credential. **`host.storage` persists the entire `authSession` record as unencrypted JSON** in the plugin's data on this machine: Cookie, browser/opaque Profile ID and verified account handle. It is used for YouTube Music requests, the existing YouTube history endpoint and the existing yt-dlp playback path. If a legacy `cookie` key exists within the same plugin's storage, the plugin migrates that key on first authentication or manual sign-in without granting automatic reading. It removes the old key after it saves the new record. Storage failures are reported, not silently ignored.

The host updates its in-memory storage before its disk write. If replacing `authSession` fails, the plugin compensates through the same storage interface by restoring the previous record (or removing a newly created record). Both save and compensation failures report `storage`. A successful save uses one complete-record write; this is not an absolute multi-key transaction or a guarantee that compensation succeeds when storage itself is unavailable.

Cookies remain a rotating snapshot, not permanent credentials. A normal 401 is reported without deleting the saved record or starting a second refresh; explicitly re-import the intended Profile if needed. Missing sources, a browser already signed out, denied permissions or incompatible responses are not repaired by remembering a Profile. **Sign Out** deletes both new and residual legacy records, revokes automatic reading and invalidates pending results, so the next session cannot automatically sign back in. It does not sign out the browser/Google account. There is no scanning of other accounts, periodic renewal or OAuth fallback.

Discovery targets Chrome, Chromium, Edge, Brave, Arc, Vivaldi, Opera, Firefox and Safari where their actual platform/storage layout is supported. On macOS, the installed Chrome bundle's selected-Profile launch is enabled after a Chrome 157 temporary Profile2 launch proof; other browser/OS launch actions remain disabled unless independently verified. That launch proof is not a real-account Cookie-reading test.

**Modern Safari named Profiles are not supported**: only explicitly supported legacy single-source Safari storage is considered, not named-Profile discovery. **Windows WAL-backed Cookie stores are explicitly refused** by the read-only adapter; Windows/Linux browser decryption has not been verified on real accounts. Windows app-bound encryption, unavailable Linux keyring/secret-tool/KWallet and OS file/Keychain protections can prevent import. Native builds and cross-compilation do not prove browser reading or successful account login. Current verification and remaining limits are recorded in `docs/helper-evidence.md` and `docs/release-evidence.md`.

## What works

- Signed out: playing, Home, charts, new releases, search, albums, artists, playlists and timed lyrics.
- Signed in: your library, playlists, liked songs, recently played, liking songs, a personal Home, listening history and radio.
- Not available: editing playlists, saving albums, following artists, podcasts and comments.

## How it plays

Tracks are fetched the way YouTube's Vision Pro app fetches them, then ffmpeg converts them to MP3 on the fly. If that fails, yt-dlp is used instead; it can take up to 15 seconds to start, and needs you signed in from a VPN or server network. The audio is lossy.

## Lyrics

From [Better Lyrics](https://github.com/better-lyrics/better-lyrics) when available, otherwise from YouTube Music.
