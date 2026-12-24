/** The voice endpoints a call uses (docs/realtime-protocol.md §4.2). */
import {
  joinVoice,
  leaveVoice,
  rejoinVoice,
  setVoiceState,
  type Client,
  type VoiceSelfState,
  type VoiceSession,
} from "@nexus-chat/api-client";

/** Why the server refused a call request: its error code, such as "call_full". */
export class VoiceError extends Error {
  override name = "VoiceError";

  constructor(readonly code: string) {
    super(`the server refused the call: ${code}`);
  }
}

/** The voice endpoints, for one signed-in user. */
export interface VoiceApi {
  join(room: string): Promise<VoiceSession>;
  /** Fresh credentials for the room the user is in, as after a move to LiveKit. */
  rejoin(): Promise<VoiceSession>;
  leave(): Promise<void>;
  setState(state: VoiceSelfState): Promise<void>;
}

function codeOf(error: unknown): string {
  const code = (error as { code?: unknown } | undefined)?.code;
  return typeof code === "string" ? code : "unavailable";
}

function session(result: { data?: VoiceSession; error?: unknown }): VoiceSession {
  if (result.data === undefined) {
    throw new VoiceError(codeOf(result.error));
  }
  return result.data;
}

/**
 * The voice endpoints through `client`; `liveKitOnly` joins as a device that
 * cannot take part in a P2P mesh, so its calls go through LiveKit.
 */
export function createVoiceApi(client: Client, liveKitOnly = false): VoiceApi {
  return {
    join: async (room) =>
      session(await joinVoice({ client, body: liveKitOnly ? { room, liveKitOnly } : { room } })),
    rejoin: async () => session(await rejoinVoice({ client })),
    async leave() {
      await leaveVoice({ client });
    },
    async setState(state) {
      const result = await setVoiceState({ client, body: state });
      if (result.error !== undefined) {
        throw new VoiceError(codeOf(result.error));
      }
    },
  };
}
