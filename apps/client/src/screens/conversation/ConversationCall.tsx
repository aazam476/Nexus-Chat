import type { Conversation } from "@nexus-chat/api-client";
import { Link } from "@nexus-chat/ui";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useVoiceRoom } from "../../voice/useVoiceRoom";
import { useVoice } from "../../voice/VoiceContext";
import { CallPanel } from "../voice/CallPanel";

/** A DM's or group DM's call: shown while someone is in it, or once the user asks to call. */
export function ConversationCall({
  conversation,
  selfId,
}: {
  conversation: Conversation;
  selfId: string;
}): ReactNode {
  const { t } = useTranslation();
  const { call } = useVoice();
  const [asked, setAsked] = useState(false);
  const roomId = `conversation:${conversation.id}`;
  const room = useVoiceRoom(roomId);
  const active = call?.room === roomId || (room?.participants.length ?? 0) > 0;
  if (!active && !asked) {
    return (
      <Link
        label={t("voice.callHere")}
        onPress={() => {
          setAsked(true);
        }}
        testID="conversation-call"
      />
    );
  }
  const nameOf = (userId: string): string =>
    conversation.members.find((member) => member.id === userId)?.displayName ?? t("voice.someone");
  return (
    <CallPanel
      roomId={roomId}
      place={{ kind: "conversation", conversationId: conversation.id }}
      room={room}
      selfId={selfId}
      nameOf={nameOf}
    />
  );
}
