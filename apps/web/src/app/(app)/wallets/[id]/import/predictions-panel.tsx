"use client";

import {
  Checkbox,
  Label,
  Panel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@franco_roura/module-01";
import { Amount, formatMoney } from "@franco_roura/module-01/finance";
import { type ImportPrediction, type ImportRow, TransactionKind } from "@ledger-01/api";
import { useId } from "react";
import { useCurrencies, useWallets } from "@/lib/api/hooks";
import { formatDay } from "@/lib/period";

/** What the review decided for one prediction: the row it was (-1 for none), and whether to remove it. */
export type PredictionPick = { row: number; remove: boolean };

/** Starts every prediction at its suggested row, or none. */
export function initialPredictionPicks(
  predictions: ImportPrediction[],
): Map<string, PredictionPick> {
  return new Map(predictions.map((p) => [p.id, { row: p.suggestedRow, remove: false }]));
}

const NONE = "none";

/**
 * Instalments predicted by earlier statements that are due on this one. For each, pick the line
 * of this statement it was (that line replaces it), or none: it then stays as upcoming debt, or,
 * when the purchase was paid off early or refunded, goes away with its later instalments.
 */
export function PredictionsPanel({
  predictions,
  rows,
  picks,
  onChange,
}: {
  predictions: ImportPrediction[];
  rows: ImportRow[];
  picks: Map<string, PredictionPick>;
  onChange: (id: string, pick: PredictionPick) => void;
}) {
  const id = useId();
  const { minorUnits } = useCurrencies();
  const { byId: wallets } = useWallets();
  // A row stands for one prediction at most.
  const taken = new Map<number, string>();
  for (const [pid, p] of picks) if (p.row >= 0) taken.set(p.row, pid);

  return (
    <Panel serial="IMP-02 · PREDICTED" bodyClassName="p-5 pt-11 sm:p-6 sm:pt-11">
      <section aria-labelledby={`${id}-title`} className="flex flex-col gap-4">
        <div className="flex flex-col gap-1">
          <h2 id={`${id}-title`} className="font-display text-display-sm text-ink">
            Predicted instalments
          </h2>
          <p className="text-body-sm text-ink-soft">
            Earlier statements predicted these instalments. Pick the line each one was, so it isn't
            counted twice.
          </p>
        </div>
        <ul className="flex flex-col">
          {predictions.map((p) => {
            const pick = picks.get(p.id) ?? { row: -1, remove: false };
            const currency = wallets.get(p.walletId)?.currency ?? "";
            const units = minorUnits(currency);
            const options = rows.filter(
              (r) =>
                r.walletId === p.walletId &&
                r.kind === TransactionKind.EXPENSE &&
                r.error === "" &&
                (!taken.has(r.index) || taken.get(r.index) === p.id),
            );
            const fieldId = `${id}-${p.id}`;
            return (
              <li
                key={p.id}
                className="flex flex-col gap-3 border-b border-seam/60 py-3 last:border-b-0 sm:flex-row sm:items-start"
              >
                <div className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate text-label text-ink">{p.note}</span>
                  <span className="hud-sm text-ink-soft">
                    Predicted for {formatDay(p.occurredOn)}
                  </span>
                </div>
                <Amount
                  minor={-p.amountMinor}
                  currency={currency}
                  minorUnits={units}
                  code={false}
                  className="sm:pt-0.5"
                />
                <div className="flex w-full flex-col gap-2 sm:w-80">
                  <Label htmlFor={fieldId} className="sr-only">
                    Line {p.note} was
                  </Label>
                  <Select
                    value={pick.row >= 0 ? String(pick.row) : NONE}
                    onValueChange={(v) =>
                      onChange(p.id, { row: v === NONE ? -1 : Number(v), remove: false })
                    }
                  >
                    <SelectTrigger id={fieldId} className="w-full">
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value={NONE}>Not on this statement</SelectItem>
                      {options.map((r) => (
                        <SelectItem key={r.index} value={String(r.index)}>
                          {r.note} · {formatMoney(-r.amountMinor, currency, units, { code: false })}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  {pick.row < 0 && (
                    <div className="flex items-start gap-2">
                      <Checkbox
                        id={`${fieldId}-remove`}
                        checked={pick.remove}
                        onCheckedChange={(v) => onChange(p.id, { row: -1, remove: v === true })}
                      />
                      <Label htmlFor={`${fieldId}-remove`} className="text-body-sm text-ink">
                        Paid off or refunded: remove it
                        {p.laterCount > 0
                          ? ` and the ${p.laterCount} later ${p.laterCount === 1 ? "one" : "ones"}`
                          : ""}
                      </Label>
                    </div>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
        <p className="text-body-sm text-ink-soft">
          Instalments not on this statement stay as upcoming debt unless you remove them.
        </p>
      </section>
    </Panel>
  );
}
