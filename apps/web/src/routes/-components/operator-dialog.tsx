import type { ReactNode } from "react";

import { useRef } from "react";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { cn } from "@/lib/utils";

export function OperatorDialog(props: {
  title: string;
  open: boolean;
  wide?: boolean;
  children: ReactNode;
  onClose: () => void;
}) {
  const returnFocusTarget = useRef<HTMLElement | null>(null);
  if (!props.open) {
    return null;
  }
  return (
    <Dialog open={props.open} onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent
        aria-label={props.title}
        onOpenAutoFocus={() => {
          returnFocusTarget.current =
            document.activeElement instanceof HTMLElement
              ? document.activeElement
              : null;
        }}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          returnFocusTarget.current?.focus();
        }}
        className={cn(
          "max-h-[85vh] gap-0 overflow-hidden p-0 sm:max-w-[min(calc(100vw-2rem),42rem)]",
          props.wide && "sm:max-w-[min(calc(100vw-2rem),56rem)]",
        )}
      >
        <DialogHeader className="border-b px-6 py-4">
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription className="sr-only">
            {props.title} dialog
          </DialogDescription>
        </DialogHeader>
        <div className="max-h-[calc(85vh-4rem)] min-w-0 space-y-4 overflow-y-auto p-5 sm:p-6">
          {props.children}
        </div>
      </DialogContent>
    </Dialog>
  );
}
