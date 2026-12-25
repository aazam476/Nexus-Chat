import { Link } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

/** The way to the user's data: the export and account deletion. */
export function AccountLink(): ReactNode {
  const { t } = useTranslation();
  return (
    <Link
      label={t("home.account")}
      onPress={() => {
        router.push("/account");
      }}
      testID="go-account"
    />
  );
}

/** The way into the Admin panel, shown only to instance admins. */
export function AdminLink({ admin }: { admin: boolean }): ReactNode {
  const { t } = useTranslation();
  if (!admin) {
    return null;
  }
  return (
    <Link
      label={t("home.admin")}
      onPress={() => {
        router.push("/admin");
      }}
      testID="go-admin"
    />
  );
}
