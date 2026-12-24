import { Button, Stack, Text } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useMuteShortcut } from "../../desktop/callShell";
import type { CallState } from "../../voice/callState";
import { useVoice } from "../../voice/VoiceContext";
import { usePushToTalk } from "./usePushToTalk";

/** The microphone, camera and screen buttons, as the user's permissions allow. */
function MediaButtons({ call }: { call: CallState }): ReactNode {
  const { t } = useTranslation();
  const voice = useVoice();
  const { self, may } = call;
  return (
    <>
      <Button
        label={self.mute ? t("voice.unmute") : t("voice.mute")}
        variant="secondary"
        disabled={!may.speak || self.deaf}
        onPress={() => void voice.setSelf({ mute: !self.mute })}
        testID="call-mute"
      />
      <Button
        label={self.deaf ? t("voice.undeafen") : t("voice.deafen")}
        variant="secondary"
        onPress={() => void voice.setSelf(self.deaf ? { deaf: false, mute: false } : { deaf: true })}
        testID="call-deafen"
      />
      {may.video ? (
        <Button
          label={self.video ? t("voice.stopCamera") : t("voice.startCamera")}
          variant="secondary"
          onPress={() => void voice.setSelf({ video: !self.video })}
          testID="call-camera"
        />
      ) : null}
      {may.screen ? (
        <Button
          label={self.screen ? t("voice.stopSharing") : t("voice.share")}
          variant="secondary"
          onPress={() => void voice.setSelf({ screen: !self.screen })}
          testID="call-screen"
        />
      ) : null}
    </>
  );
}

/**
 * The call's own controls. Each button says what it does next ("Unmute"),
 * so its state never rests on color alone.
 */
export function CallControls({ call }: { call: CallState }): ReactNode {
  const { t } = useTranslation();
  const shortcut = useMuteShortcut();
  return (
    <Stack gap="xs">
      <CallButtons call={call} />
      {shortcut === undefined ? null : (
        <Text tone="muted" testID="call-mute-shortcut">
          {t("voice.muteShortcut", { shortcut })}
        </Text>
      )}
    </Stack>
  );
}

/** The row of buttons. */
function CallButtons({ call }: { call: CallState }): ReactNode {
  const { t } = useTranslation();
  const voice = useVoice();
  const pushToTalk = usePushToTalk(voice.setTalking);
  return (
    <Stack gap="xs" direction="row">
      <MediaButtons call={call} />
      <Button
        label={pushToTalk.enabled ? t("voice.pushToTalkOff") : t("voice.pushToTalkOn")}
        accessibilityLabel={pushToTalk.enabled ? t("voice.pushToTalkOff") : t("voice.pushToTalkOnHint")}
        variant="secondary"
        disabled={!call.may.speak || call.self.mute}
        onPress={pushToTalk.toggle}
        testID="call-push-to-talk"
      />
      <Button
        label={t("voice.leave")}
        variant="danger"
        onPress={() => void voice.leave()}
        testID="call-leave"
      />
    </Stack>
  );
}
