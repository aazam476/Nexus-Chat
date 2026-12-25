/**
 * One call on this device, from joining to leaving (ADR 0009): it asks the
 * server for a session, connects the transport the server chose, keys it
 * with the call key of the current epoch, and sends the user's tracks.
 * When the server moves the call to LiveKit, the new transport is connected
 * before the old one closes. When someone leaves, the participant who has
 * been in the call longest commits an empty update, so the call key changes.
 */
import type { VoiceParticipant, VoiceRoom, VoiceSelfState, VoiceSession } from "@nexus-chat/api-client";

import type { GatewayEvent } from "../realtime/gatewayClient";
import { VoiceError } from "./api";
import { problemOf, startingState, type CallDependencies, type CallState } from "./callState";
import { HeldSignals, type RelayedSignal } from "./heldSignals";
import { LocalTracks, type DeviceChoice } from "./localTracks";
import type { MediaTransport, RemoteTrack, TransportEvents } from "./media";
import { groupOf, roomName, type CallPlace } from "./room";

/** One call at a time on this device. */
export class CallController {
  private state: CallState | undefined;
  private transport: MediaTransport | undefined;
  private epoch: bigint | undefined;
  private stopKeys: (() => void) | undefined;
  private readonly latest = new WeakMap<MediaTransport, RemoteTrack[]>();
  private readonly local: LocalTracks;
  private choice: DeviceChoice = {};
  private readonly signals = new HeldSignals();

  constructor(
    private readonly dependencies: CallDependencies,
    private readonly onChange: (state: CallState | undefined) => void,
  ) {
    this.local = new LocalTracks(dependencies.devices, () => void this.setSelf({ screen: false }));
  }

  get current(): CallState | undefined {
    return this.state;
  }

  /** Joins the call in `place`, leaving any other call on this device. */
  async join(place: CallPlace): Promise<void> {
    this.disconnect();
    this.signals.hold();
    const room = roomName(place);
    this.state = startingState(place, room);
    this.emit();
    this.stopKeys = this.dependencies.keys.subscribe((conversationId) => {
      if (conversationId === groupOf(place)) {
        void this.followKey();
      }
    });
    await this.run(async () => {
      await this.attach(await this.dependencies.api.join(room));
      await this.sendMedia();
      this.update({ status: "connected" });
    });
  }

  async leave(): Promise<void> {
    if (this.state === undefined) {
      return;
    }
    this.disconnect();
    this.state = undefined;
    this.emit();
    await this.dependencies.api.leave().catch(() => undefined);
  }

  /** Changes the user's own mute, deafen, camera or screen; deafening mutes too. */
  async setSelf(change: Partial<VoiceSelfState>): Promise<void> {
    const state = this.state;
    if (state === undefined) {
      return;
    }
    const self = { ...state.self, ...change };
    if (change.deaf === true) {
      self.mute = true;
    }
    this.update({ self });
    await this.run(async () => {
      await this.sendMedia();
      await this.dependencies.api.setState(self);
    });
  }

  /** Push to talk: the microphone sends only while `talking`. */
  setTalking(talking: boolean): void {
    this.local.setTalking(talking);
  }

  async switchDevice(kind: "microphone" | "camera", deviceId: string): Promise<void> {
    this.choice = { ...this.choice, [kind]: deviceId };
    await this.run(async () => {
      const local = await this.local.switchDevice(kind, deviceId);
      await this.transport?.publish(local);
      this.update({ local });
    });
  }

  /** Applies a gateway event about the call. A move names the room the user was moved to. */
  event(event: GatewayEvent): void {
    const data = event.data as { room?: unknown } | null;
    if (this.state === undefined || typeof data?.room !== "string") {
      return;
    }
    if (event.type === "voice_moved") {
      void this.run(() => this.moved(data as { room: string }));
      return;
    }
    if (data.room !== this.state.room) {
      return;
    }
    const handlers: Record<string, (() => Promise<void>) | undefined> = {
      voice_state: () => this.roomChanged(data as VoiceRoom),
      voice_transport: async () => this.attach(await this.dependencies.api.rejoin()),
      voice_signal: () => this.relay(data as RelayedSignal),
    };
    const handler = handlers[event.type];
    if (handler !== undefined) {
      void this.run(handler);
    }
  }

  /** Connects the session's transport and swaps it in for the old one, which closes last. */
  private async attach(session: VoiceSession): Promise<void> {
    const state = this.required();
    this.signals.hold();
    const next = this.build(session);
    await next.connect();
    const key = await this.dependencies.keys.callKey(groupOf(state.place), state.room);
    if (key === undefined) {
      next.close();
      throw new VoiceError("no_call_key");
    }
    await next.setKey(key);
    next.participants(this.others(session.room.participants));
    await next.publish(this.local.current);
    const previous = this.transport;
    this.transport = next;
    this.signals.release(next);
    this.epoch = key.epoch;
    previous?.close();
    this.update({
      participants: session.room.participants,
      transport: session.room.transport,
      may: session.may,
      tracks: this.latest.get(next) ?? [],
    });
  }

