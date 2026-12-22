# Tool Crib & Cutting-Tool Regrind Tracker

A free tool crib for small machine shops. It records who took which cutting tool, warns when a type falls to its minimum, logs every regrind of every numbered tool, and works out **what each cutting edge really cost**, losses and waste included.

Part of [Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/): free, open-source tools for micro and small businesses in India and the Philippines. Explainer: <https://sreenivas-sadhu-prabhakara.github.io/tool-crib-cutting-tool-regrind-tracker/>

## What it does

- **Issue and return.** Inserts and small drills go out by quantity. End mills, reamers and other tools you regrind go out one by one, by number. Every return says what came back: sharp, dull, broken or lost; or for inserts, how many were unused, part-used, finished and lost, and how many edges were really used.
- **Who has what.** Everything out, by person, longest out first. A person cannot be marked as left while tools are still out in their name.
- **Reorder alerts.** An alert comes when the pieces *ready to issue* are at or below your minimum. Pieces on order or at the grinder change it to "low, chase", so you do not buy twice. Dull tools that can still be reground are pointed out before you buy.
- **Regrind card per tool.** Dates, grinder, cost, result and the measured size after each trip. A tool cannot be sent again at its regrind limit or size limit, and cannot be issued once it is below the size limit. When a reground tool is issued, the screen gives its present size next to the new size.
- **Cost per cutting edge**, next to the cost on paper if every edge were used.
- **History.** Every line stays. A mistake is corrected by a new line with a reason. The history prints, and downloads as CSV.

## Who it's for

CNC shops, job shops and tool rooms losing money on lost, hoarded and over-ordered cutting tools.

## How the figures are worked out

| Figure | Rule |
| --- | --- |
| Ready | Unused pieces, or sharp numbered tools not below the size limit, in the crib. Not dull, not part-used, not with an operator |
| Reorder | Ready + on order + at the grinder is at or below the minimum. Buy = order-up-to level less those three |
| Low, chase | Ready is at or below the minimum, but with what is on its way it would be above |
| Cost per edge, numbered tools | (price + every grinder's charge) of all scrapped and lost tools ÷ sharp lives those tools wore out or broke in use |
| Cost per edge, inserts | Price paid for every piece started, finished, lost or missing at a count ÷ edges really used. Oldest pieces are charged first (first in, first out) |
| On paper | Last price ÷ edges per piece; for numbered tools (last price + limit × average regrind cost) ÷ (1 + limit) |
| Money lost | Price paid for lost and missing pieces, with the regrinds of a numbered tool. An insert lost when part-used is counted as lost, but its price is only in the money spent |
| Rounding | Amounts are whole paise or centavos. Only the final division is rounded, half up |

One "edge" of a numbered tool is one sharp life, however many flutes it has. The "too few to judge by" mark appears below 5 pieces; that line is this tool's own choice.

## The named rules it implements

The catalog names no regulation for this tool, and it computes nothing from one. It does show one caution, because a list of names against lost tools invites a wage deduction:

| Rule | What it says | Source, read on 22 December 2026 |
| --- | --- | --- |
| Code on Wages, 2019 (India), sections 18(2)(c) and 21 | A deduction for loss of goods expressly entrusted to an employee may not exceed the loss caused by the employee's own neglect or default, and only after a chance to show cause | Unofficial copies of [section 18](https://indiankanoon.org/doc/38150456/) and [section 21](https://indiankanoon.org/doc/92428066/). In force since 21 November 2025: [Press Information Bureau](https://www.pib.gov.in/PressReleasePage.aspx?PRID=2192463) |
| Labor Code of the Philippines (PD 442), Articles 113 to 115 as first numbered | Deductions only in listed cases; deposits for lost tools only in trades where that is recognised; nothing taken from a deposit until the employee has been heard and responsibility clearly shown | <https://lawphil.net/statutes/presdecs/pd1974/pd_442_1974.html> |

**Check current rules.** The Indian sections were read in unofficial copies, and the central and state rules under them were not checked. Later amendments and the later renumbering of the Philippine articles were not checked. The tool never works out a deduction.

## Install and run

One binary, nothing outside the Go standard library. With Go 1.25 or later:

```sh
go build -o tool-crib-cutting-tool-regrind-tracker .
./tool-crib-cutting-tool-regrind-tracker

# another port or data file
./tool-crib-cutting-tool-regrind-tracker -addr 127.0.0.1:8137 -data ~/tool-crib.json
```

Then open <http://127.0.0.1:8080/>. Checks: `gofmt -l .` (empty), `go vet ./...`, `go test ./...`.

**Your data** is the one JSON file named by `-data` (default `./tool-crib-cutting-tool-regrind-tracker-data.json`). Back it up by copying it. It holds your workers' names, what they took and what they lost, and what you pay for tools. It is not encrypted. Your own login on the computer can read it, and so can an administrator of the computer, anyone with a copy of the disk or a backup, and anyone who can open the page while the tool runs: there is no password. The tool makes no outbound network call.

If the file is damaged or edited by hand so that it no longer adds up, the tool refuses to start. It never opens a damaged file as an empty crib. Run only one copy of the tool on a data file at a time.

## Scope and accuracy

- **It knows only what is typed in.** A tool taken without an entry still shows as ready. Count the shelf now and then: missing pieces are booked as lost at what was paid for them.
- **Edges are counts, not work.** It does not record parts cut, cutting time, material or feeds. A reground edge may cut fewer parts than a new one. Do not choose a brand, or judge regrinding, on cost per edge alone.
- **Regrind and size limits are yours.** None is supplied or suggested. Take them from the tool maker or your grinder. Only one size per tool is kept, in millimetres.
- **Tools still in use are left out** of the numbered-tool figure and named beside it. Early on the figure leans high, because tools that break or go missing are finished first.
- **Tools already reground before day one** follow the regrind limit but stay out of the cost, because what was spent before is not known. Part-used inserts already in the crib on day one cannot be entered.
- **Edge counts on part-used inserts are checked loosely.** The tool checks the total against all pieces started, not each corner of each insert.
- **Both dates are kept.** "Happened on" is what the user says; "typed in at" is this computer's clock. Entries count in the order they were typed, and a correction counts in the place of the line it corrects.
- **The history is not proof against tampering.** The screen has no way to change a line, but someone who can open the file can edit it.
- **Not in it:** barcodes, purchase orders sent to suppliers, several cribs, logins, machine or job costing.

MIT licensed.
