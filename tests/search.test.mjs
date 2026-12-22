import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import vm from "node:vm";
import { plain, response } from "./support/harness.mjs";

const source = await readFile(new URL("../index.js", import.meta.url), "utf8");
const translations = JSON.parse(await readFile(new URL("../locales/zh-CN.json", import.meta.url), "utf8"));
const text = (value) => ({ runs: [{ text: value }] });
const browse = (id, type) => ({ browseEndpoint: { browseId: id, browseEndpointContextSupportedConfigs: { browseEndpointContextMusicConfig: { pageType: `MUSIC_PAGE_TYPE_${type}` } } } });
const watch = (id, type = "ATV") => ({ watchEndpoint: { videoId: id, watchEndpointMusicSupportedConfigs: { watchEndpointMusicConfig: { musicVideoType: `MUSIC_VIDEO_TYPE_${type}` } } } });
const artist = (id, name) => ({ text: name, navigationEndpoint: browse(id, "ARTIST") });
const continuation = (token) => ({ continuationItemRenderer: { continuationEndpoint: { continuationCommand: { token } } } });
const oldContinuation = (token) => token ? [{ nextContinuationData: { continuation: token } }] : undefined;
function row(id, name, { type = "ATV", label = "Song", credits = [artist("artist", "Singer")], overlay = false } = {}) {
  return { musicResponsiveListItemRenderer: {
    flexColumns: [
      { musicResponsiveListItemFlexColumnRenderer: { text: { runs: [{ text: name, ...(overlay ? {} : { navigationEndpoint: watch(id, type) }) }] } } },
      { musicResponsiveListItemFlexColumnRenderer: { text: { runs: [{ text: label }, { text: " • " }, ...credits] } } },
    ],
    fixedColumns: [{ musicResponsiveListItemFixedColumnRenderer: { text: text("4:31") } }],
    ...(overlay ? { overlay: { musicItemThumbnailOverlayRenderer: { content: { musicPlayButtonRenderer: { playNavigationEndpoint: watch(id, type) } } } } } : { playlistItemData: { videoId: id } }),
  } };
}
const itemSection = (...contents) => ({ itemSectionRenderer: { contents } });
const shelf = (title, contents, token) => ({ musicShelfRenderer: { title: text(title), contents, continuations: oldContinuation(token) } });
const first = (contents, token, hidden = []) => ({ contents: { tabbedSearchResultsRenderer: { tabs: [
  { tabRenderer: { selected: false, content: { sectionListRenderer: { contents: hidden } } } },
  { tabRenderer: { selected: true, content: { sectionListRenderer: { contents: token ? [...contents, continuation(token)] : contents } } } },
] } } });
const next = (contents, token) => ({ onResponseReceivedActions: [{ appendContinuationItemsAction: { continuationItems: token ? [...contents, continuation(token)] : contents } }] });
const entries = (page) => page.sections.flatMap((section) => Object.entries(section).filter(([key]) => key !== "title").flatMap(([kind, items]) => items.map((item) => ({ kind, ...item }))));
function card(id, name, kind, { children = [], play = false } = {}) {
  return { musicCardShelfRenderer: {
    title: { runs: [{ text: name, navigationEndpoint: browse(id, kind) }] },
    onTap: play ? watch("collection-play-id") : browse(id, kind),
    subtitle: text(kind === "ARTIST" ? "音乐人" : "Album"),
    contents: children,
  } };
}
async function setup(handler, language = "en") {
  const requests = [];
  const storage = new Map();
  let now = 1_700_000_000_000;
  class FixtureDate extends Date { static now() { return now; } }
  const context = vm.createContext({
    host: {
      t: (value) => language === "zh-CN" ? translations[value] || value : value,
      language: () => language,
      storage: { get: (key) => storage.get(key), set: (key, value) => storage.set(key, value), remove: (key) => storage.delete(key) },
      spawn: () => { throw new Error("Search must not start a helper or playback process"); },
    },
    fetch: async (url, init) => {
      const endpoint = new URL(url).pathname.replace("/youtubei/v1/", "");
      const body = JSON.parse(init.body);
      requests.push({ endpoint, body });
      if (endpoint === "music/get_queue") return response({ contents: body.videoIds.map((videoId) => ({ playlistPanelVideoRenderer: { videoId, lengthText: text("4:31") } })) });
      assert.equal(endpoint, "search", "Search must not call account, browse, stream or library APIs");
      return response(await handler(body, requests));
    },
    console, URL, TextEncoder, Date: FixtureDate, setTimeout, clearTimeout,
  });
  const module = new vm.SourceTextModule(source, { context });
  await module.link(() => { throw new Error("Unexpected plugin import"); });
  await module.evaluate();
  return { plugin: module.namespace, requests, advance: (ms) => { now += ms; } };
}

