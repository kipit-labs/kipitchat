import { useQuery } from "@tanstack/react-query";
import { Users } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Shell, SignIn } from "@kipit-labs/accounts";
import { Button } from "@kipit-labs/kipitidy/button";
import { CardContent } from "@kipit-labs/kipitidy/card";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";

import { errorMessage } from "@/lib/errors";

import { invitePreview } from "./api";

/** An invite link opened signed out: what it leads to, then the sign-in, which comes back to the same address. */
export function SignedOutInvite({ code }: { code: string }) {
  const { t } = useTranslation();
  const [signIn, setSignIn] = useState(false);
  const preview = useQuery(invitePreview(code));
  usePageTitle(preview.data?.name ?? t("invite.title"));
  if (signIn) return <SignIn />;
  if (preview.isPending) return <Loading className="min-h-svh items-center" />;
  return (
    <Shell
      title={preview.data?.name ?? t("invite.invalid")}
      subtitle={preview.data ? t("invite.signedOut") : errorMessage(preview.error)}
    >
      <CardContent className="space-y-4">
        {preview.data && (
          <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <Users className="size-4" aria-hidden />
            {t("invite.members", { count: preview.data.members })}
          </p>
        )}
        <Button size="lg" className="h-11 w-full rounded-xl" onClick={() => setSignIn(true)}>
          {t(preview.data ? "invite.signInToJoin" : "invite.signIn")}
        </Button>
      </CardContent>
    </Shell>
  );
}
