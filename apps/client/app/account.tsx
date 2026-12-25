import { Heading, Link, Screen, Stack } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { HttpsWarning } from "../src/components/HttpsWarning";
import { DeletionSection } from "../src/screens/account/DeletionSection";
import { ExportSection } from "../src/screens/account/ExportSection";

/** The user's data: taking a copy, and deleting the account. */
export default function AccountScreen(): ReactNode {
  const { t } = useTranslation();
  return (
    <Screen>
      <HttpsWarning />
      <Stack gap="sm">
        <Link
          label={t("account.back")}
          onPress={() => {
            router.back();
          }}
          testID="account-back"
        />
        <Heading>{t("account.title")}</Heading>
      </Stack>
      <ExportSection />
      <DeletionSection />
    </Screen>
  );
}
