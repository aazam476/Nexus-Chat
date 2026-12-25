import { HeldSignals, heldSignalLimit } from "../voice/heldSignals";
import type { MediaTransport } from "../voice/media";

function transport() {
  const received: { from: string; data: unknown }[] = [];
  const signal = (from: string, data: unknown): void => {
    received.push({ from, data });
  };
  return { received, transport: { signal } as unknown as MediaTransport };
}

describe("held call signals", () => {
  it("go straight to the transport when nothing is being set up", () => {
    const signals = new HeldSignals();
    const { received, transport: current } = transport();

    signals.deliver({ from: "grace", data: 1 }, current);

    expect(received).toEqual([{ from: "grace", data: 1 }]);
  });

  it("wait for the new transport, in order, while one is set up", () => {
    const signals = new HeldSignals();
    const old = transport();
    const next = transport();

    signals.hold();
    signals.deliver({ from: "grace", data: 1 }, old.transport);
    signals.hold();
    signals.deliver({ from: "grace", data: 2 }, old.transport);
    signals.release(next.transport);
    signals.deliver({ from: "grace", data: 3 }, next.transport);

    expect(old.received).toEqual([]);
    expect(next.received.map((signal) => signal.data)).toEqual([1, 2, 3]);
  });

  it("are forgotten when the call ends, and capped while held", () => {
    const signals = new HeldSignals();
    const next = transport();

    signals.hold();
    signals.deliver({ from: "grace", data: "old" }, undefined);
    signals.drop();
    signals.hold();
    for (let index = 0; index <= heldSignalLimit; index++) {
      signals.deliver({ from: "grace", data: index }, undefined);
    }
    signals.release(next.transport);

    expect(next.received).toHaveLength(heldSignalLimit);
    expect(next.received[0]?.data).toBe(0);
  });
});
