/**
 * Calls in browsers and the desktop app: the microphone, camera and screen
 * from the browser, LiveKit for SFU calls, and RTCPeerConnection for P2P
 * calls. LiveKit's E2EE worker is copied into the web build's public files
 * (scripts/e2ee-worker.mjs), since the bundler cannot build workers.
 */
import { FrameCrypto } from "../voice/frameKeys";
import { liveKitRoom, workerEncryption } from "../voice/liveKitRoom";
import { MeshTransport, turnServers } from "../voice/mesh";
import type { CallPlatform } from "../voice/platform";
import { liveKitUrl, SfuTransport } from "../voice/sfu";

/** Where the web build serves LiveKit's E2EE worker. */
export const e2eeWorkerPath = "/livekit-e2ee-worker.js";

function e2eeWorker(): Worker {
  return new Worker(e2eeWorkerPath);
}

async function firstTrack(stream: Promise<MediaStream>, kind: "audio" | "video"): Promise<MediaStreamTrack> {
  const [track] = kind === "audio" ? (await stream).getAudioTracks() : (await stream).getVideoTracks();
  if (track === undefined) {
    throw new DOMException("no track", "NotFoundError");
  }
  return track;
}

const devices: CallPlatform["devices"] = {
  microphone: (deviceId) =>
    firstTrack(
      navigator.mediaDevices.getUserMedia({
        audio: {
          ...(deviceId === undefined ? {} : { deviceId: { exact: deviceId } }),
          echoCancellation: true,
          noiseSuppression: true,
        },
      }),
      "audio",
    ),
  camera: (deviceId) =>
    firstTrack(
      navigator.mediaDevices.getUserMedia({
        video: {
          ...(deviceId === undefined ? {} : { deviceId: { exact: deviceId } }),
          width: 1280,
          height: 720,
        },
      }),
      "video",
    ),
  async screen() {
    const stream = await navigator.mediaDevices.getDisplayMedia({ video: true, audio: true });
    const [video] = stream.getVideoTracks();
    const [audio] = stream.getAudioTracks();
    if (video === undefined) {
      throw new DOMException("no screen", "NotFoundError");
    }
    return audio === undefined ? { video } : { video, audio };
  },
};

/** Calls work wherever the browser has WebRTC and workers. */
export function callPlatform(): CallPlatform | undefined {
  if (
    typeof RTCPeerConnection === "undefined" ||
    typeof Worker === "undefined" ||
    // Missing on pages that are not served over HTTPS, whatever the types say.
    (navigator as { mediaDevices?: MediaDevices }).mediaDevices === undefined
  ) {
    return undefined;
  }
  return {
    devices,
    listDevices: async () =>
      (await navigator.mediaDevices.enumerateDevices()).filter((device) => device.deviceId !== ""),
    transports: ({ address, selfId }) => ({
      mesh: (session, events, send) =>
        new MeshTransport({
          selfId,
          iceServers: session.turn === undefined ? [] : turnServers(address, session.turn),
          crypto: new FrameCrypto(e2eeWorker(), selfId),
          events,
          sendSignal: send,
          createConnection: (configuration) => new RTCPeerConnection(configuration),
          createStream: () => new MediaStream(),
        }),
      sfu: (session, events) =>
        new SfuTransport(
          liveKitRoom(events, workerEncryption(e2eeWorker())),
          liveKitUrl(address, session.liveKit?.path ?? "/livekit"),
          session.liveKit?.token ?? "",
        ),
    }),
  };
}
