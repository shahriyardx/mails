import { useState } from "react";
import { ConfirmDialog, IconButton, List, Skeleton, toast } from "@/components/kit";
import { useBlockedSenders, useUnblockSender } from "@/lib/api";
import { formatDateTime } from "@/lib/mail";
import { emptyBox, LoadError, rowActions } from "./parts";

/** Senders reported as spam: their new mail skips the Inbox. */
export default function BlockedSenders() {
  const list = useBlockedSenders();
  const unblock = useUnblockSender();
  const [unblocking, setUnblocking] = useState<string | null>(null);

  if (list.isError && !list.data) return <LoadError error={list.error} retry={list.refetch} />;
  const rows = list.data?.data ?? [];

  return (
    <div className="flex flex-col gap-4">
      {list.isPending ? (
        <List aria-busy="true">
          {[0, 1, 2].map((i) => (
            <li key={i} className="px-4 py-3">
              <Skeleton className="h-9" />
            </li>
          ))}
        </List>
      ) : rows.length === 0 ? (
        <div className={emptyBox}>
          <p className="text-muted-foreground">
            No one is blocked. Report spam on a message to block its sender.
          </p>
        </div>
      ) : (
        <List>
          {rows.map((row) => (
            <li
              key={row.address}
              className="group/row flex items-center gap-3 px-4 py-3 transition-colors hover:bg-box"
            >
              <div className="min-w-0 flex-1">
                <div className="truncate font-mono text-sm font-semibold">{row.address}</div>
                <div className="truncate text-xs text-muted-foreground">
                  Reported as spam ·{" "}
                  <span className="font-mono">{formatDateTime(row.created_at)}</span>
                </div>
              </div>
              <IconButton
                icon="delete"
                size="sm"
                label={`Unblock ${row.address}`}
                className={rowActions}
                onClick={() => setUnblocking(row.address)}
              />
            </li>
          ))}
        </List>
      )}

      <ConfirmDialog
        open={unblocking !== null}
        onOpenChange={(open) => !open && setUnblocking(null)}
        title="Let this sender reach the Inbox again?"
        description={unblocking}
        consequences="Their mail already in Spam stays there."
        confirmLabel="Unblock"
        destructive={false}
        onConfirm={async () => {
          if (!unblocking) return;
          await unblock.mutateAsync(unblocking);
          toast.success(`${unblocking} unblocked`);
        }}
      />
    </div>
  );
}
