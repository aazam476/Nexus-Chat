import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { VoiceRoom } from "@nexus-chat/api-client";

import { isolate } from "../i18n/bidi";
import { CallPanel } from "../screens/voice/CallPanel";
import { participant, place, room } from "../testing/fakeCall";
import { fakeServer } from "../testing/fakeServer";
import {
  channelPlace,
  fakeVoice,
  liveCall,
  nameOf,
  renderWithVoice as render,
  voiceChannels,
} from "../testing/fakeVoice";

describe("a call's panel", () => {
  it("offers to start an empty call", async () => {
    const voice = fakeVoice();
    await render(
      <CallPanel
        roomId={room}
        place={place}
        room={{ room, participants: [] }}
        selfId="ada"
        nameOf={nameOf}
      />,
      voice,
    );

    expect(screen.getByText("No one is in the call yet.")).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("call-join"));
    expect(voice.join).toHaveBeenCalledWith(place);
  });

  it("says who is in a call to join, and when this device cannot join", async () => {
    const waiting: VoiceRoom = { room, participants: [participant("grace", 1), participant("sam", 2)] };
    await render(
      <CallPanel roomId={room} place={place} room={waiting} selfId="ada" nameOf={nameOf} />,
      fakeVoice(undefined, false),
    );

    expect(
      screen.getByText(`In the call (2): ${isolate("Grace Hopper")}, ${isolate("Sam")}`),
    ).toBeOnTheScreen();
    expect(screen.getByText("Calls work in the browser and the desktop app for now.")).toBeOnTheScreen();
    expect(screen.queryByTestId("call-join")).toBeNull();
  });

  it("mentions another call the user is in", async () => {
    await render(
      <CallPanel roomId={room} place={place} room={undefined} selfId="ada" nameOf={nameOf} />,
      fakeVoice(liveCall()),
    );

    expect(screen.getByText("You're in another call. Joining this one leaves it.")).toBeOnTheScreen();
  });

  it("shows everyone's state in words, and the controls", async () => {
    const voice = fakeVoice(liveCall({ problem: "call_full" }));
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
        voiceChannels={voiceChannels}
      />,
      voice,
    );

    expect(screen.getByTestId("call-status")).toHaveTextContent(
      "Connected · through the server · end-to-end encrypted",
    );
    expect(screen.getByText("This call is full.")).toBeOnTheScreen();
    expect(screen.getByText(isolate("Ada") + " (you)".replace("(you)", "(you)"))).toBeOnTheScreen();
    expect(screen.getByText("Weak connection · Muted · Sharing their screen")).toBeOnTheScreen();
    expect(
      screen.getByText("Connection lost · Deafened by a moderator · Muted by a moderator"),
    ).toBeOnTheScreen();
    expect(screen.getByText("Volume 50%")).toBeOnTheScreen();

    await fireEvent.press(screen.getByTestId("call-mute"));
    expect(voice.setSelf).toHaveBeenLastCalledWith({ mute: true });
    await fireEvent.press(screen.getByTestId("call-deafen"));
    expect(voice.setSelf).toHaveBeenLastCalledWith({ deaf: true });
    await fireEvent.press(screen.getByTestId("call-camera"));
    expect(voice.setSelf).toHaveBeenLastCalledWith({ video: false });
    await fireEvent.press(screen.getByTestId("call-screen"));
    expect(voice.setSelf).toHaveBeenLastCalledWith({ screen: true });
    await fireEvent.press(screen.getByTestId("louder-grace"));
    expect(voice.setVolume).toHaveBeenLastCalledWith("grace", 0.6);
    await fireEvent.press(screen.getByTestId("quieter-grace"));
    expect(voice.setVolume).toHaveBeenLastCalledWith("grace", 0.4);
    await fireEvent.press(screen.getByTestId("call-leave"));
    expect(voice.leave).toHaveBeenCalled();
  });

  it("undeafens, and holds the microphone for push to talk", async () => {
    const voice = fakeVoice(
      liveCall({ self: { mute: true, deaf: true, video: false, screen: true }, transport: "p2p" }),
    );
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
      />,
      voice,
    );

    expect(screen.getByTestId("call-status")).toHaveTextContent(/directly between you/);
    await fireEvent.press(screen.getByTestId("call-deafen"));
    expect(voice.setSelf).toHaveBeenLastCalledWith({ deaf: false, mute: false });
    expect(screen.getByTestId("call-push-to-talk")).toBeDisabled();
  });

  it("turns push to talk on and off", async () => {
    const voice = fakeVoice(liveCall());
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
      />,
      voice,
    );

    await fireEvent.press(screen.getByTestId("call-push-to-talk"));
    expect(voice.setTalking).toHaveBeenLastCalledWith(false);
    expect(screen.getByText("Stop push to talk")).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("call-push-to-talk"));
    expect(voice.setTalking).toHaveBeenLastCalledWith(true);
  });

  it("lets the user pick a microphone or camera", async () => {
    const voice = fakeVoice(liveCall());
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
      />,
      voice,
    );

    await fireEvent.press(screen.getByTestId("call-devices"));
    await fireEvent.press(await screen.findByText(`Use microphone: ${isolate("USB headset")}`));
    expect(voice.switchDevice).toHaveBeenCalledWith("microphone", "mic-1");
    await fireEvent.press(screen.getByText("Use camera: Camera 2"));
    expect(voice.switchDevice).toHaveBeenCalledWith("camera", "cam-1");
    expect(screen.queryByText(/Speakers/)).toBeNull();
  });

  it("says when there is no device to pick", async () => {
    const voice = fakeVoice(liveCall());
    (voice.listDevices as jest.Mock).mockResolvedValue([]);
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
      />,
      voice,
    );

    await fireEvent.press(screen.getByTestId("call-devices"));
    expect(
      await screen.findByText("This device has no microphone or camera the call can use."),
    ).toBeOnTheScreen();
  });

  it("lets moderators mute, deafen and move others", async () => {
    const server = fakeServer();
    server.answer("PATCH /api/v1/servers/s1/voice/members/grace", {
      status: 200,
      body: { room: "channel:lounge", participants: [] },
    });
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
        voiceChannels={voiceChannels}
      />,
      fakeVoice(liveCall()),
      server,
    );

    await fireEvent.press(screen.getByTestId("server-mute-grace"));
    await fireEvent.press(screen.getByTestId("server-deafen-grace"));
    await fireEvent.press(screen.getByTestId("move-grace"));
    await fireEvent.press(screen.getByTestId("move-grace-stage"));
    expect(screen.queryByTestId("move-grace-lounge")).toBeNull();
    await waitFor(() => {
      expect(server.requests.map((request) => request.body)).toEqual([
        { serverMute: true },
        { serverDeaf: true },
        { moveTo: "stage" },
      ]);
    });

    expect(screen.getByTestId("server-mute-sam")).toHaveTextContent("Let them speak");
    await fireEvent.press(screen.getByTestId("server-deafen-sam"));
    expect(
      await screen.findByText("That didn't work. You may no longer have the permission."),
    ).toBeOnTheScreen();
  });

  it("explains a problem it does not know", async () => {
    await render(
      <CallPanel
        roomId="channel:lounge"
        place={channelPlace}
        room={undefined}
        selfId="ada"
        nameOf={nameOf}
      />,
      fakeVoice(liveCall({ problem: "teapot", status: "failed" })),
    );

    expect(screen.getByText("Something went wrong with the call. Try again.")).toBeOnTheScreen();
    expect(screen.getByTestId("call-status")).toHaveTextContent(/Not connected/);
  });
});
