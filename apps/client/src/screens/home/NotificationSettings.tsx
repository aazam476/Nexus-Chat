import { getNotificationPreferences, setNotificationPreferences } from "@nexus-chat/api-client";
import { Button, Heading, Stack, Text } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { ErrorMessage } from "../../components/ErrorMessage";
import { OptionPicker } from "../../components/OptionPicker";
import { useConnection } from "../../connection/ConnectionContext";
import { useLoaded } from "../../hooks/useLoaded";
import { useDeviceNotifications } from "../../notifications/useDeviceNotifications";

/** Notifications on this device. */
function ThisDevice(): ReactNode {
  const { t } = useTranslation();
  const device = useDeviceNotifications();
  if (!device.supported) {
    return <Text tone="muted">{t("notifications.unsupported")}</Text>;
  }
  if (device.enabled === undefined) {
    return null;
  }
  return (
    <Stack gap="sm">
      <Text>{device.enabled ? t("notifications.deviceOn") : t("notifications.deviceOff")}</Text>
      <Button
        label={device.enabled ? t("notifications.turnOff") : t("notifications.turnOn")}
        variant={device.enabled ? "secondary" : "primary"}
        busy={device.busy}
        onPress={device.enabled ? device.disable : device.enable}
        testID="device-notifications"
      />
      <ErrorMessage
        message={
          device.problem === undefined ? undefined : { key: `notifications.problem.${device.problem}` }
        }
      />
    </Stack>
  );
}

/**
 * Notifications: on this device, do not disturb, and whether they show the
 * message. Pushes carry only encrypted data; the device decrypts them.
 */
export function NotificationSettings(): ReactNode {
  const { t } = useTranslation();
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("notifications.title")}</Heading>
      <Text tone="muted">{t("notifications.intro")}</Text>
      <ThisDevice />
      <Preferences />
    </Stack>
  );
}

/** Do not disturb, and whether notifications show the message. */
function Preferences(): ReactNode {
  const { t } = useTranslation();
  const { client } = useConnection();
  const preferences = useLoaded(
    async (api) => (await getNotificationPreferences({ client: api })).data,
    "notification-preferences",
  );
  const value = preferences.value;
  const save = (change: { dnd?: boolean; showPreview?: boolean }) => {
    if (client !== undefined && value !== undefined) {
      void setNotificationPreferences({ client, body: { ...value, ...change } }).then(preferences.reload);
    }
  };
  if (value === undefined) {
    return null;
  }
  const toggle = (setting: "dnd" | "showPreview", labels: [on: string, off: string]) => (
    <OptionPicker
      label={t(setting === "dnd" ? "notifications.dnd" : "notifications.preview")}
      options={[
        { value: true, label: labels[0] },
        { value: false, label: labels[1] },
      ]}
      value={value[setting]}
      onChange={(next) => {
        save({ [setting]: next });
      }}
      testID={setting === "dnd" ? "notifications-dnd" : "notifications-preview"}
    />
  );
  return (
    <>
      {toggle("dnd", [t("notifications.dndOn"), t("notifications.dndOff")])}
      {toggle("showPreview", [t("notifications.previewOn"), t("notifications.previewOff")])}
    </>
  );
}
