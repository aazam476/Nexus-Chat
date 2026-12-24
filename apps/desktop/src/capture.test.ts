import {
  captureAnswer,
  describeSources,
  offeredSources,
  once,
  permissionAllowed,
  systemAudioAvailable,
} from "./capture";

describe("permissionAllowed", () => {
  it.each([
    ["media", "app://nexus-chat/server/x/voice/y", ["audio", "video"], true],
    ["media", "app://nexus-chat/", ["audio"], true],
    ["media", "app://nexus-chat/", [], true],
    ["display-capture", "app://nexus-chat/", [], true],
    ["notifications", "app://nexus-chat/", [], true],
    ["fullscreen", "app://nexus-chat/", [], true],
    ["media", "app://nexus-chat/", ["audio", "screen"], false],
    ["geolocation", "app://nexus-chat/", [], false],
    ["clipboard-read", "app://nexus-chat/", [], false],
    ["media", "https://provider.example.com/authorize", ["audio"], false],
    ["notifications", "https://evil.example.com/", [], false],
  ])("%s for %s (%j) → %s", (permission, url, mediaTypes, expected) => {
    expect(permissionAllowed(permission, url, mediaTypes)).toBe(expected);
  });

  it("treats no media types as none asked for", () => {
    expect(permissionAllowed("media", "app://nexus-chat/")).toBe(true);
  });
});

const picture = (url: string) => ({ isEmpty: () => url === "", toDataURL: () => url });

describe("describeSources", () => {
  it("lists screens before windows, with their pictures", () => {
    expect(
      describeSources([
        { id: "window:12:0", name: "Editor", thumbnail: picture("data:image/png;base64,AA==") },
        { id: "screen:1:0", name: "Screen 1", thumbnail: picture("data:image/png;base64,BB==") },
        { id: "window:13:0", name: "Browser", thumbnail: picture("") },
      ]),
    ).toEqual([
      { id: "screen:1:0", name: "Screen 1", kind: "screen", thumbnail: "data:image/png;base64,BB==" },
      { id: "window:12:0", name: "Editor", kind: "window", thumbnail: "data:image/png;base64,AA==" },
      { id: "window:13:0", name: "Browser", kind: "window", thumbnail: "" },
    ]);
  });
});

describe("systemAudioAvailable", () => {
  it.each([
    ["win32", "10.0.22631", true],
    ["darwin", "22.1.0", true],
    ["darwin", "24.0.0", true],
    ["darwin", "21.6.0", false],
    ["linux", "6.8.0", false],
  ])("%s %s → %s", (platform, release, expected) => {
    expect(systemAudioAvailable(platform, release)).toBe(expected);
  });
});

describe("captureAnswer", () => {
  const sources = [{ id: "screen:1:0" }, { id: "window:12:0" }];

  it("shares the chosen source, with its sound when wanted and offered", () => {
    expect(captureAnswer(sources, { id: "window:12:0", audio: false }, true)).toEqual({ video: sources[1] });
    expect(captureAnswer(sources, { id: "screen:1:0", audio: true }, true)).toEqual({
      video: sources[0],
      audio: "loopback",
    });
    expect(captureAnswer(sources, { id: "screen:1:0", audio: true }, false)).toEqual({ video: sources[0] });
  });

  it.each([undefined, null, "screen:1:0", {}, { id: "screen:9:0" }, { id: 7 }])(
    "shares nothing for %j",
    (choice) => {
      expect(captureAnswer(sources, choice, true)).toEqual({});
    },
  );
});

describe("offeredSources", () => {
  it("asks again while the OS offers nothing, up to the limit", async () => {
    const answers = [[], [], ["screen:1:0"]];
    const get = jest.fn(() => Promise.resolve(answers.shift() ?? []));
    const waits: number[] = [];
    const wait = (milliseconds: number) => {
      waits.push(milliseconds);
      return Promise.resolve();
    };
    await expect(offeredSources(get, wait)).resolves.toEqual(["screen:1:0"]);
    expect(waits).toEqual([200, 400]);
    await expect(offeredSources(() => Promise.resolve([]), wait, 2)).resolves.toEqual([]);
    expect(waits).toEqual([200, 400, 200]);
  });
});

describe("once", () => {
  it("passes on only the first call", () => {
    const callback = jest.fn();
    const guarded = once(callback);
    guarded(1);
    guarded(2);
    expect(callback.mock.calls).toEqual([[1]]);
  });
});