test("All preserves top artist before child tracks, full titles and inherited Chinese artist credits", async () => {
  const h = await setup(() => first([
    card("jay", "周杰倫", "ARTIST", { play: true, children: [row("simple-love", "簡單愛", { label: "歌曲", credits: [{ text: "4:31" }, { text: " • " }, { text: "播放次数：1亿" }] })] }),
    itemSection(row("second", "相同歌名", { label: "歌曲" })),
    itemSection(row("third", "相同歌名", { label: "歌曲" })),
    itemSection(row("second", "Duplicate playable ID", { type: "OMV", label: "视频" })),
    itemSection(row("video", "现场 / 完整标题", { type: "UGC", label: "视频", overlay: true })),
  ], undefined, [shelf("Hidden tab", [row("hidden", "Hidden")])]), "zh-CN");
  const page = plain(await h.plugin.searchAll({ query: "周杰伦", offset: 0 }));
  assert.deepEqual(entries(page).map(({ kind, id, name }) => ({ kind, id, name })), [
    { kind: "artists", id: "jay", name: "周杰倫" },
    { kind: "tracks", id: "simple-love", name: "簡單愛" },
    { kind: "tracks", id: "second", name: "相同歌名" },
    { kind: "tracks", id: "third", name: "相同歌名" },
    { kind: "tracks", id: "video", name: "现场 / 完整标题" },
  ]);
  assert.deepEqual(page.sections.map((section) => section.title), ["最佳结果", "歌曲", "视频"]);
  assert.deepEqual(page.sections[1].tracks[0].artists, [{ id: "jay", name: "周杰倫" }]);
  assert.equal(page.sections[2].tracks[0].url, "https://music.youtube.com/watch?v=video");
  assert.equal(page.more, false);
  assert.deepEqual(h.requests[0].body, { context: h.requests[0].body.context, query: "周杰伦" });
  assert.equal("params" in h.requests[0].body, false);
});

test("untitled one-row item sections coalesce but Songs and Videos remain separate in web order", async () => {
  const h = await setup(() => first([
    ...Array.from({ length: 27 }, (_, n) => itemSection(row(`song-${n}`, `Title ${n}`, { label: "歌曲" }))),
    itemSection(row("video", "视频标题", { label: "视频", type: "OMV" })),
    itemSection(row("song-last", "最后歌曲", { label: "歌曲" })),
  ]), "zh-CN");
  const page = plain(await h.plugin.searchAll({ query: "27 rows" }));
  assert.deepEqual(page.sections.map((section) => [section.title, section.tracks.length]), [["歌曲", 27], ["视频", 1], ["歌曲", 1]]);
  assert.deepEqual(page.sections[0].tracks.map((track) => track.id), Array.from({ length: 27 }, (_, n) => `song-${n}`));
});

