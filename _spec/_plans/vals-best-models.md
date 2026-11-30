# Best model per harness, ranked by Vals AI

Spec: `_spec/internal/vals/best-models.puml`. Wireframe: `_spec/internal/choiceui/wireframe.puml` (MODEL ROW BEST-MODEL LIST).

## Goal

Each harness names the best model its providers offer, so reviews and the run card stop falling back to an account default.

## Decisions (operator, 2026-11-30)

| Fork | Decision |
|---|---|
| Source | `https://www.vals.ai/llms-full.txt` only; Vals has no leaderboard API. "a good cheap initial search … 50%+ of cases" |
| Boards | Terminal-Bench and the Vals Index, ranked separately, never blended |
| Refresh | At runtime, at most once a day, with a conditional GET |
| Offline | The last fetched copy, else the tracked snapshot `internal/vals/llms-full.txt` |
| Snapshot refresh | `mise run build --vals`, landed by PR before `deploy --cli` |
| Applies to | Dashboard reviews (Terminal-Bench, else the Vals Index) and a list on the model row's API keys and plan cells |
| Harnesses | claudecode → anthropic, codex → openai, opencode → detected providers; hermes and cursor excluded |

## Phases

- [x] `internal/vals`: parse the feed, pick per board, daily cache, embedded snapshot.
- [x] Reviews: `proveo schedule review` pins the pick; the hidden `--model` flag overrides it.
- [x] `mise run build --vals` refreshes the snapshot (`fleet -vals`).
- [x] Model row: the radio list `More.Radio` on the API keys and plan cells; the chosen entry sets `--model`.
- [x] `PROVEO_VALS=off` registered in `internal/envreg`.

## Known gaps (follow-up ticket drafts)

- hermes and cursor have no remote-model path, so they get no pick.
- Vals ids can differ from provider ids: `deepseek-v4.1-flash-1017` is not a models.dev id. opencode would reject it.
- A provider outside both boards' top 10 (z.ai, xAI, Mistral today) gets no pick. A later pass could read a board's full list.
- The dashboard's review start card does not name the model it will pin.
- [Unverified] Vals publishes no terms page; `robots.txt` allows the feed.
