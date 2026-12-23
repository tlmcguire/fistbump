# 66. Scam and sketchy-gig red flags

**Wave:** unsequenced (promoted from the Trust & safety backlog) · **Effort:** S · **Status:** shipped on `feat/posting-red-flags`
**Depends on:** nothing. Shares one mechanism for the two Trust & safety backlog ideas (sketchy "AI trainer" gigs, user-reported, and scam-posting heuristics).

## Goal
Warn before someone applies to a posting that shows the usual signs of a scam, or that is an "AI training" rating gig worth a closer look. Deterministic phrases and patterns, no model, no network. Every warning names its reason and quotes the words that raised it, nothing is hidden or removed, and the wording is "check", never "this is a scam".

## Signs
| Code | Kind | Raised by |
| --- | --- | --- |
| `upfront_payment` | scam | a training/starter-kit/registration fee with an amount, "you must pay", deposit-a-check and send-back, gift cards. Not when the employer says it covers or reimburses the cost. |
| `sensitive_info` | scam | SSN, bank or card details, a copy of a passport or licence. Not in E-Verify/I-9 notices, after-offer onboarding or direct-deposit text, or "we will never ask". |
| `chat_interview` | scam | interviews or contact over Telegram, WhatsApp, Signal, Wickr, Hangouts, Kik; a chat-app handle |
| `no_interview` | scam | "no interview required", "hired on the spot", "guaranteed job" |
| `pay_bait` | scam | pay only as a ceiling ("earn up to $45/hr"), or a weekly sum tied to "from home"; not when the posting states a floor |
| `free_mail` | scam | a contact address at a free mail provider, unless the listing is that provider's own site |
| `ai_training` | gig | AI trainer/tutor/rater titles, rating chatbot or model responses, RLHF, data annotation |
| `disturbing_content` | gig | explicit, graphic or offensive content to rate; only alongside `ai_training` |

Checked against the 50 real postings recorded for item 63: none flagged.

## Where it shows
- Search results: `red_flags` on each posting. A row shows "Check before applying" (any scam sign, warning colours) or "AI training gig" (neutral); the tooltip lists each reason with its quote.
- Find's detail pane and the Job page: a note listing the reasons and quotes, with one line of advice.
- `GET /v1/jobs/{id}` carries `red_flags` too; it is read-only and not stored, so better rules apply to saved jobs at once.

## Acceptance
- [x] Every flag quotes the posting and is produced without a network or model call.
- [x] Ordinary postings, including E-Verify, onboarding and "we never charge" text, raise nothing.
- [x] Readable in the warning and neutral tones of every theme; labels and advice are translated (es/fr/de).