test("top collections with play targets stay collections; playable top cards use onTap", async () => {
  const album = card("album", "完整 专辑", "ALBUM", { play: true });
  album.musicCardShelfRenderer.subtitle = { runs: [{ text: "Album" }, { text: " • " }, artist("singer", "歌手") ] };
  const h = await setup(() => first([
    album,
    card("VLplaylist", "Playlist", "PLAYLIST", { play: true }),
    { musicCardShelfRenderer: { title: { runs: [{ text: "完整" }, { text: "歌名" }] }, onTap: watch("top-track"), subtitle: { runs: [{ text: "Song" }, { text: " • " }, artist("singer", "歌手"), { text: " • " }, { text: "4:31" }] } } },
    { musicCarouselShelfRenderer: { header: { musicCarouselShelfBasicHeaderRenderer: { title: text("Carousel") } }, contents: [{ musicTwoRowItemRenderer: { title: text("Album card"), navigationEndpoint: browse("carousel-album", "ALBUM"), subtitle: { runs: [artist("singer", "歌手")] } } }] } },
    { gridRenderer: { header: { gridHeaderRenderer: { title: text("Grid") } }, items: [{ musicTwoRowItemRenderer: { title: text("Grid artist"), navigationEndpoint: browse("grid-artist", "ARTIST") } }, row("grid-track", "Grid track")] } },
  ]));
  const page = plain(await h.plugin.searchAll({ query: "collections" }));
  assert.deepEqual(entries(page).map(({ kind, id }) => [kind, id]), [["albums", "album"], ["playlists", "playlist"], ["tracks", "top-track"], ["albums", "carousel-album"], ["artists", "grid-artist"], ["tracks", "grid-track"]]);
  assert.equal(entries(page)[2].name, "完整歌名");
  assert.deepEqual(entries(page)[0].artists, [{ id: "singer", name: "歌手" }]);
  assert.equal(entries(page).some(({ id }) => id === "collection-play-id"), false);
});

test("All ignores shelf-specific continuation while filtered search uses its shelf continuation", async () => {
  const h = await setup((body) => body.continuation ? next([row("next", "Next")]) : first([shelf("Songs", [row("song", "Song")], "shelf-only")]));
  assert.equal((await h.plugin.searchAll({ query: "query" })).more, false);
  const tracks = await h.plugin.search({ query: "query", kind: "tracks", offset: 0 });
  assert.equal(tracks.more, true);
  assert.equal((await h.plugin.search({ query: "query", kind: "tracks", offset: 1 })).tracks[0].id, "next");
  assert.equal(h.requests[h.requests.length - 1].body.continuation, "shelf-only");
});

test("mixed offsets count individual results; duplicate and empty pages advance to new items", async () => {
  const h = await setup((body) => {
    if (!body.continuation) return first([card("artist", "Artist", "ARTIST"), shelf("Songs", [row("a", "Same title"), row("b", "Same title")], "wrong-shelf")], "general-1");
    if (body.continuation === "general-1") return next([itemSection(row("a", "Duplicate from a video shelf", { type: "UGC" }))], "empty");
    if (body.continuation === "empty") return { continuationContents: { sectionListContinuation: { contents: [], continuations: oldContinuation("new") } } };
    assert.equal(body.continuation, "new");
    return next([itemSection(row("c", "Same title")), itemSection(row("d", "Another title"))]);
  });
  const initial = await h.plugin.searchAll({ query: "mixed" });
  assert.equal(entries(plain(initial)).length, 3);
  const page = plain(await h.plugin.searchAll({ query: "mixed", offset: 3 }));
  assert.deepEqual(entries(page).map(({ id }) => id), ["c", "d"]);
  assert.equal(page.more, false);
  assert.deepEqual(h.requests.filter(({ endpoint }) => endpoint === "search").map(({ body }) => body.continuation || "initial"), ["initial", "general-1", "empty", "new"]);
  const repeated = plain(await h.plugin.searchAll({ query: "mixed", offset: 3 }));
  assert.deepEqual(entries(repeated).map(({ id }) => id), ["c", "d"]);
});

