import type { Conversation, ServerChannel } from "@nexus-chat/api-client";
import { fireEvent, screen } from "@testing-library/react-native";

import VoiceChannelScreen from "../../app/server/[id]/voice/[channelId]";
import { isolate } from "../i18n/bidi";
import { ConversationCall } from "../screens/conversation/ConversationCall";
import { participant, room } from "../testing/fakeCall";
import { fakeServer } from "../testing/fakeServer";
import { fakeVoice, renderWithVoice as render, voiceChannels } from "../testing/fakeVoice";
import { grace } from "../testing/messengers";
import { answerServer, audienceId, bookClub, serverId } from "../testing/servers";

describe("a conversation's call", () => {
  const conversation: Conversation = {
    id: "dm",
    mlsGroupId: "group-dm",
    kind: "dm" as const,
    members: [
      { id: "ada", username: "ada", displayName: "Ada" },
      { id: "grace", username: "grace", displayName: "Grace Hopper" },
    ],
    createdAt: "2026-01-01T00:00:00Z",
  };

  it("is a link until someone calls", async () => {
    const server = fakeServer();
    server.answer("GET /api/v1/voice/rooms/conversation%3Adm", {
      status: 200,
      body: { room, participants: [] },
    });
    await render(<ConversationCall conversation={conversation} selfId="ada" />, fakeVoice(), server);

    await fireEvent.press(screen.getByTestId("conversation-call"));
    expect(screen.getByTestId("call-join")).toHaveTextContent("Start the call");
  });

  it("shows a call someone is in", async () => {
    const server = fakeServer();
    server.answer("GET /api/v1/voice/rooms/conversation%3Adm", {
      status: 200,
      body: { room, participants: [participant("grace", 1), participant("zed", 2)] },
    });
    await render(<ConversationCall conversation={conversation} selfId="ada" />, fakeVoice(), server);

    expect(
      await screen.findByText(`In the call (2): ${isolate("Grace Hopper")}, ${isolate("Someone")}`),
    ).toBeOnTheScreen();
  });
});

describe("a voice channel's screen", () => {
  it("shows the channel and its call", async () => {
    const lounge: ServerChannel = {
      ...voiceChannels[0],
      id: "lounge",
      kind: "voice",
      name: "Lounge",
      audienceId,
    } as ServerChannel;
    (globalThis as { mockSearchParams?: object }).mockSearchParams = { id: serverId, channelId: "lounge" };
    const server = fakeServer();
    answerServer(server, bookClub({ channels: [...bookClub().channels, lounge] }));
    server.answer("GET /api/v1/voice/rooms/channel%3Alounge", {
      status: 200,
      body: { room: "channel:lounge", participants: [participant(grace.id, 1)] },
    });
    await render(<VoiceChannelScreen />, fakeVoice(), server);

    expect(await screen.findByText(`${isolate("Lounge")} (voice)`)).toBeOnTheScreen();
    expect(await screen.findByText(`In the call: ${isolate(grace.displayName)}`)).toBeOnTheScreen();
  });

  it("shows a call this device cannot join yet", async () => {
    const lounge = { ...voiceChannels[0], id: "lounge", name: "Lounge" } as ServerChannel;
    (globalThis as { mockSearchParams?: object }).mockSearchParams = { id: serverId, channelId: "lounge" };
    const server = fakeServer();
    answerServer(server, bookClub({ channels: [...bookClub().channels, lounge] }));
    await render(<VoiceChannelScreen />, fakeVoice(), server);

    expect(await screen.findByText(/still setting up the channel's encryption/)).toBeOnTheScreen();
    expect(screen.queryByTestId("call-join")).toBeNull();
  });

  it("says when the channel is gone", async () => {
    (globalThis as { mockSearchParams?: object }).mockSearchParams = { id: serverId, channelId: "gone" };
    const server = fakeServer();
    answerServer(server);
    await render(<VoiceChannelScreen />, fakeVoice(), server);

    expect(await screen.findByText("This channel is gone, or you can no longer see it.")).toBeOnTheScreen();
  });
});
