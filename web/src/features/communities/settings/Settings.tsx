import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { DangerZone } from "@kipit-labs/kipitidy/danger-zone";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { PageHeader } from "@kipit-labs/kipitidy/page-header";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { Section } from "@kipit-labs/kipitidy/section";

import { useMe } from "@/lib/auth";
import { errorMessage } from "@/lib/errors";
import { Page } from "@/features/layout/Layout";

import { communitiesApi, isGone, keys, manages, useCommunity, type CommunityWithChannels } from "../api";
import { CommunityFailed } from "../Community";
import { ChannelSettings } from "./Channels";
import { InviteSettings } from "./Invites";
import { BanSettings, MemberSettings } from "./Members";

/**
 * A community's settings: its name, channels, members and roles, invite links and bans for its admins; leaving it for
 * its members, deleting it for its owner.
 */
export function CommunitySettings() {
  const { t } = useTranslation();
  const { community: id = "" } = useParams();
  const q = useCommunity(id);
  usePageTitle(q.data && `${t("community.settings")} · ${q.data.name}`);
  if (q.isPending)
    return (
      <Page back={`/c/${id}`}>
        <Loading />
      </Page>
    );
  if (q.isLoadingError || isGone(q.error)) return <CommunityFailed error={q.error!} name={q.data?.name} retry={() => void q.refetch()} />;
  const c = q.data;
  return (
    <Page back={`/c/${c.id}`}>
      <div className="space-y-6">
        <PageHeader title={t("community.settings")} description={c.name} />
        {manages(c.role) && (
          <>
            <General community={c} />
            <ChannelSettings community={c} />
            <MemberSettings community={c} />
            <InviteSettings community={c} />
            <BanSettings community={c} />
          </>
        )}
        <Danger community={c} />
      </div>
    </Page>
  );
}

function General({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState(c.name);
  const rename = useMutation({
    meta: { error: false },
    mutationFn: () => communitiesApi.rename(c.id, name),
    onSuccess: () => {
      toast.success(t("community.renamed"));
      void qc.invalidateQueries({ queryKey: keys.community(c.id) });
      void qc.invalidateQueries({ queryKey: keys.communities });
    },
  });
  return (
    <Section title={t("community.general")}>
      <form
        className="flex flex-col gap-2 sm:flex-row sm:items-start"
        onSubmit={(e) => {
          e.preventDefault();
          rename.mutate();
        }}
      >
        <FloatingInput
          label={t("communities.name")}
          required
          maxLength={100}
          autoComplete="off"
          className="flex-1"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
        <Button type="submit" size="field" loading={rename.isPending}>
          {t("common.save")}
        </Button>
      </form>
      {rename.isError && (
        <p role="alert" className="text-sm text-destructive">
          {errorMessage(rename.error)}
        </p>
      )}
    </Section>
  );
}

/** Leaving, for everyone but the owner; deleting, for the owner, who types the name first. */
function Danger({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const me = useMe();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const gone = () => {
    void navigate("/", { replace: true });
    qc.removeQueries({ queryKey: keys.community(c.id) });
    void qc.invalidateQueries({ queryKey: keys.communities });
  };
  const leave = useMutation({ mutationFn: () => communitiesApi.removeMember(c.id, me.id), onSuccess: gone });
  const remove = useMutation({ mutationFn: () => communitiesApi.remove(c.id), onSuccess: gone });
  if (c.role === "owner")
    return (
      <DangerZone title={t("community.dangerZone")} description={t("community.deleteDescription")}>
        <ConfirmDialog
          trigger={<Button variant="destructive">{t("community.delete")}</Button>}
          title={t("community.deleteTitle", { name: c.name })}
          description={t("community.deleteDescription")}
          confirmLabel={t("community.delete")}
          cancelLabel={t("common.cancel")}
          typeToConfirm={c.name}
          typeToConfirmLabel={t("community.typeName", { name: c.name })}
          onConfirm={() => remove.mutate()}
        />
      </DangerZone>
    );
  return (
    <DangerZone title={t("community.dangerZone")} description={t("community.leaveDescription")}>
      <ConfirmDialog
        trigger={<Button variant="destructive">{t("community.leave")}</Button>}
        title={t("community.leaveTitle", { name: c.name })}
        description={t("community.leaveDescription")}
        confirmLabel={t("community.leave")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => leave.mutate()}
      />
    </DangerZone>
  );
}