test("failed empty continuation chains do not poison a retry at the same offset", async () => {
  let fail = true;
  const h = await setup((body) => {
    if (!body.continuation) return first([row("previous", "Previous")], "A");
    if (body.continuation === "A") return next([row("previous", "Duplicate")], "B");
    if (body.continuation === "B") return next([], "C");
    assert.equal(body.continuation, "C");
    if (fail) {
      fail = false;
      throw new Error("Transient fixture network failure");
    }
    return next([row("new", "New result after retry")]);
  });
  await h.plugin.searchAll({ query: "retry" });
  await assert.rejects(h.plugin.searchAll({ query: "retry", offset: 1 }), /Transient fixture network failure/);
  const page = plain(await h.plugin.searchAll({ query: "retry", offset: 1 }));
  assert.deepEqual(entries(page).map(({ id }) => id), ["new"]);
  assert.equal(page.more, false);
  assert.deepEqual(h.requests.filter(({ endpoint }) => endpoint === "search").map(({ body }) => body.continuation || "initial"), ["initial", "A", "B", "C", "A", "B", "C"]);
});

test("continuation cycles terminate, including cycles back to a prior emitted page", async () => {
  const h = await setup((body) => !body.continuation ? first([itemSection(row("a", "A"))], "one") : body.continuation === "one" ? next([itemSection(row("b", "B"))], "two") : next([itemSection(row("c", "C"))], "one"));
  assert.equal((await h.plugin.searchAll({ query: "cycle" })).more, true);
  assert.equal((await h.plugin.searchAll({ query: "cycle", offset: 1 })).more, true);
  const page = plain(await h.plugin.searchAll({ query: "cycle", offset: 2 }));
  assert.deepEqual(entries(page).map(({ id }) => id), ["c"]);
  assert.equal(page.more, false);
  const self = await setup((body) => !body.continuation ? first([row("a", "A")], "loop") : next([row("a", "A")], "loop"));
  await self.plugin.searchAll({ query: "self" });
  assert.deepEqual(plain(await self.plugin.searchAll({ query: "self", offset: 1 })), { sections: [], more: false });
});

test("all four legacy kinds and Videos use separate filters and continuation ledgers", async () => {
  const params = {
    tracks: "EgWKAQIIAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
    albums: "EgWKAQIYAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
    artists: "EgWKAQIgAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
    playlists: "Eg-KAQwIABAAGAAgACgBMABqChAEEAMQCRAFEAo=",
    videos: "EgWKAQIQAWoSEAUQAxAQEAQQCRAOEAoQFRAR",
  };
  const h = await setup((body) => {
    const kind = Object.keys(params).find((key) => params[key] === body.params);
    assert.ok(kind, "Actual WEB_REMIX filter is required");
    const content = kind === "tracks" || kind === "videos" ? [row("song", "Song"), row("video", "Video", { type: "OMV", label: "Video", overlay: true })] : [card(kind, kind, { albums: "ALBUM", artists: "ARTIST", playlists: "PLAYLIST" }[kind], { play: true })];
    return first(content);
  });
  for (const kind of ["tracks", "albums", "artists", "playlists"]) {
    const page = plain(await h.plugin.search({ query: "same query", kind }));
    assert.deepEqual(Object.keys(page), [kind, "more"]);
    assert.equal(page[kind].length, kind === "tracks" ? 2 : 1, "Songs retains playable videos actually present in its response");
  }
  const videos = plain(await h.plugin.searchVideos({ query: "same query" }));
  assert.deepEqual(videos.tracks.map((track) => track.id), ["video"]);
  assert.equal(videos.tracks[0].url, "https://music.youtube.com/watch?v=video");
});

