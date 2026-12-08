# Bount.ing v3, step 2: freelance jobs and small public tenders

Status: draft, 2026-12-08. Builds on [SPEC.md](SPEC.md) (step 1); everything there still holds unless this file changes it.

## Intent

The list stops being security-only. Someone looking for paid work also finds freelance and contract jobs, and small public tenders a freelancer or a small firm can answer, in the same list, behind the same sign-in.

## Goal (success threshold)

- **G1** (step 1) is still the measure: verified sign-ups and the work-box share.
- **G3.** The list is never more than 2 hours behind Himalayas or BOAMP, and never shows a job past its expiry date or a tender past its answer date.
- **G4.** On the day step 2 ships, the list holds at least 5,000 open jobs and at least 150 open tenders.

## Sources added

| Source | Read through | Kept | Terms |
|---|---|---|---|
| Himalayas | `himalayas.app/jobs/api/search?employment_type=Contractor`, with an API key from deployment settings | contractor jobs | API terms §113: allowed on our own board, commercial use included; conditions in L5 |
| BOAMP | `boamp-datadila.opendatasoft.com` records API | open calls for tenders (`nature = APPEL_OFFRE`), service contracts, under 90 k€ (`famille = MAPA`) | Licence Ouverte (Etalab, on data.gouv.fr); credit the source and the date of the data |

Read and left out, 2026-12-08:

| Source | Why |
|---|---|
| Remotive | its API terms count displaying its jobs to collect sign-ups or email addresses as a breach |
| Arbeitnow | commercial use of the API needs a paid agreement |
| PLACSP (Spain) | robots.txt disallows the whole site, feeds included |
| Jobicy, RemoteOK | robots.txt disallows them |
| HackenProof | its terms forbid publishing its content for commercial purposes without written permission |
| TED (EU), Contracts Finder (UK) | reuse allowed (TED legal notice; Open Government Licence v3). Not in this step: TED lots are above the EU thresholds (median lowest lot about 1.7 M€ in a sample of the IT and consulting codes), and the UK adds few small tenders |

## Limits added

- **L5, Himalayas.** Every Himalayas job shows "Source: Himalayas" with a link to himalayas.app wherever it is listed. Its Apply link is the API's `applicationLink`, never the employer's or an ATS link. Jobs are never passed on: no feed out, no export, no `JobPosting` structured data, and `/missions` is not indexed. A job is closed at its `expiryDate`. The API key stays on the server.
- **L6, BOAMP.** The list shows "Source: BOAMP (DILA), data of <date of the last read>" wherever BOAMP tenders are listed. Every tender links to its notice on boamp.fr.
- **L7, people.** No person's name, username or contact is stored, from any source. The employer name (Himalayas `companyName`) and the buyer name (BOAMP `nomacheteur`) are organisations and are kept.
- Step 1's rule stays: names, organisations, rewards and links are shown only once the code is confirmed; the public side carries numbers only.

## Reading

- **Himalayas.** Search returns 20 jobs per page; whether it is ordered newest first is checked before building (the hourly read below depends on it). The first read pages through all contractor jobs (about 880 pages on 2026-12-08), at most 60 requests a minute. Every hour after that, pages are read until a page holds only jobs already stored. Once a week the full read runs again, and a job it no longer returns is closed. Budget, estimated: the weekly full read (about 880) plus the hourly pages, against the key's 10,000 a day; `import_runs` logs the count so the estimate is replaced by a measure.
- **BOAMP.** Every hour, every open notice matching the filter, 100 per request (251 on 2026-12-08, so 3 requests). A tender closes at its answer date (`datelimitereponse`), or when it leaves the read. A later notice that cancels it closes it at once; how BOAMP links a cancellation to its notice (`annonce_lie` is the candidate) is checked on real notices before building.
- Step 1's guards apply to both: a failed read changes nothing, and a read under half the open missions of that source closes nothing.

## Data

- `missions.kind` gains `job` and `tender`; bug-bounty programs stay `standing_program`.
- New columns: `org` (employer or buyer), `places` (text array: Himalayas `locationRestrictions`, BOAMP `code_departement`), `pay_period` (`total`, `hour`, `day`, `week`, `month`, `year`; `total` for programs and tenders).
- Himalayas: title, `companyName`, `applicationLink`, `minSalary` / `maxSalary` / `currency` / `salaryPeriod` when given (about half the jobs), `locationRestrictions`, `pubDate` (as `opens_at`), `expiryDate` (as `closes_at`). The description is not stored.
- BOAMP: `objet` as title, `nomacheteur`, `url_avis`, `dateparution` (as `opens_at`), `datelimitereponse` (as `closes_at`), `code_departement`. The estimated value is kept only when the notice states it (about a third of them); it is parsed from `donnees`, with a test on stored real notices before shipping.
- `pays_cash` is true for every job and tender.

## Screens

- `/missions` gains a kind filter (bug bounties, jobs, tenders; all by default) and a "closing soon" sort. Sorting by reward applies within one kind and one pay period; across kinds the list sorts by newest.
- A mission past its `closes_at` is never listed or counted, for every kind.
- The landing's numbers add open jobs and open tenders.
- Tender titles are shown as BOAMP publishes them, in French; the interface stays in English.

## Not in this step

TED, Contracts Finder, part-time and fixed-term jobs, tenders of 90 k€ and above, alerts, matching mail.

## Open questions

1. Should Himalayas `Part Time` and `Temporary` jobs come in too? They are not all freelance work.
2. Should BOAMP tenders from 90 k€ to the EU thresholds (2,201 open on 2026-12-08, all kinds of contract) come in, or only the small ones?
3. Jobs show a salary or rate, tenders an estimated value, programs a reward. Is one "reward" column enough on the list, or does each kind need its own label?

## Tested

| Date | Row | Result |
|---|---|---|
| 2026-12-08 | Himalayas search API without a key | 124,987 jobs, 17,576 `Contractor`, 3,386 `Part Time`; 20 per page; `salaryPeriod` present (e.g. `hourly`, `annual`); salary on 10 of 20 contractor jobs |
| 2026-12-08 | BOAMP records API, open calls for tenders | 5,831 open (European 3,218, 90 k€ to thresholds 2,201, under 90 k€ 382); 251 open service contracts under 90 k€; a value mentioned in 36 of 100 of these |
| 2026-12-08 | TED search API v3, open notices in IT, consulting, marketing, translation and R&D codes | 2,524 open; on the first 250, 139 state a value, median lowest lot about 1.7 M€ |
| 2026-12-08 | Contracts Finder OCDS search, tenders published 2026-11-24 to 2026-12-08 | 83, of which 22 at or under £100k |
