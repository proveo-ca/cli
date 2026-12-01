# Model benchmark sources

The selected memory-range presets, read 2026-11-20 → 2026-11-21, re-sourced from Vals on 2026-11-30. Each preset's
chart bar is Vals' score where Vals runs the base model (V), else the official base model's published score; the
abliterated builds publish none.

## Colour legend

| Colour | Range | Hex |
|---|---|---|
| 🟪 | pico, 6–8 GB | #8b5cf6 |
| 🟦 | nano, 8–24 GB | #0a84ff |
| 🩵 | mini, 24–96 GB | #06b6d4 (cyan) |
| 🟩 | small, 96–256 GB (its presets also serve larger hosts) | #22c55e (green, mini's former colour) |
| 🟨 | medium, 256–512 GB of weights at ~4.5 bits, ~455–910B params (reference, no preset) | #eab308 |
| 🟥 | large, 512 GB–2 TB of weights at ~4.5 bits, ~0.9–3.6T params (reference, no preset) | #ef4444 |

COLOURS (2026-11-30): owner: "Change `mini` to cyan, `small` to yellow, and keep `medium` in yellow and `large` in red",
then "make `small` the green that `mini` had". Mini is cyan, keyed 🩵 because no cyan square emoji exists; small is green.

## RE-TABLE (2026-11-30)

Owner: "Re-table the ranges, their parameters their memory requirements and the assigned models once more", with
"the 1st row showing pico/nano/mini/small/medium/large". Decisions: "Opus 5.5" for large 🇺🇸 (closer to Kimi K3.1 Pro
than Sonnet 5.5 on total and active params), Kimi K3.1 Pro over Qwen 4 Max for large 🇨🇳 (open weights fix its
footprint; TB 4.0 63.64 vs 48.48), "4-bit, like the presets" as the one yardstick, and "Gate Flash-Next at 128 GiB".

| | pico | nano | mini | small | medium | large |
|---|---|---|---|---|---|---|
| Bracket | 6–8 GiB host | 8–24 GiB host | 24–96 GiB host | 96–256 GiB host; Flash-Next from 128 | 256–512 GB of weights at ~4.5 bits | 512 GB–2 TB of weights at ~4.5 bits |
| Params | 1.7–2.5B | 7.9–9.4B | 26–28B | 65–180B | ~455–910B | ~0.9–3.6T |
| 🇺🇸 | LFM3-1.7B | Bolt E4B | Inkling 2 Mini | Ripple-65B | Gemini 4 Hydrogen | Claude Opus 5.5 |
| 🇺🇸 size | 1.72B · Q8_0 1.84 GB | 7.9B · Q4_K_M 5.30 GB | 26.3B · IQ3_S ~13.4 GB (MLX 20.2 GB) | 64.7B · Q5_K_M 45.75 GB | [Speculation] 0.6–2.3T, 47B active → 0.34–1.3 TB | [Speculation] ~3T (1.5–5.6T), ~116B active → ~1.7 TB |
| 🇨🇳 | MiniCPM5-2B | MiMo-V2.6 9B | Qwen 3.8 27B | Qwen3.8-Flash-Next | GLM-5.3 | Kimi K3.1 Pro |
| 🇨🇳 size | 2.51B · Q6_K 2.07 GB | 9.4B · IQ4_XS 5.19 GB | 27.8B · Q4_K_M 16.55 GB | 125B-A6B (HF counts 180B) · UD-IQ4_XS 93.68 GB | 744B, 40B active → ~420 GB | 2.78T, 104B active → 1,561 GB (native INT4) |
| RAM needed | ~3–4 GB | ~8 GB | ~20–28 GB | ~62 GB · ~128 GB | — | — |
| Verdict | fits | at the floor | MLX Inkling needs >24 GiB | Flash-Next gated at 128 GiB | Hydrogen may be large | Opus within ±3× |