test("offset zero refreshes results and sign-out cannot reuse old continuations", async () => {
  let generation = 0;
  const h = await setup((body) => {
    assert.equal(body.continuation, undefined);
    generation++;
    return first([row(`fresh-${generation}`, "Fresh")], "stale-token");
  });
  assert.equal(entries(plain(await h.plugin.searchAll({ query: "refresh" })))[0].id, "fresh-1");
  assert.equal(entries(plain(await h.plugin.searchAll({ query: "refresh", offset: 0 })))[0].id, "fresh-2");
  h.plugin.signOut();
  await assert.rejects(h.plugin.searchAll({ query: "refresh", offset: 1 }), /refresh the search/);
  assert.equal(entries(plain(await h.plugin.searchAll({ query: "refresh", offset: 0 })))[0].id, "fresh-3");
});

test("query isolation and bounded LRU metadata do not request another query's continuation", async () => {
  const h = await setup((body) => {
    assert.equal(body.continuation, undefined);
    return first([row(body.query, body.query)], `token-${body.query}`);
  });
  for (let n = 0; n < 13; n++) await h.plugin.searchAll({ query: `query-${n}` });
  await assert.rejects(h.plugin.searchAll({ query: "query-0", offset: 1 }), /refresh the search/);
  await assert.rejects(h.plugin.searchAll({ query: "new query", offset: 1 }), /refresh the search/);
});

test("paused desktop browsing retains its continuation without a second result cache", async () => {
  const h = await setup((body) => body.continuation ? next([row("after-pause", "After pause")]) : first([row("before-pause", "Before pause")], "paused-cursor"));
  await h.plugin.searchAll({ query: "paused" });
  h.advance(24 * 60 * 60 * 1000);
  const page = plain(await h.plugin.searchAll({ query: "paused", offset: 1 }));
  assert.deepEqual(entries(page).map(({ id }) => id), ["after-pause"]);
  assert.equal(h.requests[h.requests.length - 1].body.continuation, "paused-cursor");
});

test("query and kind continuations stay independent, including concurrent repeat requests", async () => {
  const h = await setup((body) => {
    if (body.continuation) return next([row(`next-${body.continuation}`, "Next", { type: body.continuation.startsWith("videos") ? "OMV" : "ATV" })]);
    const kind = body.params?.startsWith("EgWKAQIQ") ? "videos" : body.params ? "tracks" : "all";
    return first([row("shared-playable-id", "Same playable ID in independent tabs", { type: kind === "videos" ? "OMV" : "ATV" })], `${kind}:${body.query}`);
  });
  await h.plugin.searchAll({ query: "one" });
  await h.plugin.searchAll({ query: "two" });
  await h.plugin.search({ query: "one", kind: "tracks" });
  await h.plugin.searchVideos({ query: "one" });
  const requests = await Promise.all([
    h.plugin.searchAll({ query: "one", offset: 1 }),
    h.plugin.searchAll({ query: "one", offset: 1 }),
  ]);
  for (const page of requests) assert.deepEqual(entries(plain(page)).map(({ id }) => id), ["next-all:one"]);
  assert.equal(entries(plain(await h.plugin.searchAll({ query: "two", offset: 1 })))[0].id, "next-all:two");
  assert.equal((await h.plugin.search({ query: "one", kind: "tracks", offset: 1 })).tracks[0].id, "next-tracks:one");
  assert.equal((await h.plugin.searchVideos({ query: "one", offset: 1 })).tracks[0].id, "next-videos:one");
});

test("localized episode/type/duration/play-count metadata never becomes an artist", async () => {
  const h = await setup(() => first([itemSection(row("episode", "分集标题", { label: "分集", credits: [{ text: "4:31" }, { text: " • " }, { text: "播放次数：100" }] }))]), "zh-CN");
  const page = plain(await h.plugin.searchAll({ query: "分集" }));
  assert.equal(page.sections[0].title, "分集");
  assert.deepEqual(page.sections[0].tracks[0].artists, []);
});

test("a stream of distinct empty continuations is bounded and reports a real failure", async () => {
  let count = 0;
  const h = await setup(() => next([], `empty-${++count}`));
  await assert.rejects(h.plugin.searchAll({ query: "endless" }), /Search pagination did not produce new results/);
  assert.equal(count, 32);
});
