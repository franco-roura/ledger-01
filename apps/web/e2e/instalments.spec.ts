import { fileURLToPath } from "node:url";
import { expect, type Page, test } from "@playwright/test";

const email = process.env.E2E_EMAIL ?? "e2e@example.com";
const fixture = (name: string) =>
  fileURLToPath(new URL(`../../../backend/internal/importer/testdata/${name}`, import.meta.url));

async function signIn(page: Page) {
  const res = await page.request.post("/auth/dev/login", { data: { email, name: "E2E Tester" } });
  expect(res.status()).toBe(204);
}

async function rpc<T>(page: Page, method: string, data: unknown): Promise<T> {
  const res = await page.request.post(`/api/ledger.v1.${method}`, { data });
  expect(res.ok(), await res.text()).toBe(true);
  return res.json();
}

type Upcoming = { transactions?: { note: string; predicted?: boolean }[] };

/** Imports a statement on the card's import page, giving every ticked row a category. */
async function importStatement(page: Page, cardId: string, file: string, tick: number[]) {
  await page.goto(`/wallets/${cardId}/import`);
  await page.getByLabel("Statement file").setInputFiles(fixture(file));
  // The first statement asks for the card's wallets; later ones go straight to the review.
  const review = page.getByRole("button", { name: "Review rows" });
  const untick = page.getByRole("button", { name: "Untick all" });
  await expect(review.or(untick)).toBeVisible();
  if (await review.isVisible()) await review.click();
  await untick.click();
  const row = (n: number) =>
    page.getByRole("listitem").filter({ has: page.getByLabel(`Import row ${n}`) });
  for (const n of tick) {
    await page.getByLabel(`Import row ${n}`).check();
    await row(n).getByRole("combobox").click();
    await page.getByPlaceholder("Search categories…").fill("Groceries");
    await page.keyboard.press("Enter");
    await expect(row(n).getByRole("combobox")).toContainText("Groceries");
  }
}

test("a statement predicts the instalments to come, and the next one replaces them", async ({
  page,
}, info) => {
  const name = `E2E Card ${info.project.name} ${Date.now() % 100000}`;
  await signIn(page);
  const { wallet: card } = await rpc<{ wallet: { id: string } }>(
    page,
    "WalletService/CreateWallet",
    { name, currency: "UYU", type: "WALLET_TYPE_CREDIT_CARD" },
  );
  // Predicted rows are upcoming whatever their date, and nothing real is dated this late.
  const predicted = async () =>
    (
      (
        await rpc<Upcoming>(page, "TransactionService/ListUpcomingTransactions", {
          walletId: card.id,
          today: "2030-01-01",
        })
      ).transactions ?? []
    ).filter((t) => t.predicted);

  // November: the sofa's second of three instalments, and a one-off purchase.
  await importStatement(page, card.id, "instalments-nov.pdf", [1, 2]);
  await page.getByRole("button", { name: "Import 2 transactions" }).click();
  await expect(page.getByText(/^Imported 2 transactions into /)).toBeVisible();
  expect((await predicted()).map((t) => t.note)).toEqual(["MUEBLERIA SUR 3/3 (13/09/26)"]);

  // December: the review asks which line the predicted third instalment was, and suggests it.
  await importStatement(page, card.id, "instalments-dec.pdf", [1]);
  const panel = page.getByRole("region", { name: "Predicted instalments" });
  await expect(panel).toContainText("MUEBLERIA SUR 3/3 (13/09/26)");
  await expect(panel.getByRole("combobox")).toContainText("MUEBLERIA SUR 3/3");
  await page.getByRole("button", { name: "Import 1 transaction" }).click();
  await expect(page.getByText(/^Imported 1 transactions? into /)).toBeVisible();
  // The bank's line replaced the prediction: nothing is predicted any more.
  expect(await predicted()).toEqual([]);
});
