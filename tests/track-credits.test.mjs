import assert from "node:assert/strict";
import test from "node:test";
import { harness, plain, response } from "./support/harness.mjs";

const text = (value) => ({ simpleText: value });
const bullet = { text: " • " };
const browse = (browseId, kind) => ({ browseEndpoint: {
  browseId,
  browseEndpointContextSupportedConfigs: { browseEndpointContextMusicConfig: { pageType: `MUSIC_PAGE_TYPE_${kind}` } },
} });
const artistRun = (id, name) => ({ text: name, navigationEndpoint: browse(id, "ARTIST") });
const jony = { id: "fixture-jony", name: "Jony J" };
const noPage = (name) => ({ id: "", name });
const row = (id, name, ...credits) => ({ musicResponsiveListItemRenderer: {
  playlistItemData: { videoId: id },
  flexColumns: [text(name), ...credits].map((text) => ({ musicResponsiveListItemFlexColumnRenderer: { text } })),
  fixedColumns: [{ musicResponsiveListItemFixedColumnRenderer: { text: text("3:21") } }],
} });
const card = (name, navigationEndpoint, subtitle) => ({ musicTwoRowItemRenderer: {
  title: text(name), navigationEndpoint, subtitle,
} });
const panel = (videoId, longBylineText) => ({ playlistPanelVideoRenderer: {
  videoId, longBylineText, title: text(videoId), lengthText: text("3:21"),
} });
const shelf = (...contents) => ({ musicShelfRenderer: { contents } });
const sections = (...contents) => ({ sectionListRenderer: { contents } });
const trackArtists = (tracks) => tracks.map(({ id, artists }) => [id, artists]);

for (const [language, originalCount, jazzCount] of [
  ["en", "3.1M plays", "14M plays"],
  ["zh-CN", "3.1万次播放", "播放次數：１４萬"],
]) {
  test(`album tracks inherit header artists when their rows only show counts (${language})`, async (t) => {
    const albumId = "fixture-buxu-qucai";
    const albumName = "不用去猜";
    const imageUrl = "https://fixtures.invalid/album.png";
    const h = await harness(t, {
      signedOut: true, language, allowEndpoints: ["browse"],
      fetch: ({ body }) => {
        assert.equal(body.browseId, albumId);
        return response({
          musicResponsiveHeaderRenderer: {
            title: text(albumName), subtitle: text("Single • 2017"),
            straplineTextOne: { runs: [artistRun(jony.id, jony.name)] },
            thumbnail: { thumbnails: [{ url: imageUrl }] },
          },
          ...shelf(
            row("fixture-original", albumName, { runs: [{ text: originalCount }] }),
            row("fixture-jazz", `${albumName} (Jazz Version)`, { runs: [{ text: jazzCount }] }),
            row("fixture-features", "Featured", { runs: [
              { text: "1,234 views" }, bullet,
              artistRun("fixture-guest", "Guest"), { text: " & " }, artistRun("fixture-duo", "Duo"),
            ] }),
            row("fixture-unlinked", "Unlinked", text("1.2萬次觀看"), { runs: [{ text: "The " }, { text: "Plays" }] }),
          ),
        });
      },
    });

    const { album, tracks } = plain(await h.plugin.album({ id: albumId }));
    const albumRef = { id: albumId, name: albumName, imageUrl };
    assert.deepEqual(album, { ...albumRef, artists: [jony], released: "2017" });
    assert.deepEqual(tracks.map(({ id, name, artists, album, duration }) => [id, name, artists, album, duration]), [
      ["fixture-original", albumName, [jony], albumRef, 201_000],
      ["fixture-jazz", `${albumName} (Jazz Version)`, [jony], albumRef, 201_000],
      ["fixture-features", "Featured", [{ id: "fixture-guest", name: "Guest" }, { id: "fixture-duo", name: "Duo" }], albumRef, 201_000],
      ["fixture-unlinked", "Unlinked", [noPage("The Plays")], albumRef, 201_000],
    ]);
    assert.equal(h.fetches.length, 1);
  });
}

