import { ConversationLayout } from "@nexus-chat/ui";
import { useLocalSearchParams } from "expo-router";
import type { ReactNode } from "react";

import { InstanceRoute } from "../../src/screens/conversations/InstanceRoute";
import { messengerOf, useMessaging } from "../../src/messaging/MessagingContext";
import type { Payload } from "../../src/messaging/payload";
import { AttachmentsContext, useAttachments } from "../../src/messaging/useAttachments";
import { useConversation } from "../../src/messaging/useConversation";
import { useTimeline } from "../../src/messaging/useConversations";
import { useConversationReads } from "../../src/messaging/useReadState";
import { useReadTracking } from "../../src/messaging/useReadTracking";
import { ConversationFooter } from "../../src/screens/conversation/ConversationFooter";
import { ConversationHeader } from "../../src/screens/conversation/ConversationHeader";
import { MentionNamesContext } from "../../src/screens/conversation/MentionNames";
import { MessageList } from "../../src/screens/conversation/MessageList";
import { useComposer } from "../../src/screens/conversation/useComposer";
import { conversationModeration } from "../../src/screens/servers/useMessageModeration";

/** The screen, in the scope of the instance hosting the conversation. */
function ConversationScreenBody(): ReactNode {
  const { id } = useLocalSearchParams<{ id: string }>();
  const messenger = messengerOf(useMessaging());
  const open = useConversation(id);
  const view = useTimeline(id);
  const firstUnreadId = useReadTracking(id, view, { self: open.self, source: useConversationReads() });
  const composer = useComposer();
  const attachments = useAttachments(id);
  const send = (payload: Payload): Promise<unknown> =>
    messenger === undefined
      ? Promise.reject(new Error("messaging is not ready"))
      : messenger.send(id, payload);
  const mentionNames = { nameOfId: open.nameOfId, selfId: open.userIdOf(open.self) ?? "" };
  return (
    <AttachmentsContext value={attachments}>
      <MentionNamesContext value={mentionNames}>
        <ConversationLayout
          header={<ConversationHeader open={open} messenger={messenger} />}
          footer={
            <ConversationFooter
              typingIn={{ conversationId: id }}
              open={open}
              timeline={view?.items}
              compose={{ composer, send, attachments }}
            />
          }
        >
          <MessageList
            timeline={view?.items}
            people={{ self: open.self, nameOf: open.nameOf }}
            composer={composer}
            send={send}
            firstUnreadId={firstUnreadId}
            others={conversationModeration(id)}
          />
        </ConversationLayout>
      </MentionNamesContext>
    </AttachmentsContext>
  );
}

/** One conversation: its messages and the composer, end-to-end encrypted. */
export default function ConversationScreen(): ReactNode {
  return (
    <InstanceRoute>
      <ConversationScreenBody />
    </InstanceRoute>
  );
}
