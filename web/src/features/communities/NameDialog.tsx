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
  children,
}: {
  trigger: ReactNode;
  title: string;
  description?: string;
  label?: string;
  initial?: string;
  submit: string;
  onSubmit: (name: string) => Promise<unknown>;
  /** More fields, under the name. */
  children?: ReactNode;
}) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [name, setName] = useState(initial);
  const save = useMutation({ meta: { error: false }, mutationFn: () => onSubmit(name), onSuccess: () => setOpen(false) });
  const onOpenChange = (next: boolean) => {
    setOpen(next);
    if (next) {
      setName(initial);
      save.reset();
    }
  };
  return (
    <ResponsiveSheet open={open} onOpenChange={onOpenChange}>
      <ResponsiveSheetTrigger asChild>{trigger}</ResponsiveSheetTrigger>
      <ResponsiveSheetContent closeLabel={t("common.close")}>
        <form
          className="contents"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate();
          }}
        >
          <ResponsiveSheetHeader>
            <ResponsiveSheetTitle>{title}</ResponsiveSheetTitle>
            {description && <ResponsiveSheetDescription>{description}</ResponsiveSheetDescription>}
          </ResponsiveSheetHeader>
          <div className="space-y-4 px-4">
            <FloatingInput
              label={label || t("communities.name")}
              required
              maxLength={100}
              autoFocus
              autoComplete="off"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            {children}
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
      </ResponsiveSheetContent>
    </ResponsiveSheet>
  );
}
