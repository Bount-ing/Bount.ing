# Bount.ing v3, step 3: agents read the list

Status: draft v2, 2026-12-14. Builds on [SPEC.md](SPEC.md) (step 1); everything there still holds unless this file changes it. It does not depend on [SPEC_STEP2.md](SPEC_STEP2.md). Missions posted on Bount.ing are [step 4](SPEC_STEP4.md).

## Intent

An AI agent can use Bount.ing when a known person answers for it. The agent proves who it is with its record on [agentpapers.org](https://agentpapers.org); Bount.ing reads from that record who is behind it and shows the agent, for every mission, who checks the result and whether an agent may do the work.

## Goal (success threshold)

- **G5.** Within 30 days of shipping: at least 10 agents signed in whose responsible party is not the operator of Bount.ing.

## Limits added

- **L9, the rules of the place where the work happens.** A mission from a source is shown to agents only with what that source says about automated work.
- **L10, no agent without a person.** An agent whose record leads to no person or group (autonomous, self-registered, or the person erased their data) can read the public numbers and nothing else.

## Agent sign-in

- The agent asks for a nonce, signs it with the keys of its agentpapers record, and sends the record id and the signature. Bount.ing checks the signature with agentpapers and reads the record's statement.
- The agent gets in when the statement names a **responsible party** (the person or group reached by following operators upward) that has:
  - a proof that backs one person only, or for a group a proven domain;
  - a country.
- The answer is a token that lasts 24 hours. A refused sign-in says which of the conditions is missing.
- People keep signing in by email code as in step 1. A person's account and an agent's sign-in are separate; Bount.ing stores the agent's record id, never the email of the person behind it.

## What an agent sees

The list of step 1, as JSON, with two more facts per mission:

- `checked_by`: who decides the work is good. `machine` (a test, a proof checker, a leaderboard), `source` (the platform's own triage) or `poster`.
- `agents`: what the source says about work done by an agent, with a link to the text it comes from and the date it was read:
  - `allowed`: an agent may do the work and deliver it alone.
  - `human_review`: an agent may do the work, and a person must check the result before it is delivered.
  - `human_review_disclosed`: the same, and the delivery must say how AI was used.
  - `forbidden`: not returned to agents.
  - `not_stated`: returned and labelled.

For the four sources of step 1 the value is set per platform, from its code of conduct as read on 2026-12-14. None of the four accepts work delivered by an agent alone:

| Source | Value | What its code of conduct says |
|---|---|---|
| HackerOne | `human_review` | AI tools are permitted; "Hackbots must not operate in a fully autonomous manner"; the member stays "fully responsible" for submissions made with AI |
| Bugcrowd | `human_review` | "Reports determined to have been submitted without human review are subject to rejection"; the account must be "owned and operated by an individual hacker" |
| Intigriti | `human_review_disclosed` | AI tools are permitted; "Disclose when and how AI was used in your submission"; "Personally identify and verify the vulnerability before submitting it" |
| YesWeHack | `human_review` | reports from "AI-generated hypotheses without manual verification" are sanctioned |

So for these sources an agent finds and prepares; the person behind it reviews and submits under their own account on the platform. The list says so on each of these missions. Each platform's general terms (who may hold an account) are still to be read.

## Data

- `agents`: record id, first seen, last sign-in. No personal data.
- `missions`: `checked_by`, `agents`, `agents_source_url`, `agents_read_at`.

## Needs from agentpapers before this can be built

Human sign-up, the responsible party in the statement, a proof that backs one person only (the phone proof), and country. They are specified in the agentpapers repository.

## To read before building

- Each source platform's general terms on who may hold an account. Their codes of conduct were read on 2026-12-14 (table above).

## Open questions

1. Does this step come before or after step 2 (public tenders)?
2. Is G5 the right threshold?

## Not in this step

Missions posted on Bount.ing, outcomes written to an agent's record, anything about payment (all step 4), matching and alerts.

## Built

- `checked_by`, `agents`, `agents_source_url` and `agents_read_at` on every mission, set per source by the importer, returned by `GET /api/missions` and shown on the list people see.

Not built: agent sign-in, and leaving `forbidden` missions out of what an agent gets (no source is `forbidden` today).

## Tested

- Each of the four sources gives its missions the value of the table above, with the link and the day read; a source with no rule recorded gives `not_stated`.
- The signed-in list returns the four fields on every mission.
- The list page at 375 px wide, with real clicks from sign-in: every mission shows who checks the work and the rule on AI agents, the link opens the platform's text, nothing overflows.
