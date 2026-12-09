# Money Manager UI direction · v2

**Design review only.** Twelve original desktop and mobile mockups cover the six core areas. All ledger entries, budgets, and profile details are synthetic. Nothing in this gallery implements a feature or changes the application or API.

![Desktop Overview with monthly spending, a budget progress bar, cash-flow trend, account balances, categories and recent activity](01-overview-desktop.svg)

## Screen gallery

| Screen | Desktop | Mobile | What changed |
| --- | --- | --- | --- |
| Overview | [Desktop](01-overview-desktop.svg) | [Mobile](02-overview-mobile.svg) | Spending stays first. A budget progress card and desktop trend add context; current balances stay separate from period totals. |
| Transactions | [Desktop](03-transactions-desktop.svg) | [Mobile](08-transactions-mobile.svg) | Search, type tabs, and filtered totals above a table on desktop or date-grouped rows on mobile. |
| Reports | [Desktop](09-reports-desktop.svg) | [Mobile](10-reports-mobile.svg) | Expense / Income switch, exact values on the selected chart point, and a path from each category back to the ledger. |
| Accounts | [Desktop](06-accounts-desktop.svg) | [Mobile](11-accounts-mobile.svg) | Combined current balance, accounts grouped by type, and activity for the selected account. |
| Settings | [Desktop](07-settings-desktop.svg) | [Mobile](12-settings-mobile.svg) | Display and region, categories, and session controls in separate sections. On mobile, the header gear opens Settings. |
| Add Transaction | [Desktop draft modal](04-add-transaction-desktop.svg) | [Mobile entry sheet](05-add-transaction-mobile.svg) | Amount-first entry and a dedicated action footer. Both remain modal overlays on the current screen. |

## Inspiration

| Reference | What we borrowed | What stays out |
| --- | --- | --- |
| [Shakuro’s personal finance dashboard](https://dribbble.com/shots/26871197-Dashboard-Design-for-Personal-Finance-Management) | Modular overview, a monthly spending-limit bar, and a cash-flow trend below the headline. | Investments, recommendations, and card or payment widgets. |
| [Growin’s Transactions page](https://dribbble.com/shots/27454716-Growin-Finance-Management-Dashboard-Transactions) | Totals above the ledger, transaction-type tabs, and a compact filter row. | Pending counts or payment states that don’t apply to this manual ledger. |
| [Nixtio’s mobile banking concept](https://dribbble.com/shots/27874976-Finance-Management-Banking-Mobile-App) | A dedicated mobile report, an Income / Expenses switch, and an exact chart value on selection. | Orange gradients, bank cards, and deposit or withdrawal commands. |
| [Paytin mobile reference](https://in.pinterest.com/pin/997547386216184922/#imgViewer) | Charcoal and lime contrast, prominent amounts, and a small bottom navigation bar. | Banking shortcuts. |
| [Agibankz pin](https://in.pinterest.com/pin/834151162281618403/#imgViewer) and [original Delibix shot](https://dribbble.com/shots/27232421-Agibankz-Web-Banking-Dashboard-Design) | Rounded panels, a clear desktop hierarchy, and a restrained accent. | Rewards and promotional tiles. |
| [Realbyte history](https://help.realbyteapps.com/hc/en-us/articles/360046150874-Home-tab) and [Monarch Reports](https://help.monarch.com/hc/en-us/articles/21846787088916-Using-Reports) | A separate Calendar view and reporting that leads back to specific transactions. | Extra navigation and chart variants in the first release. |

Reference images are linked rather than copied into the repository.

## Interaction notes

- **Overview:** The month changes the spending and cash-flow figures, not the separate current account balance. The budget row is shown only when a budget is configured. The chart compares recorded income vs. expenses, excluding internal transfers and opening balances.
- **Transactions:** Totals cover all matching entries, not just the visible page. A category drill-down passes its period and category to the ledger. Preserve list filters when closing entry/details or returning from them.
- **Reports:** Change the series with the Expense / Income control. Show exact values on pointer, touch, and keyboard focus, and provide text equivalents. Keep accessible category links and preserve selected report filters on the ledger link.
- **Accounts:** Use an explicit total across included accounts. Internal transfers between included accounts change each balance, not that combined total. Account selection opens or narrows its activity.
- **Entry:** Use a centered dialog on desktop and a bottom sheet on mobile. Restore focus to the launcher after dismissal. Keep Save reachable when the mobile keyboard is open. Transfer replaces Category with a destination account. ChatGPT drafts are editable and do not write until the user explicitly saves.
- **Accessibility:** Preserve labels and amount signs alongside color, visible focus, semantic controls, and readable chart values. Static mockups describe intent and do not validate interaction or assistive-technology behavior.

## Decisions for review

1. Keep monthly spending as the headline, with account balances separate?
2. Keep the budget and cash-flow modules visible as they become available, with the budget omitted when unset?
3. Keep Reports distinct from Overview, and Settings in the mobile header?

The first implementation slice can restyle the existing Overview using fixture data. Budgeting, filtered totals, Reports, and new navigation require their own implementation work. A design approval does not mark those features complete.
