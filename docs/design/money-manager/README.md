# Money Manager UI direction · v1

**Proposed for review.** Original screen mockups for the Money Manager web app. All figures, activity, and profile details are synthetic. These are static references, not implemented screens, and they do not change the application or its API.

![Desktop overview with monthly spending, account balances, ranked spending, and recent activity](01-overview-desktop.svg)

## Screen gallery

| Screen | Desktop | Mobile | What to review |
| --- | --- | --- | --- |
| Overview | [Desktop overview](01-overview-desktop.svg) | [Mobile overview](02-overview-mobile.svg) | Lead with spending for the selected month. Keep income and net cash flow nearby, but separate them from current account balances. |
| Transactions | [Desktop ledger](03-transactions-desktop.svg) | Design follow-up | Keep a scannable desktop table with search and filters. Use date-grouped rows on phones. List first; Calendar is a separate view, not a dashboard widget. |
| Add Transaction | [Centered draft modal](04-add-transaction-desktop.svg) | [Manual entry sheet](05-add-transaction-mobile.svg) | Amount first; keep Expense / Income / Transfer visible. Both versions are modal overlays, not separate pages. |
| Accounts | [Desktop accounts](06-accounts-desktop.svg) | Design follow-up | Show current per-account balances; selecting an account opens its activity. Internal transfers change the individual balances, not the combined total for the sample accounts. |
| Settings | [Desktop settings](07-settings-desktop.svg) | Design follow-up | Keep region, categories, and session controls distinct. INR and Asia/Kolkata are sample preferences, not new defaults. |

## Inspiration

- [Paytin mobile concept, shared as “Your Smart Money Manager”](https://in.pinterest.com/pin/997547386216184922/#imgViewer): borrow the ink-and-lime contrast, bold amount typography, and simple bottom navigation. Skip bank shortcuts such as sending money or paying bills.
- [Agibankz reference pin](https://in.pinterest.com/pin/834151162281618403/#imgViewer) and [Delibix’s original Dribbble shot](https://dribbble.com/shots/27232421-Agibankz-Web-Banking-Dashboard-Design): borrow the clear two-row desktop hierarchy, rounded cards, and restrained accent color. Replace rewards and promotional widgets with useful ledger information.
- [Realbyte Money Manager history](https://help.realbyteapps.com/hc/en-us/articles/360046150874-Home-tab) and [Monarch Reports](https://help.monarch.com/hc/en-us/articles/21846787088916-Using-Reports): use a dedicated Calendar view and let a spending category open its matching transaction list.

Reference images are linked rather than copied into the repository.

## Intended behavior, not visible in the images

- **Transactions:** Selecting a category on Overview opens Transactions with the category and period applied. Preserve filters when returning from details or closing the Add Transaction modal.
- **Cash flow vs. balances:** Transfers and opening balances are excluded from cash flow in this example. A period filter changes the spending figures, not the card explicitly labeled as the **current** account balance.
- **Entry and drafts:** “Add transaction” opens over the current page and returns focus to its launcher after dismissal. Use a centered dialog on desktop and a modal bottom sheet on mobile. Save remains reachable when the on-screen keyboard opens. Cancel or Escape leaves the original page and filters unchanged. A Transfer replaces Category with the destination account. An imported ChatGPT draft is editable and does not write to the ledger until explicitly confirmed.
- **Accessibility:** Use visible focus, semantic controls, text labels and amount signs alongside color, and readable values for all chart categories. The design images document intent; they do not validate keyboard or assistive-technology behavior.

## Review decisions

1. Does **Monthly spending** deserve the primary card, or should **Current balance** lead?
2. Is the warm off-white / charcoal / lime palette right, or should it stay closer to the current forest-green palette?
3. Do the centered desktop modal and mobile bottom sheet feel right for both quick entry and ChatGPT drafts?

After approval, the smallest implementation slice is the Overview on desktop and mobile using existing sample data. Treat the Calendar, search, and proposed settings as visual directions, not added scope for the first implementation pass.