test("playlist rows and continuations leave count-only tracks uncredited", async (t) => {
  const h = await harness(t, {
    signedOut: true, allowEndpoints: ["browse"],
    fetch: ({ body }) => {
      if (body.continuation === "fixture-more") return response({ musicPlaylistShelfContinuation: {
        contents: [row("plain", "Second", { runs: [
          { text: "播放次数：1亿" }, bullet, { text: "A" }, { text: " & " }, { text: "B" },
          bullet, { text: "Record", navigationEndpoint: browse("fixture-record", "ALBUM") },
        ] })],
      } });
      assert.equal(body.browseId, "VLfixture-playlist");
      return response({
        musicDetailHeaderRenderer: { title: text("Playlist"), straplineTextOne: text("Fixture Owner") },
        musicPlaylistShelfRenderer: {
          contents: [row("count-only", "First", { runs: [{ text: "1,234 views" }] })],
          continuations: [{ nextContinuationData: { continuation: "fixture-more" } }],
        },
      });
    },
  });

  const { owner, tracks } = plain(await h.plugin.playlist({ id: "fixture-playlist" }));
  assert.equal(owner, "Fixture Owner");
  assert.deepEqual(trackArtists(tracks), [["count-only", []], ["plain", [noPage("A & B")]]]);
  assert.deepEqual(tracks[1].album, { id: "fixture-record", name: "Record" });
});

test("home cards share track credits and retain playlist owners and album years", async (t) => {
  const h = await harness(t, {
    signedOut: true, allowEndpoints: ["browse"],
    fetch: ({ body }) => {
      assert.equal(body.browseId, "FEmusic_home");
      return response(sections(shelf(
        card("Without type label", { watchEndpoint: { videoId: "plain-card" } }, text("The Plays • 3:21")),
        card("Count only", { watchEndpoint: { videoId: "count-card" } }, text("视频 • 14M plays • 3:21")),
        card("Collection", browse("VLfixture-playlist", "PLAYLIST"), { runs: [{ text: "Playlist" }, bullet, { text: "Fixture Owner" }] }),
        card("Record", browse("fixture-record", "ALBUM"), { runs: [{ text: "Album" }, bullet, artistRun(jony.id, jony.name), bullet, { text: "2017" }] }),
      )));
    },
  });

  const { sections: [home] } = plain(await h.plugin.home());
  assert.deepEqual(trackArtists(home.tracks), [["plain-card", [noPage("The Plays")]], ["count-card", []]]);
  assert.equal(home.playlists[0].owner, "Fixture Owner");
  assert.equal(home.albums[0].released, "2017");
});

test("radio panels use plain byline credits and ignore localized counts", async (t) => {
  const h = await harness(t, {
    storage: new Map([["lastPlayed", "seed"]]), allowEndpoints: ["next"],
    fetch: ({ body }) => {
      assert.equal(body.videoId, "seed");
      return response({ contents: [
        panel("seed", text("Seed artist")),
        panel("plain-panel", { runs: [{ text: "觀看次數：1.2萬" }, bullet, { text: "The Plays" }] }),
        panel("count-panel", { runs: [{ text: "3.1M " }, { text: "plays" }] }),
      ] });
    },
  });

  assert.deepEqual(trackArtists(plain(await h.plugin.stationNext())), [["plain-panel", [noPage("The Plays")]], ["count-panel", []]]);
});

test("search keeps names containing Plays and still inherits artist-card credits", async (t) => {
  const h = await harness(t, {
    signedOut: true, allowEndpoints: ["search"],
    fetch: () => response({ contents: sections({ musicCardShelfRenderer: {
      title: { runs: [artistRun(jony.id, jony.name)] },
      subtitle: text("Artist"),
      contents: [
        row("plain-search", "Track artist", { runs: [{ text: "3.1M plays" }, bullet, { text: "The Plays" }] }),
        row("count-search", "Artist-card credit", { runs: [{ text: "播放次数：10万" }] }),
      ],
    } }) }),
  });

  const page = plain(await h.plugin.searchAll({ query: jony.name }));
  assert.deepEqual(trackArtists(page.sections.flatMap((section) => section.tracks || [])), [
    ["plain-search", [noPage("The Plays")]], ["count-search", [jony]],
  ]);
});