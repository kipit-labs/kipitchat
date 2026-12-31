import { ScrollText, Users } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Navigate, Outlet, useLocation, useNavigate } from "react-router";
import { AdminGate, AuditLog } from "@kipit-labs/accounts";
import { SideTabs } from "@kipit-labs/kipitidy/side-tabs";
import { TabsContent } from "@kipit-labs/kipitidy/tabs";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { Page } from "@/features/layout/Layout";

export { Members as AdminMembers } from "@kipit-labs/accounts";

/** The audit log, its filters in the address. */
export function AdminAudit() {
  return <AuditLog search={useLocation().search} />;
}

/** The admin's pages: people, with the invites, and the audit log, in a menu at the side. They need a second factor,
 * passed within the last minutes. */
export function AdminLayout() {
  const { t } = useTranslation();
  const me = useMe();
  const { pathname } = useLocation();
  const navigate = useNavigate();
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <Page>
      <AdminGate>
        <SideTabs
          label={t("nav.admin")}
          value={pathname}
          onValueChange={(to) => void navigate(to)}
          groups={[
            {
              tabs: [
                { value: "/admin", label: t("nav.people"), icon: Users },
                { value: "/admin/audit", label: t("nav.audit"), icon: ScrollText },
              ],
            },
          ]}
        >
          <TabsContent value={pathname}>
            <Outlet />
          </TabsContent>
        </SideTabs>
      </AdminGate>
    </Page>
  );
}
