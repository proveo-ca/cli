# Model benchmark sources

The selected memory-range presets, read 2026-11-20 → 2026-11-21, re-sourced from Vals on 2026-11-30. Each preset's
chart bar is Vals' score where Vals runs the base model (V), else the official base model's published score; the
abliterated builds publish none.

## Colour legend

| Colour | Range | Hex |
|---|---|---|
| 🟪 | pico, 6–8 GB | #8b5cf6 |
| 🟦 | nano, 8–24 GB | #0a84ff |
| 🟩 | mini, 24–96 GB | #22c55e |
| 🟧 | small, 96–256 GB (its presets also serve larger hosts) | #f59e0b |
| 🟨 | medium, 256–512 GB (reference, no preset) | #eab308 |
| 🟥 | large, 512 GB+ (reference, no preset) | #ef4444 |

## Cards

| Range | Preset (origin) | Official card |
|---|---|---|
| small | Ripple-65B Preview (non-CN) | https://huggingface.co/ricursiveAI/Ripple-65B-Preview |
| small | Qwen3.8-Flash-Next (CN) | https://huggingface.co/Qwen/Qwen3.8-Flash-Next |
| mini | Inkling 2 Mini (non-CN) | https://huggingface.co/thinkingmachines/Inkling-2-Mini |
| mini | Qwen 3.8 27B (CN) | https://huggingface.co/Qwen/Qwen3.8-27B |
| nano | Nemotron 3.5 Bolt E4B (non-CN) | https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Bolt-E4B-BF16 |
| nano | MiMo-V2.6-Distill-Qwen-9B (CN) | https://huggingface.co/XiaomiMiMo/MiMo-V2.6-Distill-Qwen-9B |
| pico | LFM3-1.7B (non-CN) | https://huggingface.co/LiquidAI/LFM3-1.7B |
| pico | MiniCPM5-2B (CN) | https://huggingface.co/openbmb/MiniCPM5-2B |

## Vals coverage (VALS RE-SOURCE, 2026-11-30)

Read on 2026-11-30 from vals.ai: the model registry in the site's `constants` script bundle (341 model ids) and all 69
board pages. Every model key on the 69 boards resolves in that registry, except 3 retired 2024 models. Vals publishes no
API or export; the scores sit in each page's `astro-island` props. The comparison page takes registry ids without the
provider prefix, e.g. https://www.vals.ai/comparison?m=inkling-mini-1117,claude-sonnet-5-5,claude-haiku-5-5.

| Preset or reference | Vals model id (page slug) | Boards with a score | Chart use |
|---|---|---|---|
| Inkling 2 Mini | thinkingmachines/inkling-mini-1117 (thinkingmachines_inkling-2-mini) | 25 boards, incl. TB 4.0 6.57, Vals Index 44.03, SWE-bench Multimodal 37.92; no SWE-bench Verified | TB 4.0 V |
| Qwen 3.8 27B | alibaba/qwen3.8-27b | 23 boards, incl. SWE-bench Verified 86.0, LiveCodeBench 84.00, GPQA Diamond 88.89; no TB 4.0 | SWE-bench Verified V |
| LFM3-1.7B, MiniCPM5-2B, Bolt E4B, MiMo-V2.6-Distill-Qwen-9B, Ripple-65B Preview, Qwen3.8-Flash-Next | none (absent from the registry) | none | card bars stay |
| Gemini 3.8 Flash | google/gemini-3.8-flash | TB 4.0 19.70, SWE-bench Verified 80.0 | TB 4.0 V, SWE-bench Verified V |
| DeepSeek V4.1 Flash | deepseek/deepseek-v4.1-flash | TB 4.0 19.70; snapshot deepseek-v4.1-flash-1017: TB 4.0 31.82 | TB 4.0 V |
| Claude Opus 5.5 | anthropic/claude-opus-5-5 | TB 4.0 65.15 | TB 4.0 V |
| Kimi K3 | kimi/kimi-k3 | TB 4.0 17.17, SWE-bench Verified 93.4 | TB 4.0 V, SWE-bench Verified V |

Vals ran Inkling 2 Mini through Thinking Machines' Tinker API and Qwen 3.8 27B's SWE-bench Verified run through
Alibaba's API.
[Inference] Both APIs serve the weights on the preset cards, because Vals labels them "Inkling 2 Mini" and "Qwen 3.8 27B"
and marks both open-weight. A model page lists only the newest version of each board family it has.

Boards (read 2026-11-30):

