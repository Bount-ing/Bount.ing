# Bount.ing v3, step 1: the mission list

Status: v1, accepted 2026-12-07. Changes to this spec come from a tested row in "Tested", not from re-drafting.

## Intent

People looking for paid work find every public funded security mission in one place, and Bount.ing knows who they are, so it can bring them work later.

## Goal (success threshold)

- **G1.** Within 30 days of launch: at least 50 verified sign-ups (code typed), and at least 40 % of them tick "Send me paid work that matches me".
- **G2.** The list is never more than 2 hours behind its sources (they are read every hour).

## Limits

- **L1, the platforms.** If a platform asks for its programs to be removed, they are gone within 48 hours and the source is dropped. Only name, link, reward range, currency, scope size and asset kinds are kept. Scope details stay on the platform, and every mission links back to it.
- **L2, the hunters.** The wall costs one email address and one 6-digit code. Sign-up asks for no name, CV or phone.
- **L3.** Fewer than 10 verified sign-ups in 30 days reopens the gate for discussion; it is not kept by default.
- **L4.** No mail goes to anyone who did not tick the work box, except sign-in codes.

These limits were drafted without asking hunters or platforms. They get asked before G1 is judged.

## Sources

| Source | Read through | Kept |
|---|---|---|
| HackerOne, Bugcrowd, Intigriti, YesWeHack | `arkadiyt/bounty-targets-data` (MIT, hourly) | programs open to submissions |
| Immunefi | not read | its terms of use forbid automated access (§4) and republishing (§7) |
| Cantina | not read | robots.txt disallows its API |
| Code4rena, Sherlock | not read yet | public contest feeds; no live contest on 2026-12-07 |

YesWeHack rewards come without a currency in the mirror; they are stored as EUR. Amounts are compared as numbers across currencies (sorting and the "min" filter); there is no conversion.

## Screens

Program names, platforms, rewards per program and links are shown only once the account exists and its code is confirmed. The public page, the public API (`/api/stats`) and the code shipped to the browser carry numbers only. The data credit (bounty-targets-data, MIT) is on `/privacy`.


| Screen | Signed out | Signed in |
|---|---|---|
| `/` landing | numbers only: open programs, paying, top reward, last update; sign-up | same |
| `/missions` | the sign-in wall | the list: filters (source, pays cash, minimum reward, asset kind, search), sort by reward or newest |
| `/account` | sign-in link | email, the work box (tick or untick), sign out, delete the account in one click |
| `/privacy` | yes | yes |

`/leave` redirects to `/account`.

Sign-up, mobile first, one question per screen: email, then the code, then the work box.

## Accounts

- Sign-in by a 6-digit code typed on the same screen; nothing to click in the mail. A code lives 10 minutes, survives 5 wrong guesses, is single use, and only the newest code of an address counts. Codes are stored as an HMAC bound to the address.
- Asking for a code answers the same for any valid address, so it never tells whether an account exists. At most 3 codes per address per 15 minutes, 10 per client address per hour.
- The session is an HttpOnly, SameSite=Lax cookie that lasts 90 days; only a hash of its token is stored. Writes must be sent as JSON.
- Two separate things: the account (needed to see the list) and the **unticked** box "Send me paid work that matches me". The box records the time consent was first given, is cleared when unticked, and is the only list paid-work mail may go to.
- The legal basis is stated per purpose on `/privacy`: the account is a contract, the work box is consent. The operator's identity on `/privacy` comes from deployment settings, not from this repository.

## Data

- `missions`: one row per mission, keyed by source (`h1:`, `bc:`, `ig:`, `ywh:`). Kind is `standing_program` today; `contest` and `one_off` are reserved.
- A mission that leaves its source is closed (`closed_at`), never deleted, and reopens if it comes back.
- A source that fails to load changes nothing. A source whose new list is under half its open missions closes nothing (held), so a broken file never empties the board.
- `import_runs` logs every read of every source, with its error or hold.
- `visits`: furthest funnel step reached per visit (1 landing, 2 email, 3 code sent, 4 signed in, 5 work box answered). No IP and no free text are stored.

## Not in this step

Alerts (a paid plan, later), agent API keys, contests, one-off missions, languages other than English.

## Tested

| Date | Row | Result |
|---|---|---|
| 2026-12-07 | Import of the live mirror matches a separate count of the same files | 933 open, 616 paying (HackerOne 446/217, Bugcrowd 295/290, Intigriti 142/61, YesWeHack 50/48) |
| 2026-12-07 | `/api/missions` without a session | 401 |
| 2026-12-07 | Phone walk at 375×667 through a local proxy: landing → wall → email → wrong code ("4 tries left") → code → work box (unticked) → list → filters → account → untick → delete → wall | all steps pass, no horizontal overflow; the funnel recorded the visit at step 5 |
| 2026-12-07 | Live at bount.ing: code mail through Resend (eu-west-1), sign-in, list, deletion | the mail landed in a Gmail inbox (Updates tab) within a second; list 200 with a Secure cookie; 401 after deletion; 0 accounts left |
| 2026-12-07 | Signed out: landing, privacy page, `/api/stats` and every shipped browser file name no platform and no program; signed in: names and platforms shown | pass (phone walk + scan of the built site) |
