import { Navigate, Outlet, useLocation } from "react-router";
import { AdminGate, AuditLog } from "@kipit-labs/accounts";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";
import { Page } from "@/features/layout/Layout";

export { Invites as AdminInvites, Members as AdminMembers } from "@kipit-labs/accounts";

/** The audit log, its filters in the address. */
export function AdminAudit() {
  return <AuditLog search={useLocation().search} />;
}

/** The admin's pages: people, invites and the audit log. They need a second factor, passed within the last minutes. */
export function AdminLayout() {
  const me = useMe();
  const { pathname } = useLocation();
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <Page back={pathname === "/admin" ? "/" : "/admin"}>
      <AdminGate>
        <Outlet />
      </AdminGate>
    </Page>
  );
}
