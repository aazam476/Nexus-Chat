import { levelOf, SpeakingTracker, speakingHoldMs } from "../voice/speaking";

describe("speaking", () => {
  it("measures how loud samples are", () => {
    expect(levelOf(new Uint8Array())).toBe(0);
    expect(levelOf(new Uint8Array([128, 128]))).toBe(0);
    expect(levelOf(new Uint8Array([255, 1]))).toBeCloseTo(0.99, 2);
  });

  it("holds someone as speaking briefly after they go quiet", () => {
    const tracker = new SpeakingTracker();
    tracker.note("grace", 0.2, 1000);
    tracker.note("sam", 0.01, 1000);
    expect([...tracker.speaking(1000)]).toEqual(["grace"]);
    expect([...tracker.speaking(1000 + speakingHoldMs)]).toEqual(["grace"]);
    expect([...tracker.speaking(1001 + speakingHoldMs)]).toEqual([]);
  });
});
