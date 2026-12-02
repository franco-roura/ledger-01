"use client";

import { Code, ConnectError } from "@connectrpc/connect";
import { useMutation, useQuery } from "@connectrpc/connect-query";
import {
  Badge,
  Button,
  Checkbox,
  FieldError,
  fault,
  Input,
  Label,
  Panel,
  Skeleton,
  ToggleGroup,
  ToggleGroupItem,
} from "@franco_roura/module-01";
import { Amount, formatMoney } from "@franco_roura/module-01/finance";
import {
  CategoryKind,
  type ImportMapping,
  type ImportRow,
  ImportService,
  type ImportStatement,
  TransactionKind,
  type Wallet,
} from "@ledger-01/api";
import { Pencil, WandSparkles } from "lucide-react";
import Link from "next/link";
import { Fragment, useEffect, useId, useRef, useState } from "react";
import { toast } from "sonner";
import { CategoryPicker } from "@/components/category-picker";
import { RuleDialog } from "@/components/rule-dialog";
import { useCategories, useCurrencies, useWallets } from "@/lib/api/hooks";
import {
  applyRule,
  byWallet,
  canChoose,
  firstMissingCategory,
  initialCategories,
  initialSelection,
  leftOutBadge,
  needsCategory,
  type ReviewView,
  reviewCounts,
  rowRelation,
  settledGroups,
  viewCounts,
  viewRows,
} from "@/lib/imports";
import { formatDay } from "@/lib/period";
import { initialPredictionPicks, type PredictionPick, PredictionsPanel } from "./predictions-panel";

const PAGE = 50;

const viewLabels: Record<ReviewView, string> = {
  all: "All",
  ticked: "Ticked",
  uncategorised: "Needs a category",
  duplicates: "Duplicates",
  "left-out": "Left out",
};

/**
 * Every row of the file read with the mapping: tick the ones to import and give each a category.
 * Duplicates (imported before, already in the wallet, or repeated in the file) and purchases
 * refunded in full (with their refund) start unticked and say what they match; discounts merged
 * into their purchase are folded into it, and rows that can't be read can't be ticked. A discount
 * for an earlier purchase lowers it and needs no category.
 *
 * Long statements stay short: chips filter the list, the "All" view folds settled rows into one
 * line per kind, rows with a category show it as a chip, and the Import bar stays pinned.
 */
