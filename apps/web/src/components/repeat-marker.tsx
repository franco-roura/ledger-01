import type { Transaction } from "@ledger-01/api";
import { Hourglass, Repeat } from "lucide-react";
import { frequencyLabel } from "@/lib/recurrence";

/**
 * A small icon for upcoming rows that weren't entered one by one: an occurrence of a recurring
 * transaction (with its schedule as text), or an instalment predicted from a card statement.
 */
export function RepeatMarker({ transaction }: { transaction: Transaction }) {
  if (transaction.predicted) {
    const label = "Predicted instalment: replaced when its statement is imported";
    return (
      <span className="inline-flex shrink-0 items-center text-ink-soft" title={label}>
        <Hourglass strokeWidth={1.25} className="size-3.5" aria-hidden />
        <span className="sr-only">{label}</span>
      </span>
    );
  }
  if (!transaction.recurringRuleId) return null;
  const label = frequencyLabel(transaction.recurrence?.frequency) || "Repeats";
  return (
    <span className="inline-flex shrink-0 items-center text-ink-soft" title={label}>
      <Repeat strokeWidth={1.25} className="size-3.5" aria-hidden />
      <span className="sr-only">{`Repeats: ${label}`}</span>
    </span>
  );
}
