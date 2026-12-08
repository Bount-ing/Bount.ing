# Bount.ing v3, step 2: public tenders

Status: draft v2, 2026-12-08. Builds on [SPEC.md](SPEC.md) (step 1); everything there still holds unless this file changes it.

## Intent

The list stops being security-only. Freelancers and companies alike find public calls for tenders, from small ones to those above the EU thresholds, in the same list as the bug-bounty programs, behind the same sign-in.

This step reads only sources that need no API key. Sources that need one (Himalayas for freelance jobs) come in a later step.

## Goal (success threshold)

- **G1** (step 1) is still the measure: verified sign-ups and the work-box share.
- **G3.** The list is never more than 2 hours behind its tender sources, and never shows a tender past its answer date.
- **G4.** On the day step 2 ships, the list holds at least 20,000 open tenders.

## Sources added

| Source | Read through | Kept | Terms |
|---|---|---|---|
| BOAMP (France) | `boamp-datadila.opendatasoft.com` records API | open calls for tenders (`nature = APPEL_OFFRE`), every family (under 90 k€, 90 k€ to the EU thresholds, European) and every contract type (services, supplies, works) | Licence Ouverte (Etalab, on data.gouv.fr); credit the source and the date of the data |
| TED (EU) | `api.ted.europa.eu/v3/notices/search` | open contract notices (`cn-standard`, `cn-social`) whose buyer is outside France | TED legal notice: notices "can be freely reused, for commercial or non-commercial purposes" |
| Contracts Finder (UK) | `contractsfinder.service.gov.uk` OCDS search | notices at the `tender` stage | Open Government Licence v3 |

French notices above the EU thresholds are published in both BOAMP and TED; they are read from BOAMP only, so no tender is listed twice.

Read and left out, 2026-12-08:

| Source | Why |
|---|---|
| Himalayas | needs an API key to be read reliably (without one, every caller shares one allowance); later step |
| Remotive | its API terms count displaying its jobs to collect sign-ups or email addresses as a breach |
| Arbeitnow | commercial use of the API needs a paid agreement |
| PLACSP (Spain) | robots.txt disallows the whole site, feeds included |
| Jobicy, RemoteOK | robots.txt disallows them |
| HackenProof | its terms forbid publishing its content for commercial purposes without written permission |

## Limits added

- **L6, credit.** Wherever tenders from a source are listed, the list shows that source and the date of its last read: "Source: BOAMP (DILA)", "Source: TED (Publications Office of the EU)", "Source: Contracts Finder, Open Government Licence v3". Every tender links to its notice on the source's site. The TED logo is not used.
- **L7, people.** No person's name, username or contact is stored, from any source. Buyer names are organisations and are kept.
- Step 1's rule stays: names, organisations, amounts and links are shown only once the code is confirmed; the public side carries numbers only.

## Reading

- **BOAMP.** Every hour, every open notice matching the filter, 100 per request (5,831 open on 2026-12-08, so about 60 requests). A tender closes at its answer date (`datelimitereponse`), or when it leaves the read. A later notice that cancels it closes it at once; how BOAMP links a cancellation to its notice (`annonce_lie` is the candidate) is checked on real notices before building.
- **TED.** The first read pages through every open notice (29,205 outside France on 2026-12-08, 250 per request, about 120 requests). Every hour after that, notices published since the last read. Once a day the full read runs again, and a notice it no longer returns is closed. TED's request limits are read in its developer docs before building.
- **Contracts Finder.** Every hour, notices published since the last read; once a day, the full set of open notices.
- Step 1's guards apply to all three: a failed read changes nothing, and a read under half the open missions of that source closes nothing.

## Data

- `missions.kind` gains `tender`; bug-bounty programs stay `standing_program`.
- New columns:
  - `org`: the buyer.
  - `places`: text array; BOAMP `code_departement`, TED buyer country, Contracts Finder delivery region.
  - `pay_basis`: `project` (one price for the work) or `time` (paid per unit of time).
  - `pay_unit`: `hour`, `day`, `week`, `month` or `year` when `pay_basis` is `time`; empty when it is `project`.
- The amount stays in `reward_min` and `reward_max` for every kind, with `currency`. A single amount is stored with min = max; no amount leaves both empty.
- Tenders are `pay_basis = project`. Their amount is the estimated value the notice states: from the lowest to the highest lot value when the notice has lots, the notice's total estimated value otherwise. The amount is empty when the notice states none.
- Bug-bounty programs are `pay_basis = project` (each accepted finding is paid on its own). Their amounts and labels do not change in this step.
- BOAMP: `objet` as title, `nomacheteur`, `url_avis`, `dateparution` (as `opens_at`), `datelimitereponse` (as `closes_at`), `code_departement`, `type_marche`. The estimated value is parsed from `donnees` (stated in about a third of small service notices); the parser is tested on stored real notices before shipping.
- TED: `notice-title`, buyer name, buyer country, `deadline-receipt-tender-date-lot` (earliest, as `closes_at`), `publication-date` (as `opens_at`), `estimated-value-lot`, the notice link on ted.europa.eu.
- Contracts Finder: tender title, buyer, `tenderPeriod.endDate` (as `closes_at`), `value.amount`, notice link.
- `pays_cash` is true for every tender.

## Screens

- One amount column, worded by `pay_basis`, a range when min and max differ:
  - `time`: "€400–600 / day", "$90–170 / hour", "€45k / year".
  - `project`: "€20k–50k", "€120k", "Up to €2.4M" when only a maximum is known.
  - no amount: "Value not stated" for tenders.
- `/missions` gains a kind filter (bug bounties, tenders; all by default), a pay-basis filter (per project, per time), a contract-type filter for tenders (services, supplies, works), and a "closing soon" sort. Sorting by amount compares only missions with the same `pay_basis` and `pay_unit`; with mixed rows the list sorts by newest.
- A mission past its `closes_at` is never listed or counted, for every kind.
- The landing's numbers add open tenders.
- Tender titles are shown as each source publishes them (French for BOAMP, many languages for TED); the interface stays in English.

## Not in this step

Himalayas and any source that needs an API key, alerts, matching mail, translation of tender titles.

## Tested

| Date | Row | Result |
|---|---|---|
| 2026-12-08 | Himalayas search API without a key | 124,987 jobs, 17,576 `Contractor`, 3,386 `Part Time`; 20 per page; `salaryPeriod` present (e.g. `hourly`, `annual`); salary on 10 of 20 contractor jobs |
| 2026-12-08 | BOAMP records API, open calls for tenders | 5,831 open (European 3,218, 90 k€ to thresholds 2,201, under 90 k€ 382); by type: services 2,971, works 1,534, supplies 1,324; 251 open service contracts under 90 k€, a value mentioned in 36 of 100 of these |
| 2026-12-08 | TED search API v3, open contract notices | 33,060 open, 29,205 with a buyer outside France; in IT, consulting, marketing, translation and R&D codes 2,524, and on the first 250 of those 139 state a value, median lowest lot about 1.7 M€ |
| 2026-12-08 | Contracts Finder OCDS search, tenders published 2026-11-24 to 2026-12-08 | 83, of which 22 at or under £100k |
