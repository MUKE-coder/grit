package scaffold

// Asking "are you sure" the same way everywhere.
//
// ConfirmModal has been here since the beginning and takes an `open` prop,
// which means a call site needs a piece of state, a handler and a remembered
// row before it can ask anything. So call sites did not use it: revoking an
// agent key, deleting a share and removing a role each called the browser's
// confirm(), which is a grey system box with the page's URL in it, no theme,
// no focus ring and a different button order on every platform. It is also
// the one dialog in the admin that cannot say what it is about to do in the
// product's own words.
//
// This is the missing half: a promise. `if (await confirm({...}))` reads like
// the browser call it replaces, so there is no reason to reach for the browser
// call, which is the only way a sweep like this stays swept.

// adminUseConfirm emits components/ui/use-confirm.tsx.
func adminUseConfirm() string {
	return `"use client";

import { useCallback, useRef, useState } from "react";
import { createPortal } from "react-dom";

import { ConfirmModal } from "@/components/ui/confirm-modal";

export interface ConfirmRequest {
  title?: string;
  description?: string;
  confirmLabel?: string;
  cancelLabel?: string;
  danger?: boolean;
}

/**
 * useConfirm asks the question and waits for the answer.
 *
 *   const { confirm, dialog } = useConfirm();
 *   ...
 *   if (await confirm({ title: "Revoke key", danger: true })) { revoke(); }
 *   ...
 *   return <>{dialog}...</>;
 *
 * The dialog goes through a portal, so a call site inside a card, a table row
 * or a panel with its own stacking context still gets a dialog over the page
 * rather than one clipped inside its parent.
 */
export function useConfirm() {
  const [request, setRequest] = useState<ConfirmRequest | null>(null);
  const answer = useRef<((ok: boolean) => void) | null>(null);

  const confirm = useCallback((options: ConfirmRequest = {}) => {
    return new Promise<boolean>((resolve) => {
      // A second question while one is open answers the first with no, rather
      // than leaving a promise that never settles and a caller that never
      // continues.
      answer.current?.(false);
      answer.current = resolve;
      setRequest(options);
    });
  }, []);

  const settle = useCallback((ok: boolean) => {
    answer.current?.(ok);
    answer.current = null;
    setRequest(null);
  }, []);

  const dialog =
    request && typeof document !== "undefined"
      ? createPortal(
          <ConfirmModal
            open
            title={request.title}
            description={request.description}
            confirmLabel={request.confirmLabel}
            cancelLabel={request.cancelLabel}
            variant={request.danger ? "danger" : "default"}
            onConfirm={() => settle(true)}
            onCancel={() => settle(false)}
          />,
          document.body,
        )
      : null;

  return { confirm, dialog };
}
`
}
