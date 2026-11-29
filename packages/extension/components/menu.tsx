import { cx } from "@/lib/format";
import { useEffect, useRef, useState } from "react";
import { Icon } from "./kit";

/**
 * A small dropdown: a trigger and a list of actions. Closes on a pick, a
 * click elsewhere, or Escape, like the mailbox picker.
 */

export interface MenuItem {
  icon: string;
  label: string;
  /** Shows a check: the item is the current choice. */
  current?: boolean;
  onSelect: () => void;
}

export function Menu({
  trigger,
  items,
  align = "right",
}: {
  trigger: (props: { open: boolean; toggle: () => void }) => React.ReactNode;
  items: MenuItem[];
  align?: "left" | "right";
}) {
  const [open, setOpen] = useState(false);
  const wrapper = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const away = (event: MouseEvent) => {
      if (!wrapper.current?.contains(event.target as Node)) setOpen(false);
    };
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false);
    };
    document.addEventListener("mousedown", away);
    document.addEventListener("keydown", dismiss);
    return () => {
      document.removeEventListener("mousedown", away);
      document.removeEventListener("keydown", dismiss);
    };
  }, [open]);

  return (
    <div ref={wrapper} className="relative">
      {trigger({ open, toggle: () => setOpen(!open) })}
      {open ? (
        <div
          role="menu"
          className={cx(
            "absolute top-[calc(100%+4px)] z-40 w-[200px] animate-fade-in rounded-xl border border-border bg-surface-high p-1 shadow-[0_12px_32px_var(--shadow)]",
            align === "right" ? "right-0" : "left-0",
          )}
        >
          {items.map((item) => (
            <button
              key={item.label}
              type="button"
              role="menuitem"
              onClick={() => {
                setOpen(false);
                item.onSelect();
              }}
              className={cx(
                "flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-left text-[13px] transition-colors",
                item.current
                  ? "bg-selected text-foreground"
                  : "text-soft-foreground hover:bg-tonal hover:text-foreground",
              )}
            >
              <Icon name={item.icon} size={18} className="text-muted-foreground" />
              <span className="min-w-0 flex-1 truncate">{item.label}</span>
              {item.current ? <Icon name="check" size={16} className="text-accent" /> : null}
            </button>
          ))}
        </div>
      ) : null}
    </div>
  );
}
