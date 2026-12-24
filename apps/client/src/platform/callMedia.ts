/**
 * Calls on phones: tracks from the native WebRTC stack and LiveKit's React
 * Native SDK, whose native frame cryptor seals every frame with the call
 * key. Phones join every call through LiveKit (`liveKitOnly`): P2P frame
 * encryption between phones and browsers is not yet shown to interoperate
 * (e2ee-design.md §9). On iOS a screen share covers this app only; sharing
 * other apps needs a broadcast extension, which the app does not have yet.
 */
import { AudioSession, registerGlobals, RNE2EEManager, RNKeyProvider } from "@livekit/react-native";
import { mediaDevices } from "@livekit/react-native-webrtc";

import { VoiceError } from "../voice/api";
import { keyProviderOptions } from "../voice/frameKeys";
import { liveKitRoom, type RoomEncryption } from "../voice/liveKitRoom";
import type { CallPlatform } from "../voice/platform";
import { liveKitUrl, SfuTransport } from "../voice/sfu";

/** Encryption in the native frame cryptor, with the call key as the shared key of each epoch. */
export function nativeEncryption(): RoomEncryption {
  const keyProvider = new RNKeyProvider(keyProviderOptions);
  return {
    options: { e2eeManager: new RNE2EEManager(keyProvider) },
    async setKey(passphrase, keyIndex) {
      await keyProvider.setSharedKey(passphrase, keyIndex);
    },
  };
}

async function firstTrack(
  stream: Promise<{ getTracks(): unknown[] }>,
  kind: "audio" | "video",
): Promise<MediaStreamTrack> {
  const track = (await stream).getTracks().find((each) => (each as MediaStreamTrack).kind === kind);
  if (track === undefined) {
    throw new DOMException("no track", "NotFoundError");
  }
  return track as MediaStreamTrack;
}

const devices: CallPlatform["devices"] = {
  microphone: (deviceId) =>
    firstTrack(mediaDevices.getUserMedia({ audio: deviceId === undefined ? true : { deviceId } }), "audio"),
  camera: (deviceId) =>
    firstTrack(
      mediaDevices.getUserMedia({
        video: deviceId === undefined ? { facingMode: "user" } : { deviceId },
      }),
      "video",
    ),
  async screen() {
    return { video: await firstTrack(mediaDevices.getDisplayMedia({}), "video") };
  },
};

let registered = false;

/** Calls on phones, through LiveKit. */
export function callPlatform(): CallPlatform | undefined {
  if (!registered) {
    registerGlobals();
    registered = true;
  }
  return {
    devices,
    liveKitOnly: true,
    listDevices: async () => (await mediaDevices.enumerateDevices()) as MediaDeviceInfo[],
    transports: ({ address }) => ({
      mesh: () => {
        // The server never puts a phone in a mesh; a rejoin into one is refused.
        throw new VoiceError("call_direct_only");
      },
      sfu: (session, events) =>
        new SfuTransport(
          liveKitRoom(events, nativeEncryption()),
          liveKitUrl(address, session.liveKit?.path ?? "/livekit"),
          session.liveKit?.token ?? "",
          { start: () => AudioSession.startAudioSession(), stop: () => AudioSession.stopAudioSession() },
        ),
    }),
  };
}
