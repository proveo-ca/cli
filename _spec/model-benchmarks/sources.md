# Model benchmark sources

The charts track the current open-weight presets and benchmark references. Closed models appear only as references.
Scores come from Vals (V), model cards, or the other named sources. They measure the evaluated checkpoints and runs.
The exact abliterated preset builds have no scores in these charts.

## Qwen 4 and the small preset (2026-12-10)

Keep Qwen3.8-Flash-Next in small. Qwen's public Qwen 4 collection lists 35B-A3B and its FP8 checkpoint.
The 35B model already serves eligible mini hosts.

| Benchmark | Qwen4-35B-A3B | Qwen3.8-Flash-Next | Qwen 4 change | Source |
|---|---:|---:|---:|---|
| Terminal-Bench 4.1 | 21.21% | 24.24% | −3.03 pp | Artificial Analysis |
| FrontierCode-AA 2.0 | 16.06% | 27.14% | −11.08 pp | Artificial Analysis |
| DeepSWE 1.1 | 61.8% | 58.7% | +3.1 pp | Qwen model card |
| NL2Repo | 51.7% | 48.1% | +3.6 pp | Qwen model card |
| GPQA (split unstated in figure) | 86.9% | 91.7% | −4.8 pp | Qwen model card |

- Open checkpoints: [Qwen 4 collection](https://huggingface.co/collections/Qwen/qwen4) · [Flash Next card](https://huggingface.co/Qwen/Qwen3.8-Flash-Next).
- Paired model-card results: [Qwen 4 35B-A3B benchmark figure](https://qianwen-res.oss-cn-beijing.aliyuncs.com/qwen4-35ba3b/score.png).
- Independent agentic results: [Qwen 4 35B-A3B on Artificial Analysis](https://artificialanalysis.ai/models/qwen4-35b-a3b) · [Flash Next on Artificial Analysis](https://artificialanalysis.ai/models/qwen3-8-flash-next).
- Community follow-up: [request for a Qwen 4 Flash Next release](https://huggingface.co/Qwen/Qwen4-35B-A3B/discussions/138) · [local NVFP4 run](https://huggingface.co/Qwen/Qwen4-35B-A3B/discussions/140) (IFBench 46.2% and GPQA Diamond 84.6% with thinking on, different from Proveo's build).
- Runtime tracker: [Ollama Qwen 4 placement report](https://github.com/ollama/ollama/issues/20187), for offload and latency.

The TB 4.0 chart stays on 4.0. Its results use a separate benchmark version from the 4.1 comparison above.
The mini entries name Qwen 4 and mark its score as missing for TB 4.0, SWE-bench Verified, IFBench,
and GPQA Diamond under the charts' base-model sourcing rules.
Qwen's figure labels the 86.9 result as GPQA without naming a split.
Qwen 3.8 27B remains the mini fallback. Its historical scores are TB 4.0 5.6 †, SWE-bench Verified 86.0 V,
IFBench 79.5, and GPQA Diamond 88.89 V.

## Upper-small shortlist (2026-12-10)

GLM-5.3-Flash is the strongest candidate here for a terminal-first trial near the top of small. Its MIT-licensed
base has 320B total and 18B active parameters. Huihui's abliterated UD-IQ4_XS shards total 156.82 GB (146.05 GiB).
A community Ollama listing reports a local tool call with a different GLM-5.3-Flash quant. [Unverified] The exact
Huihui build still needs a local Ollama import, tool-call smoke test, and 64K context fit check.

| Model | Terminal-Bench 4.1 (AA) | FrontierCode-AA 2.0 (AA) | NVIDIA's TB 4.0 offline | NVIDIA's SWE-bench Verified |
|---|---:|---:|---:|---:|
| GLM-5.3-Flash | 32.83% | 17.20% | 15.15% | 79.10% |
| Qwen3.8-Flash-Next | 24.24% | 27.14% | 20.71% | 78.70% |

MiMo-V2.6-Flash-RL (309B/15B, MIT) is another upper-small candidate. Its abliterated MXFP4 files total 167.37 GB
(155.87 GiB). Xiaomi reports 28.8% on TB 4.0. That run has its own harness. MiniMax M3.1 Flash (428B/23B,
community license) also has a 249.40 GB UD-Q4_K_XL release, close to the upper boundary before adding runtime memory.
On AA it scores 25.76% on TB 4.1 and 20.82% on FrontierCode-AA 2.0.

- [GLM-5.3-Flash weights](https://huggingface.co/zai-org/GLM-5.3-Flash) · [Huihui GGUFs](https://huggingface.co/huihui-ai/Huihui-GLM-5.3-Flash-abliterated-GGUF) · [community Ollama report](https://ollama.com/frob/glm-5.3-flash).
- [Artificial Analysis GLM run](https://artificialanalysis.ai/models/glm-5-3-flash) · [Artificial Analysis Flash Next run](https://artificialanalysis.ai/models/qwen3-8-flash-next) · [NVIDIA comparison](https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Super-VL-120B-A12B-BF16).
- [MiMo base and benchmarks](https://huggingface.co/XiaomiMiMo/MiMo-V2.6-Flash-RL) · [MiMo abliterated shards](https://huggingface.co/MorinoNushi/MiMo-V2.6-Flash-RL-Uncensored-Heretic-GGUF) · [MiniMax GGUFs](https://huggingface.co/unsloth/MiniMax-M3.1-Flash-GGUF) · [MiniMax scores](https://artificialanalysis.ai/models/minimax-m3-1-flash).

## Medium and large open-weight peers (2026-12-10)

These are benchmark peers by checkpoint footprint. The closed references are Gemini 4 Hydrogen in medium and
Claude Opus 5.5 in large.

| Range | Open-weight peer | Checkpoint | TB 4.0 on Vals | Source |
|---|---|---|---:|---|
| medium 🇺🇸 | Inkling 2 Small (594B/17B) | 393.48 GB NVFP4, Apache-2.0 | 12.63% | [NVFP4 card and files](https://huggingface.co/thinkingmachines/Inkling-2-Small) |
| medium 🇨🇳 | GLM-5.3 (744B) | ~420 GB at ~4.5 bits [Inference] | 38.89% | [Model card](https://huggingface.co/zai-org/GLM-5.3) |
| large 🇺🇸 | Amazon Ergo 1.0 (1.1T/55B) | 626.06 GB MXFP4, Amazon Ergo Open-Weights License | 42.93% | [Card and checkpoint files](https://huggingface.co/Amazon-FMR/Ergo) |
| large 🇨🇳 | Kimi K3.1 Pro (2.78T/104B) | 1,561 GB native INT4 | 63.64% | [Model card](https://huggingface.co/moonshotai/Kimi-K3.1-Pro) |

Ergo's model card reports 46.2% on TB 4.0. Use Vals' 42.93% on the chart alongside Opus 5.5's 65.15%.
Use Vals' 12.63% for Inkling 2 Small on TB 4.0 alongside Hydrogen's 54.04%. Thinking Machines reports 93.0% on
GPQA Diamond. IFBench and SWE-bench Verified have no matching score in the sources checked.

- [Inkling 2 Small GPQA Diamond](https://thinkingmachines.ai/model-card/inkling-2-small/) · [Hugging Face evaluation metadata](https://huggingface.co/thinkingmachines/Inkling-2-Small/blob/main/.eval_results/gpqa.yaml).

- [Vals TB 4.0 board](https://www.vals.ai/benchmarks/terminal-bench-4) · [Ergo's Vals score discussion](https://huggingface.co/Amazon-FMR/Ergo/discussions/33) · [Ergo community evaluation](https://github.com/devrev/enterprise-bench/issues/180).
- [Nemotron 3 Ultra NVFP4](https://huggingface.co/nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-NVFP4) · [Beam Ollama Cloud issue](https://github.com/ollama/ollama/issues/19804).

### Medium non-Chinese selection check (2026-12-10)

Screened the Vals agentic leaderboard, OpenRouter model catalog, and Hugging Face publishers for non-Chinese
open-weight models released on or after 2026-06-10 with a 256–512 GB full-model checkpoint near 4-bit precision.
Sizes sum the checkpoint files in decimal GB and exclude runtime memory. The ranking uses Vals TB 4.0 with
Mini-SWE-agent, with Vals Index as a secondary signal.

| Rank | Model | Release | Published medium checkpoint | Vals TB 4.0 | Vals Index |
|---|---|---|---|---:|---:|
| 1 | Thinking Machines Inkling 2 Small (US, 594B/17B active) | 2026-11-05 | 393.48 GB official NVFP4 | 12.63% | 54.28 |
| 2 | Meta Muse Spark Open (US, 816B/42B active) | 2026-10-15 | 508.86 GB AMD Quark MXFP4 | 6.57% | 45.43 |
| 3 | Reflection Beam 1.0 (US, 501B/23B active) | 2026-10-16 | 293.63 GB official NVFP4 | 4.04% | 41.60 |

Beam's NVFP4 model card reports 79.2 on IFBench and 89.3 on GPQA Diamond.

Vals measures API-served models. The checkpoint sizes establish eligibility. [Unverified] These Vals scores have
no local reproduction for the exact checkpoints above. Thinking Machines reports 72.1% DeepSWE 1.1 for Inkling 2
Small and 60.0% for Muse Spark Open within its mini-swe-agent comparison.

Mistral Large 4 scores 26.26% on Vals TB 4.0. Its official 610.04 GB NVFP4 checkpoint falls in large.
Unsloth's UD-Q3_K_XL weights fit at 492.75 GB before the optional projector, and Nota AI's 493.83 GB NVFP4 build
fits after pruning 20% of routed experts. [Unverified] The Vals terminal score has no equivalent run for either
fitting build. Amazon Ergo's 626.06 GB MXFP4 checkpoint also falls in large. Nemotron 3 Ultra's June 4 launch
and Mistral Large 3's 2025 launch precede the cutoff.

- [Vals TB 4.0](https://www.vals.ai/benchmarks/terminal-bench-4) · [Vals Index](https://www.vals.ai/benchmarks/vals_index) · [OpenRouter model catalog](https://openrouter.ai/api/v1/models).
- [Inkling 2 Small model and DeepSWE comparison](https://huggingface.co/thinkingmachines/Inkling-2-Small) · [Inkling local VRAM discussion](https://huggingface.co/thinkingmachines/Inkling-2-Small/discussions/14) · [Muse AMD checkpoint](https://huggingface.co/amd/Muse-Spark-Open-816B-A42B-Quark-MXFP4) · [Muse vLLM tracker](https://github.com/vllm-project/vllm/issues/64632) · [Beam NVFP4](https://huggingface.co/reflection/Beam-1.0-501B-A23B-NVFP4).
- [Mistral official NVFP4](https://huggingface.co/mistralai/Mistral-Large-4-1T-A52B-NVFP4) · [Mistral Unsloth quants](https://huggingface.co/unsloth/Mistral-Large-4-1T-A52B-GGUF) · [Mistral pruned NVFP4](https://huggingface.co/nota-ai/Mistral-Large-4-1T-A52B-NVFP4-Global-Pruned-20).

### GLM-5.4 weight and benchmark check (2026-12-10)

Vals publishes results for `zai/glm-5.4`. On its Terminal-Bench 4.0 board, both GLM releases use Mini-SWE-agent.

| Vals board | GLM-5.3 | GLM-5.4 |
|---|---:|---:|
| Terminal-Bench 4.0 | 38.89% | 41.92% |
| Vals Index | 58.40 | 56.17 |

The Terminal-Bench gain is 3.03 points. Vals reports standard errors of 5.12 and 4.90 points, respectively.
The checked SWE-bench Verified and GPQA Diamond boards have GLM-5.3 scores and no GLM-5.4 row.

Vals labels GLM-5.4 open-weight on its model page. Z.ai documents the API and Coding Plan without linking a
checkpoint. The official Hugging Face catalog returned no matching public model, the ModelScope model lookup
returned no record, and Ollama lists the cloud tag. Artificial Analysis categorizes GLM-5.4 as proprietary.
The similarly named Hugging Face results are GLM-5.3 derivatives or independently trained models. Searches for
abliterated, uncensored, and GGUF releases returned no GLM-5.4 artifacts with verifiable provenance.
GLM-5.3 remains the medium open-weight peer. The GLM-5.4 figures above record the weight-release watch separately
from the chart comparisons.

- [Vals model profile](https://www.vals.ai/models/zai_glm-5.4) · [Terminal-Bench 4.0](https://www.vals.ai/benchmarks/terminal-bench-4) · [Vals Index](https://www.vals.ai/benchmarks/vals_index).
- [Z.ai model documentation](https://docs.z.ai/guides/llm/glm-5.4) · [Z.ai Hugging Face catalog](https://huggingface.co/zai-org/models) · [ModelScope catalog](https://modelscope.cn/organization/ZhipuAI).
- [Ollama tags](https://ollama.com/library/glm-5.4/tags) · [Artificial Analysis model profile](https://artificialanalysis.ai/models/glm-5-4) · [Hosted-runtime tracker](https://github.com/strands-agents/harness-sdk/issues/6759).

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
than Sonnet 5.5 on total and active params), open-weight Kimi K3.1 Pro for large 🇨🇳, "4-bit, like the presets"
as the one yardstick, and "Gate Flash-Next at 128 GiB".

The table lives in `_spec/model-ranges.md` (owner: "Keep this table in @_spec/"), with every benchmark as a row.

Method: preset sizes are the GGUF files on Hugging Face (2026-11-30); params are safetensors totals. [Inference] RAM
needed ≈ (weights + KV cache and runtime) ÷ ~0.75, the GPU's default share of macOS unified memory. Reference sizes at
~4.5 bits use ~0.56 GB per billion params; Kimi ships at that precision natively.
Closed-model size estimates span ≥3×. Knowledge probes (IKP v2, https://arxiv.org/html/2604.24827v2) give Sonnet 5
584B (183B–1.9T) and Fable 5 3.5T; a poll model gives Opus 5 3.0T and Sonnet 5 1.6T
(https://techbytes.app/posts/estimating-fable-and-sol-model-sizes/); a price fit on 12 open models
(P_out = 0.053·A^1.09 $/MTok, ×1.8 rms error) gives Opus 5.5 ~116B and Sonnet 5.5 ~61B active
(https://platform.claude.com/docs/en/about-claude/pricing). A Reuters/FT report puts Mythos/Fable 5 near 8T.

## Cards

Use a six-calendar-month release window for the current list. The inclusive cutoff on 2026-12-10 is 2026-06-10.
Dates refer to the base model. Prefer an explicit card or launch date, then a benchmark catalog date. Rows marked
“HF repository date” use the official repository's creation timestamp as a proxy. Historical comparison scores
remain in their original sections.

| Range | Model (origin) | Release date | Card and date source |
|---|---|---|---|
| pico | LFM3-1.7B (non-CN) | 2026-10-23 | [Official card](https://huggingface.co/LiquidAI/LFM3-1.7B) · [HF repository date](https://huggingface.co/api/models/LiquidAI/LFM3-1.7B) |
| pico | MiniCPM5-2B (CN) | 2026-09-06 | [Official card](https://huggingface.co/openbmb/MiniCPM5-2B) · [HF repository date](https://huggingface.co/api/models/openbmb/MiniCPM5-2B) |
| nano | Nemotron 3.5 Bolt E4B (non-CN) | 2026-10-23 | [NVIDIA card and release date](https://huggingface.co/nvidia/NVIDIA-Nemotron-3.5-Bolt-E4B-BF16#release-date) |
| nano | MiMo-V2.6-Distill-Qwen-9B (CN) | 2026-09-21 | [Official card](https://huggingface.co/XiaomiMiMo/MiMo-V2.6-Distill-Qwen-9B) · [HF repository date](https://huggingface.co/api/models/XiaomiMiMo/MiMo-V2.6-Distill-Qwen-9B) |
| mini | Inkling 2 Mini (non-CN) | 2026-11-20 | [Thinking Machines card and release date](https://huggingface.co/thinkingmachines/Inkling-2-Mini) |
| mini | Qwen 4 35B-A3B (CN) | 2026-12-04 | [Official card](https://huggingface.co/Qwen/Qwen4-35B-A3B) · [Launch post](https://huggingface.co/blog/qwen4) |
| mini fallback | Qwen 3.8 27B (CN) | 2026-08-14 | [Official card](https://huggingface.co/Qwen/Qwen3.8-27B) · [Vals release date](https://www.vals.ai/models/alibaba_qwen3.8-27b) · [HF repository created 2026-08-05](https://huggingface.co/api/models/Qwen/Qwen3.8-27B) |
| small | Ripple-65B Preview (non-CN) | 2026-11-04 | [Official card](https://huggingface.co/ricursiveAI/Ripple-65B-Preview) · [HF repository date](https://huggingface.co/api/models/ricursiveAI/Ripple-65B-Preview) |
| small | Qwen3.8-Flash-Next (CN) | 2026-08-26 | [Official card](https://huggingface.co/Qwen/Qwen3.8-Flash-Next) · [Artificial Analysis release date](https://artificialanalysis.ai/models/qwen3-8-flash-next) · [HF repository created 2026-08-24](https://huggingface.co/api/models/Qwen/Qwen3.8-Flash-Next) |
| medium | Inkling 2 Small (non-CN) | 2026-11-05 | [Official NVFP4 card](https://huggingface.co/thinkingmachines/Inkling-2-Small) · [Vals release date](https://www.vals.ai/models/thinkingmachines_inkling-2-small) |
| medium shortlist | Muse Spark Open (non-CN) | 2026-10-15 | [Official card](https://huggingface.co/meta-models/Muse-Spark-Open-816B-A42B) · [AMD MXFP4 card](https://huggingface.co/amd/Muse-Spark-Open-816B-A42B-Quark-MXFP4) · [Vals release date](https://www.vals.ai/models/meta_muse-spark-open) |
| medium shortlist | Reflection Beam 1.0 (non-CN) | 2026-10-16 | [Official card](https://huggingface.co/reflection/Beam-1.0-501B-A23B) · [Vals release date](https://www.vals.ai/models/reflection_Beam-1.0) |
| medium | GLM-5.3 (CN) | 2026-08-18 | [Official card](https://huggingface.co/zai-org/GLM-5.3) · [Vals release date](https://www.vals.ai/models/zai_glm-5.3) · [HF repository created 2026-08-25](https://huggingface.co/api/models/zai-org/GLM-5.3) |
| medium ref | Gemini 4 Hydrogen (non-CN, closed) | 2026-11-12 | [Vals model profile and release date](https://www.vals.ai/models/google_gemini-4-hydrogen) |
| large | Amazon Ergo 1.0 (non-CN) | 2026-12-01 | [Amazon card and release date](https://huggingface.co/Amazon-FMR/Ergo) |
| large | Kimi K3.1 Pro (CN) | 2026-10-23 | [Official card](https://huggingface.co/moonshotai/Kimi-K3.1-Pro) · [Vals release date](https://www.vals.ai/models/kimi_kimi-k3.1-pro) · [HF repository created 2026-11-02](https://huggingface.co/api/models/moonshotai/Kimi-K3.1-Pro) |
| large ref | Claude Opus 5.5 (non-CN, closed) | 2026-09-22 | [Vals model profile and release date](https://www.vals.ai/models/anthropic_claude-opus-5-5) |

All current rows meet the cutoff. Nemotron 3 Ultra remains a historical comparison because NVIDIA dates its
release to [2026-06-04](https://huggingface.co/nvidia/NVIDIA-Nemotron-3-Ultra-550B-A55B-NVFP4), six days before the cutoff.

The maintainer archive covers the open-weight rows above, including the fallback and shortlist, subject to the archive exclusions below. Run
`internal/maintain/model-archive/archive-models.sh --plan` for the pinned GGUF and MLX download sizes.
Run `internal/maintain/model-archive/archive-models.sh --download /path/to/archive` to save and verify the smaller
complete format under 3 TB. Pass `--format gguf` or `--format mlx` after the archive path to select one explicitly.
Repeat `--exclude ORGANIZATION/MODEL` to omit catalog models from a plan or download.
See [archive behavior](../internal/maintain/model-archive.puml).

## Archive-only models

| Model |
|---|
| [DeepSeek V4.1 Flash 1017](https://huggingface.co/deepseek-ai/DeepSeek-V4.1-Flash-1017) |

## Archive exclusions

| Model |
|---|
| [Beam 1.0 501B A23B](https://huggingface.co/reflection/Beam-1.0-501B-A23B) |
| [Qwen 3.8 27B](https://huggingface.co/Qwen/Qwen3.8-27B) |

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
| Left the charts 2026-11-30 | Gemini 3.8 Flash (TB 4.0 19.70, SWE-V 80.0), Kimi K3 (17.17, 93.4), DeepSeek V4.1 Flash (19.70), GLM-5.3-Flash (37.37, 92.0), Claude Sonnet 5.5 (64.14) | | none |

Vals ran Inkling 2 Mini through Thinking Machines' Tinker API and Qwen 3.8 27B's SWE-bench Verified run through
Alibaba's API.
[Inference] Both APIs serve the weights on the preset cards, because Vals labels them "Inkling 2 Mini" and "Qwen 3.8 27B"
and marks both open-weight. A model page lists only the newest version of each board family it has.

Boards (read 2026-11-30):

| Board | As of | Harness | Tasks |
|---|---|---|---|
| Terminal-Bench 4.0 https://vals.ai/benchmarks/terminal-bench-4 | 2026-11-19 | mini-swe-agent, avg@3 | 66, none shared with 2.1 |
| SWE-bench Verified https://vals.ai/benchmarks/swebench | 2026-09-01 | bash-only agent | 500 |
| GPQA Diamond https://vals.ai/benchmarks/gpqa | 2026-09-01 | multiple choice | 198 |

Vals runs no instruction-following board: 0 of the 69 board pages name IFBench, IFEval or instruction following.

### Terminal-Bench 4.0 (agentic chart since 2026-11-30)

| Model | TB 4.0 | Source |
|---|---|---|
| Inkling 2 Mini | 6.57 | Vals; its card reports 5.6 (mini-swe-agent v2.4.6) |
| Qwen 4 35B-A3B | no data | Qwen's card publishes TB 4.1 |
| Qwen 3.8 27B (mini fallback) | 5.6 † | Inkling 2 Mini card (Thinking Machines' run) |
| Qwen3.8-Flash-Next | 20.71 † | Nemotron 3.5 Super card, row "Terminal Bench 4 [offline]" (NVIDIA's run) |
| LFM3-1.7B, MiniCPM5-2B, Bolt E4B, MiMo 9B, Ripple-65B | none | no TB 4.0 row on any card, not on Vals |

TB 4.0 SWITCH (2026-11-30): owner: "Switch to TB 4.0". terminal-bench-4.mermaid replaces terminal-bench-2.1.mermaid.
The section "TB 4.0 SWITCH (2026-11-30): what TB 2.1 dropped" records the replaced numbers.

## Cloud-class references (Terminal-Bench 4.0 chart; SWE-bench Verified for two)

Picked by memory class first (owner: "Ignore their semantics, guide yourself by mem requirements"), then by Vals'
Terminal-Bench 2.1 board, the one source that then scored all four with one harness. Closed models are sized from
community estimates at FP8 (~1 byte/param), the same convention for Gemini, Opus and Luna. These vendors publish no
SWE-bench Verified or IFBench scores.
VALS RE-SOURCE (2026-11-30): Vals' SWE-bench Verified board scores Gemini 3.8 Flash and Kimi K3, so both join that chart.
DeepSeek V4.1 Flash (released 2026-09-10) and Claude Opus 5.5 (2026-09-22) post-date the board's 2026-09-01 update.
The closed references have no IFBench values in the chart.
TB 4.0 SWITCH (2026-11-30): the four references first carried over, scored on Vals' TB 4.0 board (mini-swe-agent).
TB 4.0 REFERENCES (2026-11-30): Kimi K3.1 Pro (#4, 63.64) replaced Kimi K3 (#44, 17.17). GLM-5.3-Flash
(37.37) replaced DeepSeek V4.1 Flash (19.70) in that revision.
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
and MiniMax M3 (MXFP8 443.7 GB, 1.01). The current non-Chinese medium comparison appears in the open-weight peers table.
GPT-6 Luna's estimates (740–1,200 GB at FP8) put it in large.

## Charts

| Chart | Presets | Missing | Vals bars (V) |
|---|---|---|---|
| terminal-bench-4.mermaid (agentic) | 2/8 | LFM3-1.7B, MiniCPM5-2B, Bolt E4B, MiMo-V2.6, Qwen 4, Ripple-65B | Inkling 2 Mini + 6 medium and large models |
| swe-bench-verified.mermaid (agentic coding) | 6/8 | Bolt E4B, Qwen 4 | GLM-5.3 |
| ifbench.mermaid (instruction following) | 5/8 | MiMo-V2.6, Inkling 2 Mini, Qwen 4 | none |
| gpqa-diamond.mermaid (science reasoning) | 4/8 | Bolt E4B, MiMo-V2.6, Inkling 2 Mini, Qwen 4 | GLM-5.3 |

No benchmark covers all 8 presets, from a vendor or a third party (checked 2026-11-21, incl. the Artificial
Analysis Intelligence Index v5.0.1 at 5/8; Vals at 2/8 on 2026-11-30). Bolt's card has no coding or agentic rows, so
IFBench is the chart that includes it. The existing charts cover seven current presets between them.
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
