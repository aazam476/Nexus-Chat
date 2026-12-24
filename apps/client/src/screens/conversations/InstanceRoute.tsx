/**
 * A DM's screens on any instance: the route's `instance` parameter names
 * the instance hosting it, and none means the home instance's.
 */
import { Screen, Text } from "@nexus-chat/ui";
import { useLocalSearchParams } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { InstanceScope } from "../../federation/ServerScope";

/** The screen inside, with the connection of the instance the route names. */
export function InstanceRoute({ children }: { children: ReactNode }): ReactNode {
  const { t } = useTranslation();
  const { instance } = useLocalSearchParams<{ instance?: string }>();
  return (
    <InstanceScope
      domain={instance === "" ? undefined : instance}
      fallback={
        <Screen>
          <Text tone="muted">{t("conversations.loadingInstance")}</Text>
        </Screen>
      }
    >
      {children}
    </InstanceScope>
  );
}
