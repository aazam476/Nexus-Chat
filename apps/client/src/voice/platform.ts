/** What a platform gives calls: its media devices and its transports. */
import type { TransportFactory } from "./callState";
import type { Devices } from "./localTracks";

/** A platform that can make calls. */
export interface CallPlatform {
  devices: Devices;
  /** The microphones, cameras and speakers the user can choose from. */
  listDevices: () => Promise<MediaDeviceInfo[]>;
  transports: (context: { address: string; selfId: string }) => TransportFactory;
  /** Set where the platform can only call through LiveKit, as on phones. */
  liveKitOnly?: boolean;
}
