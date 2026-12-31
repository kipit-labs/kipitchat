import { useRef, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@kipit-labs/kipitidy/alert-dialog";
import { Button } from "@kipit-labs/kipitidy/button";

import { useFocusBack } from "@/lib/focusBack";

/** Asks before what a row's menu does. Cancelled, the focus goes back to the menu's button; done, to the lists, as the
 * row or its menu goes. */
export function AskFirst({
  open,
  onClose,
  title,
  description,
  submit,
  destructive = true,
  onConfirm,
  lists,
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  description: string;
  submit: string;
  destructive?: boolean;
  onConfirm: () => void;
  lists: RefObject<HTMLElement | null>;
}) {
  const { t } = useTranslation();
  const focusBack = useFocusBack(open);
  const done = useRef(false);
  return (
    <AlertDialog open={open} onOpenChange={(next) => !next && onClose()}>
      <AlertDialogContent
        onCloseAutoFocus={(e) => {
          if (!done.current) return focusBack(e);
          done.current = false;
          e.preventDefault();
          lists.current?.focus();
        }}
      >
        <AlertDialogHeader>
          <AlertDialogTitle>{title}</AlertDialogTitle>
          <AlertDialogDescription>{description}</AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>{t("common.cancel")}</AlertDialogCancel>
          <Button
            variant={destructive ? "destructive" : "default"}
            onClick={() => {
              done.current = true;
              onConfirm();
              onClose();
            }}
          >
            {submit}
          </Button>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
