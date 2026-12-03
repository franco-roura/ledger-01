# @ledger-01/api

## 1.5.0

### Minor Changes

- [#67](https://github.com/franco-roura/ledger-01/pull/67) [`00b91ba`](https://github.com/franco-roura/ledger-01/commit/00b91bae8b71ed8f240e480d353a4c390b97ff10) Thanks [@franco-roura](https://github.com/franco-roura)! - Card statements predict the instalments still to come. Importing a line like "2/6" adds instalments 3 to 6 as predicted expenses on the card, a month apart; they count only as the card's upcoming debt (never spending or in a balance, whatever their date) and show with an hourglass in the Future view. The next statement's review lists the predictions due on it and asks which line each one was, suggesting the line for the same purchase and instalment; that line replaces the prediction. A prediction no line matches stays as upcoming debt, or can be removed with its purchase's later ones when the purchase was paid off early or refunded.

## 1.4.0

### Minor Changes

- [#61](https://github.com/franco-roura/ledger-01/pull/61) [`8a19f7d`](https://github.com/franco-roura/ledger-01/commit/8a19f7d54222f7077d7e2c53658f16097fd5a0a7) Thanks [@franco-roura](https://github.com/franco-roura)! - Repeating budgets can roll over. "Carry leftover" adds unspent money to the next period's limit, and "Carry overspend" takes going over out of it; the carry chains from the period rollover was turned on. Budget cards, the budget page and the MCP `budget_status` tool show the base amount, what carried over and the period's effective limit.

- [`2337db2`](https://github.com/franco-roura/ledger-01/commit/2337db262dee2401e62a2ca5597ff4bc4141fffe) Thanks [@franco-roura](https://github.com/franco-roura)! - Wallets have a type: cash, bank account, investment or property (assets), or credit card or loan (liabilities). Existing wallets become bank accounts. Investment and property wallets take dated valuations, which set their value without counting as income or spending. A new Net worth page shows assets, what cards and loans owe, net worth over time and the installments still to come on cards and loans, by category; the dashboard links to it. Upcoming installments include the occurrences of ending recurring rules not created yet, and still never count as spending. MCP: `list_wallets` reports each wallet's type and value, and a new `net_worth` tool. Backups now carry wallet types and valuations (version 3; older backups still restore).

## 1.3.0

### Minor Changes

- [#46](https://github.com/franco-roura/ledger-01/pull/46) [`74fc821`](https://github.com/franco-roura/ledger-01/commit/74fc821e4f7b8a54f3a5135b4191f58eaed87ee9) Thanks [@franco-roura](https://github.com/franco-roura)! - Import rules can rename the rows they match (say, a card's merchant code to "Uber"), and offer to rename the transactions imported before. Rules can be edited, and a single row can get its own name while reviewing an import.

## 1.2.0

### Minor Changes

- [#40](https://github.com/franco-roura/ledger-01/pull/40) [`951a236`](https://github.com/franco-roura/ledger-01/commit/951a236726ea7ee677c3c83bbadf661de4294b52) Thanks [@franco-roura](https://github.com/franco-roura)! - Import card statement PDFs (Itaú Visa, Uruguay) into the card's wallets, one per currency it spends in: purchases and fees become expenses, and the bank's debits for the bill, from whichever account paid it, become transfers to the card.

### Patch Changes

- [#11](https://github.com/franco-roura/ledger-01/pull/11) [`c8f1372`](https://github.com/franco-roura/ledger-01/commit/c8f1372021ca0372f6bfe47f622df49bf07b0127) Thanks [@gbarrera97](https://github.com/gbarrera97)! - Keep a budget from counting unrelated expenses when its last selected wallet or category is deleted. Choose all wallets or all expense categories explicitly, and show a warning when a budget has an empty scope.

## 1.1.0

No changes in this release.

## 1.0.1

No changes in this release.
