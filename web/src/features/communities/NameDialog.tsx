import { useMutation } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kipit-labs/kipitidy/button";
import { FloatingInput } from "@kipit-labs/kipitidy/floating-input";
import {
  ResponsiveSheet,
  ResponsiveSheetContent,
  ResponsiveSheetDescription,
  ResponsiveSheetFooter,
  ResponsiveSheetHeader,
  ResponsiveSheetTitle,
  ResponsiveSheetTrigger,
} from "@kipit-labs/kipitidy/responsive-sheet";

import { errorMessage } from "@/lib/errors";
import { useFocusBack } from "@/lib/focusBack";

/**
 * Asks for a name, in a sheet on phones and a dialog on desktops: a new community or channel, or a new name for one.
 * The error stays in the dialog, next to the field; it closes once onSubmit is done.
 */
export function NameDialog({
  trigger,
  title,
  description,
  label = "",
  initial = "",
  submit,
  onSubmit,
  open: controlled,
  onOpenChange,
  children,
}: {
  /** Without one, open and onOpenChange control it, as from a menu. */
  trigger?: ReactNode;
  title: string;
  description?: string;
  label?: string;
  initial?: string;
  submit: string;
  onSubmit: (name: string) => Promise<unknown>;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  /** More fields, under the name. */
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const [own, setOwn] = useState(false);
  const open = controlled ?? own;
  const setOpen = onOpenChange ?? setOwn;
  const focusBack = useFocusBack(open);
  return (
    <ResponsiveSheet open={open} onOpenChange={setOpen}>
      {trigger && <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>}
      <ResponsiveSheetContent closeLabel={t("common.close")} onCloseAutoFocus={trigger ? undefined : focusBack}>
        <NameForm initial={initial} onSubmit={onSubmit} onDone={() => setOpen(false)} label={label || t("communities.name")} submit={submit} fields={children}>
          <ResponsiveSheetHeader>
            <ResponsiveSheetTitle>{title}</ResponsiveSheetTitle>
            {description && <ResponsiveSheetDescription>{description}</ResponsiveSheetDescription>}
          </ResponsiveSheetHeader>
        </NameForm>
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}

/** The dialog's form, new each time it opens. */
function NameForm({
  initial,
  label,
  submit,
  onSubmit,
  onDone,
  fields,
  children,
}: {
  initial: string;
  label: string;
  submit: string;
  onSubmit: (name: string) => Promise<unknown>;
  onDone: () => void;
  fields?: ReactNode;
  children: ReactNode;
}) {
  const [name, setName] = useState(initial);
  const save = useMutation({ meta: { error: false }, mutationFn: () => onSubmit(name), onSuccess: onDone });
  return (
    <form
      className="contents"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      {children}
      <div className="space-y-4 px-4">
        <FloatingInput label={label} required maxLength={100} autoFocus autoComplete="off" value={name} onChange={(e) => setName(e.target.value)} />
        {fields}
        {save.isError && (
          <p role="alert" className="text-sm text-destructive">
            {errorMessage(save.error)}
          </p>
        )}
      </div>
      <ResponsiveSheetFooter>
        <Button type="submit" loading={save.isPending}>
          {submit}
        </Button>
      </ResponsiveSheetFooter>
    </form>
  );
}
