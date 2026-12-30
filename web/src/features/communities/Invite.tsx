import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link2Off, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { Button } from "@kipit-labs/kipitidy/button";
import { EmptyState } from "@kipit-labs/kipitidy/empty-state";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { Page } from "@/features/layout/Layout";
import { unreadsKey } from "@/features/messages/unreads";

import { communitiesApi, invitePreview, keys } from "./api";

/** An invite link (/i/{code}): the community it leads to, its size, and joining it, or opening it for a member. */
export function Invite() {
  const { t } = useTranslation();
  const { code = "" } = useParams();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const preview = useQuery(invitePreview(code, useMe().id));
  const join = useMutation({
    meta: { error: false },
    mutationFn: () => communitiesApi.join(code),
    onSuccess: async (c) => {
      await qc.invalidateQueries({ queryKey: keys.communities });
      void qc.invalidateQueries({ queryKey: unreadsKey });
      void navigate(`/c/${c.id}`, { replace: true });
    },
  });
  const name = preview.data?.name;
  usePageTitle(name ?? t("invite.title"));

  return (
    <Page>
      {preview.isPending ? (
        <Loading />
      ) : preview.isError ? (
        <div className="py-12">
          <h1 className="sr-only">{t("invite.title")}</h1>
          <EmptyState
            icon={Link2Off}
            title={t("invite.invalid")}
            description={errorMessage(preview.error)}
            action={
              <Button asChild variant="outline">
                <Link to="/">{t("nav.home")}</Link>
              </Button>
            }
          />
        </div>
      ) : (
        <div className="mx-auto flex max-w-sm flex-col items-center gap-4 py-12 text-center">
          <p className="text-sm text-muted-foreground">{t(preview.data.community_id ? "invite.already" : "invite.invited")}</p>
          <h1 className="font-heading text-2xl font-semibold wrap-break-word">{preview.data.name}</h1>
          <p className="flex items-center gap-1.5 text-sm text-muted-foreground">
            <Users className="size-4" aria-hidden />
            {t("invite.members", { count: preview.data.members })}
          </p>
          {preview.data.community_id ? (
            <Button asChild className="w-full">
              <Link to={`/c/${preview.data.community_id}`} replace>
                <span className="truncate">{t("community.open", { name: preview.data.name })}</span>
              </Link>
            </Button>
          ) : (
            <Button className="w-full" loading={join.isPending} onClick={() => join.mutate()}>
              {t("invite.join")}
            </Button>
          )}
          {join.isError && (
            <p role="alert" className="text-sm text-destructive">
              {errorMessage(join.error)}
            </p>
          )}
        </div>
      )}
    </Page>
  );
}
