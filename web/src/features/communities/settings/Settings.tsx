import { useMutation, useQueryClient } from "@tanstack/react-query";
import { Hash, Link2, Settings, UserPlus, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link, useNavigate, useParams } from "react-router";
import { toast } from "sonner";
import { Button } from "@kipit-labs/kipitidy/button";
import { ConfirmDialog } from "@kipit-labs/kipitidy/confirm-dialog";
import { Loading } from "@kipit-labs/kipitidy/loading";
import { usePageTitle } from "@kipit-labs/kipitidy/page-title";
import { SettingRow, SettingsGroup } from "@kipit-labs/kipitidy/settings-group";
import { SideTabs } from "@kipit-labs/kipitidy/side-tabs";
import { TabsContent } from "@kipit-labs/kipitidy/tabs";
import { TopBar } from "@kipit-labs/kipitidy/top-bar";

import { useMe } from "@/lib/auth";
import { useTab } from "@/lib/useTab";
import { Page } from "@/features/layout/Layout";

import { communitiesApi, isGone, keys, manages, useCommunity, type CommunityWithChannels } from "../api";
import { CommunityFailed } from "../Community";
import { InvitePeople } from "../InvitePeople";
import { NameDialog } from "../NameDialog";
import { ChannelSettings } from "./Channels";
import { InviteSettings } from "./Invites";
import { BanSettings, MemberSettings } from "./Members";

const tabs = ["general", "channels", "members", "invites"] as const;

/**
 * A community's settings. Its admins have a menu of them at the side: general, channels, members with the bans, invite
 * links; its other members only leave it.
 */
export function CommunitySettings() {
  const { t } = useTranslation();
  const { community: id = "" } = useParams();
  const q = useCommunity(id);
  const [tab, setTab] = useTab(tabs);
  usePageTitle(q.data && `${t("community.settings")}, ${q.data.name}`);
  if (q.isPending)
    return (
      <Page back={`/c/${id}`}>
        <Loading />
      </Page>
    );
  if (q.isLoadingError || isGone(q.error)) return <CommunityFailed error={q.error!} name={q.data?.name} retry={() => void q.refetch()} />;
  const c = q.data;
  const admin = manages(c.role);
  return (
    <Page
      bar={
        <TopBar
          trigger={false}
          title={t("community.settings")}
          crumbs={[{ label: c.name, link: <Link to={`/c/${c.id}`} /> }, { label: t("nav.settings") }]}
          actions={
            admin && (
              <InvitePeople community={c}>
                <Button>
                  <UserPlus data-icon="inline-start" />
                  {t("invites.people")}
                </Button>
              </InvitePeople>
            )
          }
        />
      }
    >
      {admin ? (
        <SideTabs
          label={t("community.settings")}
          value={tab}
          onValueChange={setTab}
          groups={[
            {
              tabs: [
                { value: "general", label: t("community.general"), icon: Settings },
                { value: "channels", label: t("community.channels"), icon: Hash },
                { value: "members", label: t("home.members"), icon: Users },
                { value: "invites", label: t("invites.tab"), icon: Link2 },
              ],
            },
          ]}
        >
          <TabsContent value="general" className={panel}>
            <General community={c} />
          </TabsContent>
          <TabsContent value="channels" className={panel}>
            <ChannelSettings community={c} />
          </TabsContent>
          <TabsContent value="members" className={panel}>
            <MemberSettings community={c} />
            <BanSettings community={c} />
          </TabsContent>
          <TabsContent value="invites" className={panel}>
            <InviteSettings community={c} />
          </TabsContent>
        </SideTabs>
      ) : (
        <div className={panel}>
          <General community={c} />
        </div>
      )}
    </Page>
  );
}

const panel = "max-w-2xl space-y-8";

/** The community's name, and the way out of it: leaving, for everyone but the owner; deleting, for the owner. */
function General({ community: c }: { community: CommunityWithChannels }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  return (
    <>
      <SettingsGroup>
        <SettingRow label={t("communities.name")} value={c.name}>
          {manages(c.role) && (
            <NameDialog
              trigger={<Button variant="outline">{t("community.change")}</Button>}
              title={t("community.rename")}
              initial={c.name}
              submit={t("common.save")}
              onSubmit={async (name) => {
                await communitiesApi.rename(c.id, name);
                toast.success(t("community.renamed"));
                await Promise.all([qc.invalidateQueries({ queryKey: keys.community(c.id) }), qc.invalidateQueries({ queryKey: keys.communities })]);
              }}
            />
          )}
        </SettingRow>
      </SettingsGroup>
      <SettingsGroup>
        <WayOut community={c} />
      </SettingsGroup>
    </>
  );
}

/** Leaving or deleting; the owner types the name first. */
function WayOut({ community: c }: { community: CommunityWithChannels }) {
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
      <SettingRow label={t("common.delete")} hint={t("community.deleteHint")}>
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
      </SettingRow>
    );
  return (
    <SettingRow label={t("community.leaveLabel")} hint={t("community.leaveDescription")}>
      <ConfirmDialog
        trigger={<Button variant="destructive">{t("community.leave")}</Button>}
        title={t("community.leaveTitle", { name: c.name })}
        description={t("community.leaveDescription")}
        confirmLabel={t("community.leave")}
        cancelLabel={t("common.cancel")}
        onConfirm={() => leave.mutate()}
      />
    </SettingRow>
  );
}
