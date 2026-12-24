/**
 * The tracks this device sends in a call: its microphone, camera and
 * screen, started when wanted and stopped when not, so a camera light is
 * never on longer than the camera is sent.
 */
import type { LocalMedia } from "./media";

/** Where tracks come from; on the web, getUserMedia and getDisplayMedia. */
export interface Devices {
  microphone(deviceId?: string): Promise<MediaStreamTrack>;
  camera(deviceId?: string): Promise<MediaStreamTrack>;
  /** The screen, window or tab the user picks, with its sound where the browser offers it. */
  screen(): Promise<{ video: MediaStreamTrack; audio?: MediaStreamTrack }>;
}

/** What should be sent. */
export interface Wanted {
  microphone: boolean;
  camera: boolean;
  screen: boolean;
}

/** Chosen input devices; none means the system's default. */
export interface DeviceChoice {
  microphone?: string;
  camera?: string;
}

/** Starts and stops the call's own tracks. */
export class LocalTracks {
  private media: LocalMedia = {};

  /** `screenEnded` hears that the user stopped sharing from the browser's own controls. */
  constructor(
    private readonly devices: Devices,
    private readonly screenEnded: () => void = () => undefined,
  ) {}

  get current(): LocalMedia {
    return { ...this.media };
  }

  /** Starts what is wanted and not running, and stops what is running and not wanted. */
  async want(wanted: Wanted, choice: DeviceChoice = {}): Promise<LocalMedia> {
    const { media, devices } = this;
    if (wanted.microphone && media.microphone === undefined) {
      media.microphone = await devices.microphone(choice.microphone);
    }
    if (wanted.camera && media.camera === undefined) {
      media.camera = await devices.camera(choice.camera);
    }
    if (wanted.screen && media.screen === undefined) {
      const screen = await devices.screen();
      media.screen = screen.video;
      screen.video.addEventListener("ended", this.screenEnded);
      if (screen.audio !== undefined) {
        media.screenAudio = screen.audio;
      }
    }
    this.stopUnwanted(wanted);
    return this.current;
  }

  /** Switches a running microphone or camera to another device. */
  async switchDevice(kind: "microphone" | "camera", deviceId: string): Promise<LocalMedia> {
    const running = this.media[kind];
    if (running !== undefined) {
      running.stop();
      this.media[kind] = await this.devices[kind](deviceId);
    }
    return this.current;
  }

  /** Mutes the microphone without stopping it, for push to talk. */
  setTalking(talking: boolean): void {
    if (this.media.microphone !== undefined) {
      this.media.microphone.enabled = talking;
    }
  }

  stopAll(): void {
    this.stopUnwanted({ microphone: false, camera: false, screen: false });
  }

  private stopUnwanted(wanted: Wanted): void {
    const stop = (source: keyof LocalMedia): void => {
      this.media[source]?.stop();
      this.media = Object.fromEntries(Object.entries(this.media).filter(([name]) => name !== source));
    };
    if (!wanted.microphone) {
      stop("microphone");
    }
    if (!wanted.camera) {
      stop("camera");
    }
    if (!wanted.screen) {
      stop("screen");
      stop("screenAudio");
    }
  }
}