export function ReviewStep({
  batchId,
  mapping,
  wallet,
  savedMapping,
  statement,
  onBack,
  onDone,
}: {
  batchId: string;
  mapping: ImportMapping;
  wallet: Wallet;
  savedMapping: boolean;
  /** Set for a card statement PDF. */
  statement?: ImportStatement;
  onBack: () => void;
  onDone: (imported: bigint) => void;
}) {
  const id = useId();
  const { minorUnits } = useCurrencies();
  const { categories } = useCategories();
  const { byId: walletsById } = useWallets();
  const q = useQuery(
    ImportService.method.previewImport,
    { batchId, mapping, limit: 0 },
    { staleTime: Number.POSITIVE_INFINITY, retry: false },
  );
  const rows = q.data?.rows ?? [];
  const [selected, setSelected] = useState<Set<number> | null>(null);
  const [picks, setPicks] = useState<Map<number, string>>(new Map());
  // Names given to single rows (a one-off transfer to a friend, say), over rules and bank text.
  const [names, setNames] = useState<Map<number, string>>(new Map());
  const [shown, setShown] = useState(PAGE);
  const [view, setView] = useState<ReviewView>("all");
  const [showSettled, setShowSettled] = useState(false);
  const [remember, setRemember] = useState(true);
  const [missing, setMissing] = useState<number | null>(null);
  const [ruleFor, setRuleFor] = useState<ImportRow | null>(null);
  const [predictionPicks, setPredictionPicks] = useState<Map<string, PredictionPick>>(new Map());
  const commit = useMutation(ImportService.method.commitImport);
  const predictions = q.data?.predictions ?? [];

  // Start from the server's suggestions once the rows arrive.
  useEffect(() => {
    if (q.data && selected === null) {
      setSelected(initialSelection(q.data.rows));
      setPicks(initialCategories(q.data.rows));
      setPredictionPicks(initialPredictionPicks(q.data.predictions));
    }
  }, [q.data, selected]);

  const sel = selected ?? new Set<number>();
  const counts = reviewCounts(rows, sel);
  const listed = viewRows(rows, view, sel, picks, showSettled);
  const chips = viewCounts(rows, sel, picks);
  const folded = view === "all" && !showSettled ? settledGroups(rows) : [];
  // Tick all / Untick all act on the rows the current view lists.
  const choosable = listed.filter(canChoose);
  // A card statement's rows are in the currency of the card wallet they import into.
  const currencyOf = (r: ImportRow) => r.currency || wallet.currency;
  const moneyOf = (r: ImportRow) => (minor: bigint) =>
    formatMoney(minor, currencyOf(r), minorUnits(currencyOf(r)), { code: false });
  const foreign = (minor: bigint, currency: string) =>
    formatMoney(minor, currency, minorUnits(currency));
  const allTicked = choosable.length > 0 && choosable.every((r) => sel.has(r.index));
  const noneTicked = choosable.every((r) => !sel.has(r.index));

  function show(next: ReviewView) {
    setView(next);
    setShown(PAGE);
  }

  function setTicks(on: boolean) {
    const next = new Set(sel);
    for (const r of choosable) {
      if (on) next.add(r.index);
      else next.delete(r.index);
    }
    setSelected(next);
  }
  const kindCategories = (kind: TransactionKind) =>
    categories.filter(
      (c) =>
        c.kind === (kind === TransactionKind.INCOME ? CategoryKind.INCOME : CategoryKind.EXPENSE),
    );
  const pickerId = (index: number) => `${id}-cat-${index}`;

  function toggle(index: number, on: boolean) {
    const next = new Set(sel);
    if (on) next.add(index);
    else next.delete(index);
    setSelected(next);
  }

  function rejectRow(index: number, message: string) {
    setMissing(index);
    // Make sure the row is listed: the current view, or else "Needs a category".
    const row = rows.find((r) => r.index === index);
    let list = listed;
    if (row && !list.includes(row)) {
      setView("uncategorised");
      list = viewRows(rows, "uncategorised", sel, picks, showSettled);
    }
    const position = list.findIndex((r) => r.index === index);
    setShown(Math.max(PAGE, position + 1));
    toast.error(message);
    // Let the row render before faulting it.
    requestAnimationFrame(() => fault(pickerId(index)));
  }

  async function submit() {
    if (counts.selected === 0) {
      toast.error("Tick at least one row to import");
      return;
    }
    const gap = firstMissingCategory(rows, sel, picks);
    if (gap) return rejectRow(gap.index, `Choose a category for row ${gap.index + 1}`);
    const chosen = rows.filter((r) => sel.has(r.index) && canChoose(r));
    // A prediction can only be replaced by a line that is imported.
    const unticked = predictions.find((p) => {
      const row = predictionPicks.get(p.id)?.row ?? -1;
      return row >= 0 && !sel.has(row);
    });
    if (unticked) {
      toast.error(`Tick the line ${unticked.note} was, or choose "Not on this statement"`);
      return;
    }
    try {
      const res = await commit.mutateAsync({
        batchId,
        mapping,
        rows: chosen.map((r) => ({
          index: r.index,
          categoryId: picks.get(r.index) ?? "",
          note: needsCategory(r) ? names.get(r.index) : undefined,
        })),
        saveMapping: remember,
        predictions: predictions.map((p) => {
          const pick = predictionPicks.get(p.id) ?? { row: -1, remove: false };
          return { id: p.id, row: pick.row, remove: pick.row < 0 && pick.remove };
        }),
      });
      onDone(res.importedCount);
    } catch (err) {
      // "rows[3].category_id: …" points at the 4th chosen row.
      if (!(err instanceof ConnectError) || err.code !== Code.InvalidArgument) return;
      const m = /^rows\[(\d+)\]/.exec(err.rawMessage);
      const row = m ? chosen[Number(m[1])] : undefined;
      if (row) {
        setMissing(row.index);
        fault(pickerId(row.index));
      }
    }
  }

  if (q.isPending || selected === null) {
    return (
      <Panel>
        <div className="flex flex-col gap-3">
          {[0, 1, 2, 3].map((i) => (
            <Skeleton key={i} className="h-12" />
          ))}
        </div>
      </Panel>
    );
  }
  if (q.isError) {
    return (
      <Panel recess className="max-w-xl">
        <div className="flex flex-col items-start gap-4">
          <p className="text-body-md text-ink">{q.error.rawMessage}</p>
          <Button variant="secondary" onClick={onBack}>
            {statement ? "Change the card's wallets" : "Change columns"}
          </Button>
        </div>
      </Panel>
    );
  }

  return (
    <div className="flex flex-col gap-6">
      {statement && (
        <p className="text-body-sm text-ink-soft">
          {statement.bankName} statement of {formatDay(statement.issuedOn)}, due{" "}
          {formatDay(statement.dueOn)}. Debits looked for in{" "}
          {mapping.payingWalletIds.length === 0
            ? "every other account"
            : mapping.payingWalletIds
                .map((id) => walletsById.get(id)?.name ?? "an account")
                .join(", ")}
          .{" "}
          <button
            type="button"
            onClick={onBack}
            className="text-signal-ink underline-offset-4 hover:underline"
          >
            Change
          </button>
        </p>
      )}
      {savedMapping && !statement && (
        <p className="text-body-sm text-ink-soft">
          Read with the columns saved for this wallet.{" "}
          <button
            type="button"
            onClick={onBack}
            className="text-signal-ink underline-offset-4 hover:underline"
          >
            Change columns
          </button>
        </p>
      )}
      <p className="text-body-sm text-ink">
        {counts.total} rows · {counts.selected} ticked
        {counts.duplicates > 0 &&
          ` · ${counts.duplicates} possible ${counts.duplicates === 1 ? "duplicate" : "duplicates"}`}
        {counts.refunded > 0 &&
          ` · ${counts.refunded} refunded ${counts.refunded === 1 ? "purchase" : "purchases"} left out`}
        {counts.merged > 0 &&
          ` · ${counts.merged} ${counts.merged === 1 ? "discount" : "discounts"} merged`}
        {counts.failed > 0 && ` · ${counts.failed} can't be imported`}
      </p>

      {predictions.length > 0 && (
        <PredictionsPanel
          predictions={predictions}
          rows={rows}
          picks={predictionPicks}
          onChange={(pid, pick) => setPredictionPicks((m) => new Map(m).set(pid, pick))}
        />
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <ToggleGroup
          type="single"
          variant="outline"
          size="sm"
          value={view}
          onValueChange={(v) => v && show(v as ReviewView)}
          aria-label="Show rows"
          className="flex-wrap"
        >
          {(Object.keys(viewLabels) as ReviewView[]).map((v) => (
            <ToggleGroupItem key={v} value={v} disabled={v !== "all" && chips[v] === 0}>
              {viewLabels[v]} <span className="tabular text-ink-soft">{chips[v]}</span>
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        <div className="flex flex-wrap items-center gap-3">
          {view === "all" && (
            <div className="flex items-center gap-2">
              <Checkbox
                id={`${id}-settled`}
                checked={showSettled}
                onCheckedChange={(v) => {
                  setShowSettled(v === true);
                  setShown(PAGE);
                }}
              />
              <Label htmlFor={`${id}-settled`} className="text-body-sm text-ink">
                Show settled rows
              </Label>
            </div>
          )}
          <Button variant="secondary" size="sm" disabled={allTicked} onClick={() => setTicks(true)}>
            Tick all
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={noneTicked}
            onClick={() => setTicks(false)}
          >
            Untick all
          </Button>
        </div>
      </div>

      <Panel bodyClassName="p-0 sm:p-0" notch="md">
        {listed.length === 0 && folded.length === 0 && (
          <p className="px-4 py-6 text-body-sm text-ink-soft sm:px-6">No rows here.</p>
        )}
        <ul className="flex flex-col">
          {(statement
            ? byWallet(listed.slice(0, shown))
            : listed.slice(0, shown).map((row) => ({ key: "", first: false, row }))
          ).map(({ key, first, row: r }) => (
            <Fragment key={r.index}>
              {first && (
                <li className="border-b border-seam/60 bg-shell-recess px-4 py-2 sm:px-6">
                  <span className="hud-sm text-ink-soft">
                    {walletsById.get(r.walletId)?.name ?? `No ${r.currency} wallet`} · {r.currency}
                  </span>
                </li>
              )}
              <li
                data-group={key || undefined}
                className="flex flex-col gap-2 border-b border-seam/60 px-4 py-3 last:border-b-0 sm:px-6"
              >
                <div className="flex items-start gap-3">
                  <Checkbox
                    aria-label={`Import row ${r.index + 1}`}
                    checked={sel.has(r.index)}
                    disabled={!canChoose(r)}
                    onCheckedChange={(v) => toggle(r.index, v === true)}
                    className="mt-0.5 shrink-0"
                  />
                  <span className="flex min-w-0 flex-1 flex-col gap-1">
                    {r.error ? (
                      <span className="truncate text-body-sm text-ink">{r.cells.join(" · ")}</span>
                    ) : (
                      <RowName
                        row={r}
                        name={names.get(r.index)}
                        editable={needsCategory(r)}
                        onChange={(v) => {
                          const next = new Map(names);
                          if (v === undefined) next.delete(r.index);
                          else next.set(r.index, v);
                          setNames(next);
                        }}
                      />
                    )}
                    <span className="flex flex-wrap items-center gap-2">
                      <span className="hud-sm text-ink-soft">
                        Row {r.index + 1}
                        {!r.error && ` · ${formatDay(r.occurredOn)}`}
                      </span>
                      {leftOutBadge(r) && <Badge variant="tint">{leftOutBadge(r)}</Badge>}
                      {r.discountsTransactionId && <Badge variant="outline">Discount</Badge>}
                      {r.payments.length > 0 && <Badge variant="outline">Card payment</Badge>}
                      {r.categorySource === "rule" && <Badge variant="outline">Rule</Badge>}
                    </span>
                    {rowRelation(r, moneyOf(r), foreign) && (
                      <span className="text-body-sm text-ink-soft">
                        {rowRelation(r, moneyOf(r), foreign)}
                      </span>
                    )}
                    {r.error && <span className="text-body-sm text-danger">{r.error}</span>}
                  </span>
                  {!r.error && (
                    <Amount
                      minor={r.kind === TransactionKind.EXPENSE ? -r.amountMinor : r.amountMinor}
                      currency={currencyOf(r)}
                      minorUnits={minorUnits(currencyOf(r))}
                      size="sm"
                      tone={r.mergedInto !== undefined ? "muted" : "auto"}
                      className="shrink-0"
                    />
                  )}
                </div>
                {needsCategory(r) && sel.has(r.index) && (
                  <div className="flex items-center gap-2 pl-8">
                    {/* Set categories show as a small chip; missing ones get the full picker. */}
                    <div
                      className={
                        picks.get(r.index) && missing !== r.index
                          ? "flex min-w-0 flex-col gap-1"
                          : "flex min-w-0 flex-1 flex-col gap-1"
                      }
                    >
                      <CategoryPicker
                        id={pickerId(r.index)}
                        compact={Boolean(picks.get(r.index)) && missing !== r.index}
                        categories={kindCategories(r.kind)}
                        walletId={r.walletId || wallet.id}
                        value={picks.get(r.index) ?? ""}
                        onChange={(v) => {
                          setPicks(new Map(picks).set(r.index, v));
                          if (missing === r.index) setMissing(null);
                        }}
                      />
                      {missing === r.index && <FieldError>Choose a category</FieldError>}
                    </div>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon-sm"
                      aria-label={`Make a rule from row ${r.index + 1}`}
                      title="Make a rule"
                      onClick={() => setRuleFor(r)}
                    >
                      <WandSparkles strokeWidth={1.25} />
                    </Button>
                  </div>
                )}
              </li>
            </Fragment>
          ))}
        </ul>
        {listed.length > shown && (
          <div className="flex justify-center p-4">
            <Button variant="secondary" size="sm" onClick={() => setShown(shown + PAGE)}>
              Show more rows
            </Button>
          </div>
        )}
        {/* Settled rows, one line per kind; each opens the chip that lists them. */}
        {folded.length > 0 && (
          <ul className="flex flex-col border-t border-seam/60 bg-shell-recess/40">
            {folded.map((g) => (
              <li key={g.kind} className="border-b border-seam/60 last:border-b-0">
                <button
                  type="button"
                  onClick={() => show(g.view)}
                  className="flex w-full items-center justify-between gap-3 px-4 py-2.5 text-left hover:bg-shell-recess sm:px-6"
                >
                  <span className="text-body-sm text-ink-soft">{g.label}</span>
                  <span className="hud-sm text-signal-ink">Show</span>
                </button>
              </li>
            ))}
          </ul>
        )}
      </Panel>

      {/* Pinned while the list scrolls, so importing never needs a trip to the end. */}
      <div className="glass sticky bottom-[calc(env(safe-area-inset-bottom)+1rem)] z-30 flex items-center justify-between gap-3 rounded-full py-2 pr-2 pl-5">
        <span className="min-w-0 truncate text-label text-ink">
          {counts.selected} ticked
          {chips.uncategorised > 0 && (
            <span className="hidden text-ink-soft sm:inline">
              {" "}
              · {chips.uncategorised} need a category
            </span>
          )}
        </span>
        <Button onClick={submit} disabled={commit.isPending} className="shrink-0">
          Import {counts.selected} {counts.selected === 1 ? "transaction" : "transactions"}
        </Button>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex items-center gap-2">
          <Checkbox
            id={`${id}-remember`}
            checked={remember}
            onCheckedChange={(v) => setRemember(v === true)}
          />
          <Label htmlFor={`${id}-remember`} className="text-body-sm text-ink">
            {statement
              ? "Remember this card's wallets and accounts"
              : `Remember these columns for ${wallet.name}`}
          </Label>
        </div>
        <Button variant="ghost" onClick={onBack}>
          {statement ? "Change the card's wallets" : "Change columns"}
        </Button>
      </div>
      <p className="text-body-sm text-ink-soft">
        Rules fill in categories and names from the note on every import.{" "}
        <Link
          href="/settings/import-rules"
          className="text-signal-ink underline-offset-4 hover:underline"
        >
          Manage rules
        </Link>
      </p>

      {ruleFor && (
        <RuleDialog
          initialPattern={ruleFor.note}
          walletId={wallet.id}
          categories={kindCategories(ruleFor.kind)}
          initialCategory={picks.get(ruleFor.index) ?? ""}
          onClose={() => setRuleFor(null)}
          // Saving refreshes the preview, which brings the rule's rename; categories picked here
          // are kept, so fill in the rows the new rule matches.
          onSaved={(rule) =>
            setPicks(
              applyRule(
                rows,
                new Map(picks).set(ruleFor.index, rule.categoryId),
                rule.pattern,
                rule.categoryId,
                ruleFor.kind,
              ),
            )
          }
        />
      )}
    </div>
  );
}

/**
 * A row's name: its own (given here), else its rule's rename, else the bank's text, which shows
 * underneath when it isn't the name. Rows that import as new transactions can be renamed in
 * place: Enter or leaving the field keeps it, Escape cancels, and clearing it goes back.
 */
function RowName({
  row,
  name,
  editable,
  onChange,
}: {
  row: ImportRow;
  name: string | undefined;
  editable: boolean;
  onChange: (name: string | undefined) => void;
}) {
  const [draft, setDraft] = useState<string | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const editing = draft !== null;
  useEffect(() => {
    if (editing) input.current?.focus();
  }, [editing]);
  const shown = name ?? (row.rename || row.note);

  if (draft !== null) {
    const done = () => {
      const v = draft.trim();
      onChange(v && v !== (row.rename || row.note) ? v : undefined);
      setDraft(null);
    };
    return (
      <Input
        ref={input}
        value={draft}
        maxLength={500}
        aria-label={`Name for row ${row.index + 1}`}
        className="h-8"
        onChange={(e) => setDraft(e.target.value)}
        onBlur={done}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            done();
          } else if (e.key === "Escape") {
            e.preventDefault();
            setDraft(null);
          }
        }}
      />
    );
  }
  return (
    <>
      <span className="flex min-w-0 items-center gap-1">
        <span className="truncate text-body-sm text-ink">{shown || "—"}</span>
        {editable && (
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            className="shrink-0"
            aria-label={`Rename row ${row.index + 1}`}
            title="Rename this row"
            onClick={() => setDraft(shown)}
          >
            <Pencil strokeWidth={1.25} />
          </Button>
        )}
      </span>
      {shown !== row.note && row.note && (
        <span className="truncate text-body-sm text-ink-soft">{row.note}</span>
      )}
    </>
  );
}
