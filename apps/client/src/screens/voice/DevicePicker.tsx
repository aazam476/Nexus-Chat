import { Button, Heading, Link, Stack, Text } from "@nexus-chat/ui";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { isolate } from "../../i18n/bidi";
import { useVoice } from "../../voice/VoiceContext";

const kinds = { audioinput: "microphone", videoinput: "camera" } as const;

/** Lets the user pick the microphone and camera the call uses, once they ask to. */
export function DevicePicker(): ReactNode {
  const { t } = useTranslation();
  const voice = useVoice();
  const [devices, setDevices] = useState<MediaDeviceInfo[] | undefined>();
  if (devices === undefined) {
    return (
      <Link
        label={t("voice.chooseDevices")}
        onPress={() => {
          void voice.listDevices().then(setDevices);
        }}
        testID="call-devices"
      />
    );
  }
  const inputs = devices.filter((device) => device.kind === "audioinput" || device.kind === "videoinput");
  return (
    <Stack gap="xs">
      <Heading level={2}>{t("voice.devices")}</Heading>
      {inputs.length === 0 ? <Text tone="muted">{t("voice.noDevices")}</Text> : null}
      {inputs.map((device, index) => {
        const kind = kinds[device.kind as keyof typeof kinds];
        const name =
          device.label === "" ? t(`voice.unnamed.${kind}`, { number: index + 1 }) : isolate(device.label);
        return (
          <Button
            key={device.deviceId}
            label={t(`voice.use.${kind}`, { name })}
            variant="secondary"
            onPress={() => void voice.switchDevice(kind, device.deviceId)}
            testID={`device-${device.deviceId}`}
          />
        );
      })}
    </Stack>
  );
}