| Board | As of | Harness | Tasks |
|---|---|---|---|
| Terminal-Bench 4.0 https://vals.ai/benchmarks/terminal-bench-4 | 2026-11-19 | mini-swe-agent, avg@3 | 66, none shared with 2.1 |
| SWE-bench Verified https://vals.ai/benchmarks/swebench | 2026-09-01 | bash-only agent | 500 |

Vals runs no instruction-following board: 0 of the 69 board pages name IFBench, IFEval or instruction following.

### Terminal-Bench 4.0 (agentic chart since 2026-11-30)

| Preset | TB 4.0 | Source |
|---|---|---|
| Inkling 2 Mini | 6.57 | Vals; its card reports 5.6 (mini-swe-agent v2.4.6) |
| Qwen 3.8 27B | 5.6 † | Inkling 2 Mini card (Thinking Machines' run); not on Vals' TB 4.0 board |
| Qwen3.8-Flash-Next | 20.71 † | Nemotron 3.5 Super card, row "Terminal Bench 4 [offline]" (NVIDIA's run) |
| LFM3-1.7B, MiniCPM5-2B, Bolt E4B, MiMo 9B, Ripple-65B | none | no TB 4.0 row on any card, not on Vals |

TB 4.0 SWITCH (2026-11-30): owner: "Switch to TB 4.0". terminal-bench-4.mermaid replaces terminal-bench-2.1.mermaid.
The chart scores 3/8 presets. The section "TB 4.0 SWITCH (2026-11-30): what TB 2.1 dropped" records the replaced numbers.

## Cloud-class references (Terminal-Bench 4.0 chart; SWE-bench Verified for two)

Picked by memory class first (owner: "Ignore their semantics, guide yourself by mem requirements"), then by Vals'
Terminal-Bench 2.1 board, the one source that then scored all four with one harness. Closed models are sized from
community estimates at FP8 (~1 byte/param), the same convention for Gemini, Opus and Luna. These vendors publish no
SWE-bench Verified or IFBench scores.
VALS RE-SOURCE (2026-11-30): Vals' SWE-bench Verified board scores Gemini 3.8 Flash and Kimi K3, so both join that chart.
DeepSeek V4.1 Flash (released 2026-09-10) and Claude Opus 5.5 (2026-09-22) post-date the board's 2026-09-01 update.
The IFBench chart carries no references.
TB 4.0 SWITCH (2026-11-30): the four references carry over, scored on Vals' TB 4.0 board (mini-swe-agent).
On TB 4.0, GLM-5.3-Flash (37.37) outscores DeepSeek V4.1 Flash (19.70) among Chinese medium models.
Kimi K3.1 Pro scores 63.64 on TB 4.0; its memory class is unchecked.

| Class | Model (origin) | Memory basis | TB 4.0 | SWE-V | Sources |
|---|---|---|---|---|---|
| medium | Gemini 3.8 Flash (Google, US) | [Speculation] ~250–300B params (Gemini 3.5 Flash estimate), ~250–300 GB at FP8 | 19.70 | 80.0 | https://deepmind.google/models/model-cards/gemini-3-8-flash/ · https://gigazine.net/gsc_news/en/20260520-gemini-3-5-flash-parameter |
| medium | DeepSeek V4.1 Flash (CN) | FP4/FP8 checkpoint 510.3 GB (552B/16B), counted by weights | 19.70 | — | https://huggingface.co/deepseek-ai/DeepSeek-V4.1-Flash |
| large | Claude Opus 5.5 (US) | [Speculation] Opus-class estimates 0.6–7.2T params, so ≥512 GB at FP8 | 65.15 | — | https://www.anthropic.com/news/claude-opus-5-5 · https://eigenigma.io/en/articles/estimating-parameter-counts-of-claude-5-and-gpt-5-6/ |
| large | Kimi K3 (CN) | official checkpoint 1,560.9 GB (2.8T/104B) | 17.17 | 93.4 | https://huggingface.co/moonshotai/Kimi-K3 |

Boards: https://vals.ai/benchmarks/terminal-bench-4 · https://vals.ai/benchmarks/swebench. Medium moved to 256–512 GB when small became 96–256 GB
(owner, 2026-11-21). MiMo V2.6 Flash (177.7 GB) now falls in small's range and left the chart. Gemini 3.8 Flash first
looked small because its source quotes ~110–150 GB at ~4-bit; at FP8, like the other closed models, it is medium.
Classes count checkpoint weights (owner: "precision can be low"), so DeepSeek V4.1 Flash at 510.3 GB is medium even
though its KV cache would take it past 512 GB. Chinese medium runners-up on TB 4.0: GLM-5.3-Flash (FP8 328.3 GB, 37.37)
and MiniMax M3 (MXFP8 443.7 GB, 1.01). Non-Chinese medium runners-up: Beam 1.0 (Reflection, NVFP4 293.6 GB, 4.04) and
Nemotron 3 Ultra (NVFP4 352.3 GB, not on the TB 4.0 board).
GPT-6 Luna's estimates (740–1,200 GB at FP8) put it in large.

## Charts

| Chart | Presets | Missing | Vals bars (V) |
|---|---|---|---|
| terminal-bench-4.mermaid (agentic) | 3/8 | LFM3-1.7B, MiniCPM5-2B, MiMo-V2.6, Ripple-65B, Bolt E4B | Inkling 2 Mini + 4 references |
| swe-bench-verified.mermaid (agentic coding) | 7/8 | Bolt E4B | Qwen 3.8 27B + Gemini 3.8 Flash, Kimi K3 |
| ifbench.mermaid (instruction following) | 6/8 | Inkling 2 Mini, MiMo-V2.6 | none |

No benchmark covers all 8 presets, from a vendor or a third party (checked 2026-11-21, incl. the Artificial
Analysis Intelligence Index v5.0.1 at 5/8; Vals at 2/8 on 2026-11-30). Bolt's card has no coding or agentic rows, so
IFBench is the chart that includes it; together the three charts show every preset.
TB 4.0 SWITCH (2026-11-30): SWE-bench Verified plus IFBench covers all 8 presets from 10 score sources (9 cards plus
Vals). The TB 4.0 chart adds no preset and no score source: its bars come from Vals, the Inkling 2 Mini card and the
Nemotron 3.5 Super card. No single chart can cover 8/8, because Bolt publishes only IFBench and IFBench lacks
Inkling 2 Mini and MiMo.

† A score from another vendor's card, used only where the model's own card has none: Flash-Next's Terminal-Bench 4.0
(20.71, "[offline]") and SWE-bench Verified (78.7) from NVIDIA's Nemotron 3.5 Super card
(https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Super-VL-120B-A12B-BF16), and Qwen 3.8 27B's Terminal-Bench 4.0
(5.6) from the Inkling 2 Mini card.
VALS RE-SOURCE (2026-11-30): Qwen 3.8 27B's SWE-bench Verified † (77.8, Inkling 2 Mini card) gave way to Vals' 86.0.

Left out: τ2-bench (2/8), LiveCodeBench v6 and GPQA Diamond (5/8, not agentic), BFCL (V3 and V4 mix).

## TB 4.0 SWITCH (2026-11-30): what TB 2.1 dropped

Owner: "Switch to TB 4.0". terminal-bench-4.mermaid replaced terminal-bench-2.1.mermaid, so these Terminal-Bench 2.1
numbers left the charts. Vals' TB 2.1 board (https://vals.ai/benchmarks/terminal-bench-2-1) ran Terminus 2 on 89 tasks
and froze on 2026-10-01.

| Bar | TB 2.1 | Source | On TB 4.0 |
|---|---|---|---|
| pico · LFM3-1.7B | 12.92 | card (OpenCode) | missing |
| pico · MiniCPM5-2B | 8.6 | card (credits Artificial Analysis) | missing |
| nano · MiMo-V2.6 9B | 37.1 | card (harness not stated) | missing |
| mini · Inkling 2 Mini | 71.6 | card (pi v0.83.0) | 6.57 V |
| mini · Qwen 3.8 27B | 58.43 | Vals (Terminus 2); Qwen's card 73 (Terminus) | 5.6 † |
| small · Ripple-65B | 80.5 | card (Terminus 2) | missing |
| small · Qwen3.8-Flash-Next | 85.8 † | Nemotron 3.5 Super card (NVIDIA's run) | 20.71 † |
| medium · Gemini 3.8 Flash | 81.27 | Vals; vendor 89.4 | 19.70 V |
| medium · DeepSeek V4.1 Flash | 74.53 | Vals; vendor 90.6 | 19.70 V |
| large · Claude Opus 5.5 | 87.64 | Vals | 65.15 V |
| large · Kimi K3 | 80.90 | Vals; Kimi Code 88.3 | 17.17 V |

Bolt E4B had no TB 2.1 bar either. The switch drops the agentic bar for LFM3-1.7B, MiniCPM5-2B, MiMo-V2.6 9B and
Ripple-65B. TB 2.1 reference runners-up: GLM-5.3-Flash 62.92 on Vals (84.3 in Z.ai's Claude Code harness), MiniMax M3
53.56, Beam 1.0 70.8 (Ricursive's Terminus 2 run, not on Vals), Nemotron 3 Ultra 50.94.
