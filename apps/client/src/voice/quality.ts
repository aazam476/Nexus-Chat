/**
 * How well each participant's media is getting through: good, weak or
 * lost. LiveKit measures it for SFU calls; a P2P call reads WebRTC's
 * statistics of each peer connection.
 */

/** A participant's connection as the call shows it. */
export type Quality = "good" | "poor" | "lost";

/** A round trip longer than this, in seconds, makes a connection weak. */
export const poorRoundTrip = 0.4;
/** Losing more than this share of packets makes a connection weak. */
export const poorLoss = 0.05;

/** What the statistics of a connection said over the last interval. */
export interface Measurement {
  connected: boolean;
  /** Seconds; undefined before a candidate pair carried anything. */
  roundTrip?: number | undefined;
  received: number;
  lost: number;
}

/** The quality a measurement shows. */
export function qualityOf(measurement: Measurement): Quality {
  if (!measurement.connected) {
    return "lost";
  }
  const total = measurement.received + measurement.lost;
  const loss = total === 0 ? 0 : measurement.lost / total;
  return (measurement.roundTrip ?? 0) > poorRoundTrip || loss > poorLoss ? "poor" : "good";
}

interface Totals {
  received: number;
  lost: number;
}

/** Reads one connection's statistics: round trip, and packets received and lost so far. */
async function totalsOf(connection: RTCPeerConnection): Promise<Totals & { roundTrip?: number }> {
  const report = await connection.getStats();
  const totals: Totals & { roundTrip?: number } = { received: 0, lost: 0 };
  report.forEach((entry: { type: string; [key: string]: unknown }) => {
    if (entry.type === "inbound-rtp") {
      totals.received += Number(entry.packetsReceived ?? 0);
      totals.lost += Math.max(0, Number(entry.packetsLost ?? 0));
    } else if (entry.type === "candidate-pair" && entry.nominated === true && entry.state === "succeeded") {
      totals.roundTrip = Number(entry.currentRoundTripTime ?? 0);
    }
  });
  return totals;
}

/** Measures one peer connection at each call of `measure`, from the change since the last one. */
export class PeerQuality {
  private last: Totals = { received: 0, lost: 0 };

  constructor(private readonly connection: RTCPeerConnection) {}

  async measure(): Promise<Quality> {
    const state = this.connection.connectionState;
    const totals = await totalsOf(this.connection);
    const quality = qualityOf({
      connected: state !== "disconnected" && state !== "failed",
      roundTrip: totals.roundTrip,
      received: totals.received - this.last.received,
      lost: totals.lost - this.last.lost,
    });
    this.last = totals;
    return quality;
  }
}