Method: preset sizes are the GGUF files on Hugging Face (2026-11-30); params are safetensors totals. [Inference] RAM
needed ≈ (weights + KV cache and runtime) ÷ ~0.75, the GPU's default share of macOS unified memory. Reference sizes at
~4.5 bits use ~0.56 GB per billion params; Kimi ships at that precision natively.
Closed-model evidence: Qwen 4 Max 2.4T/71B active is disclosed (https://www.alibabacloud.com/press-room/alibaba-unveils-qwen4-max);
the rest are estimates with ≥3× spread. Knowledge probes (IKP v2, https://arxiv.org/html/2604.24827v2) give Sonnet 5
584B (183B–1.9T) and Fable 5 3.5T; a poll model gives Opus 5 3.0T and Sonnet 5 1.6T
(https://techbytes.app/posts/estimating-fable-and-sol-model-sizes/); a price fit on 12 open models
(P_out = 0.053·A^1.09 $/MTok, ×1.8 rms error) gives Opus 5.5 ~116B and Sonnet 5.5 ~61B active
(https://platform.claude.com/docs/en/about-claude/pricing). A Reuters/FT report puts Mythos/Fable 5 near 8T.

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
| Gemini 4 Hydrogen | google/gemini-4-hydrogen | TB 4.0 54.04 (#14) | TB 4.0 V |
| GLM-5.3 | zai/glm-5.3 | TB 4.0 38.89 (#23), SWE-bench Verified 95.4, Vals Index 58.40 | TB 4.0 V, SWE-bench Verified V |
| Claude Opus 5.5 | anthropic/claude-opus-5-5 | TB 4.0 65.15 (#1, tied with Fable 5.2) | TB 4.0 V |
| Kimi K3.1 Pro | kimi/kimi-k3.1-pro | TB 4.0 63.64 (#4), Vals Index 60.88 | TB 4.0 V |
| Left the charts 2026-11-30 | Gemini 3.8 Flash (TB 4.0 19.70, SWE-V 80.0), Kimi K3 (17.17, 93.4), DeepSeek V4.1 Flash (19.70), GLM-5.3-Flash (37.37, 92.0), Claude Sonnet 5.5 (64.14), Qwen 4 Max (48.48) | | none |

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
TB 4.0 SWITCH (2026-11-30): the four references first carried over, scored on Vals' TB 4.0 board (mini-swe-agent).
TB 4.0 REFERENCES (2026-11-30): the owner applied the rule to TB 4.0 ("Large: Kimi K3.1 Pro, Medium: GLM-5.3-Flash,
Add Qwen 4 Max"). Kimi K3.1 Pro (#4, 63.64) replaces Kimi K3 (#44, 17.17). GLM-5.3-Flash (37.37) replaces DeepSeek
V4.1 Flash (19.70). Qwen 4 Max (48.48) joins as a third large bar.
TIER REFERENCES (2026-11-30): owner: "Gemini 4 Hydrogen, and replace the Large with either Sonnet 5.5 or gpt 6.2 Terra,
whichever has a higher score". Gemini 4 Hydrogen (#14, 54.04) replaces Gemini 3.8 Flash (#41) as its successor in
Google's fast tier. Claude Sonnet 5.5 (#3, 64.14) replaces Claude Opus 5.5: Vals lists no GPT-6.2 Terra, and GPT-6.1
Terra scores 49.49. Closed models now take their class from product tier, because the one public size estimate spans
0.3–3× (https://www.lesswrong.com/posts/veFMEzDDyWaer2Sms/sanity-checking-incompressible-knowledge-probes).
[Speculation] That estimate puts Sonnet 5 at ~1.6T and Opus 5 at ~3.0T params; Opus-class models would need a class
above large. Gemini 4 Neon (61.62, $3/$15) sits between Hydrogen and Carbon in Google's lineup.
The SWE-bench Verified chart keeps Gemini 3.8 Flash and Kimi K3: its board froze on 2026-09-01, before every new
reference; of them it lists only Sonnet 5 (79.6).

| Class | Model (origin) | Memory basis | TB 4.0 | SWE-V | Sources |
|---|---|---|---|---|---|
| medium | Gemini 4 Hydrogen (Google, US) | [Speculation] 0.6–2.3T by price fit (47B active), 0.34–1.3 TB at 4.5 bits, so medium or large; the owner's pick | 54.04 | — | https://cryptobriefing.com/google-gemini-4-carbon-neon-hydrogen/ |
| medium | GLM-5.3 (Z.ai, CN) | 744B total, 40B active [Inference]; FP8 checkpoint 755 GB, ~420 GB at 4.5 bits | 38.89 | 95.4 | https://huggingface.co/zai-org/GLM-5.3 |
| large | Claude Opus 5.5 (Anthropic, US) | [Speculation] ~3T total (Opus 5 estimate), ~116B active by price (84–159B), ~1.7 TB at 4.5 bits | 65.15 | — | https://techbytes.app/posts/estimating-fable-and-sol-model-sizes/ |
| large | Kimi K3.1 Pro (Moonshot, CN) | 2.78T total, 104B active; native INT4 checkpoint 1,561 GB | 63.64 | — | https://huggingface.co/moonshotai/Kimi-K3.1-Pro |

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
| terminal-bench-4.mermaid (agentic) | 3/8 | LFM3-1.7B, MiniCPM5-2B, MiMo-V2.6, Ripple-65B, Bolt E4B (no data bars) | Inkling 2 Mini + 4 references |
| swe-bench-verified.mermaid (agentic coding) | 7/8 | Bolt E4B (no data bar) | Qwen 3.8 27B + GLM-5.3 |
| ifbench.mermaid (instruction following) | 6/8 | Inkling 2 Mini, MiMo-V2.6 (no data bars) | none |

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