  /** The transport the session names; only the one in use may change the call's state. */
  private build(session: VoiceSession): MediaTransport {
    const { transports, sendSignal } = this.dependencies;
    const room = this.required().room;
    // The transport's events can only name it once it exists.
    const built: { transport?: MediaTransport } = {};
    const inUse = (): boolean => built.transport !== undefined && built.transport === this.transport;
    const events: TransportEvents = {
      tracks: (tracks) => {
        if (built.transport !== undefined) {
          this.latest.set(built.transport, tracks);
        }
        if (inUse()) {
          this.update({ tracks });
        }
      },
      failed: (userId) => {
        if (userId === undefined && inUse()) {
          void this.reconnect();
        }
      },
      quality: (userId, quality) => {
        if (inUse()) {
          this.update({ quality: { ...this.required().quality, [userId]: quality } });
        }
      },
    };
    built.transport =
      session.room.transport === "sfu"
        ? transports.sfu(session, events)
        : transports.mesh(session, events, (to, data) => {
            sendSignal({ room, to, data });
          });
    return built.transport;
  }

  private async roomChanged(room: VoiceRoom): Promise<void> {
    const state = this.required();
    const before = state.participants.map((participant) => participant.userId);
    const after = room.participants.map((participant) => participant.userId);
    if (!after.includes(this.dependencies.selfId)) {
      return; // a move or a lost permission: its own event follows, or the call ends with the room
    }
    this.update({ participants: room.participants, transport: room.transport });
    this.transport?.participants(this.others(room.participants));
    const someoneLeft = before.some((userId) => !after.includes(userId));
    if (someoneLeft && after[0] === this.dependencies.selfId) {
      await this.dependencies.keys.refreshKeys(groupOf(state.place));
    }
    await this.sendMedia();
  }

  private async relay(signal: RelayedSignal): Promise<void> {
    this.signals.deliver(signal, this.transport);
    return Promise.resolve();
  }

  private async moved(target: { room: string }): Promise<void> {
    const place = await this.dependencies.resolvePlace(target.room);
    await (place === undefined ? this.leave() : this.join(place));
  }

  private async reconnect(): Promise<void> {
    this.update({ status: "reconnecting" });
    await this.run(async () => {
      await this.attach(await this.dependencies.api.rejoin());
      this.update({ status: "connected" });
    });
  }

  /** Moves the transport to the newest call key once the group has a new epoch. */
  private async followKey(): Promise<void> {
    const state = this.state;
    const transport = this.transport;
    if (state === undefined || transport === undefined) {
      return;
    }
    const key = await this.dependencies.keys.callKey(groupOf(state.place), state.room);
    if (key !== undefined && key.epoch !== this.epoch) {
      this.epoch = key.epoch;
      await transport.setKey(key);
    }
  }

  /** Sends what the user's state and permissions allow; a server mute stops the microphone at once. */
  private async sendMedia(): Promise<void> {
    const { self, may, participants } = this.required();
    const me = participants.find((participant) => participant.userId === this.dependencies.selfId);
    const local = await this.local.want(
      {
        microphone: may.speak && !self.mute && me?.serverMute !== true,
        camera: may.video && self.video,
        screen: may.screen && self.screen,
      },
      this.choice,
    );
    await this.transport?.publish(local);
    this.update({ local });
  }

  private others(participants: readonly VoiceParticipant[]): string[] {
    return participants
      .map((participant) => participant.userId)
      .filter((id) => id !== this.dependencies.selfId);
  }

  private async run(task: () => Promise<void>): Promise<void> {
    try {
      await task();
    } catch (error) {
      if (this.state !== undefined) {
        this.update({
          status: this.transport === undefined ? "failed" : this.state.status,
          problem: problemOf(error),
        });
      }
    }
  }

  private disconnect(): void {
    this.stopKeys?.();
    this.stopKeys = undefined;
    this.signals.drop();
    this.transport?.close();
    this.transport = undefined;
    this.epoch = undefined;
    this.local.stopAll();
  }

  private required(): CallState {
    if (this.state === undefined) {
      throw new VoiceError("not_in_call");
    }
    return this.state;
  }

  private update(change: Partial<CallState>): void {
    if (this.state !== undefined) {
      this.state = { ...this.state, ...change };
      this.emit();
    }
  }

  private emit(): void {
    this.onChange(this.state);
  }
}
