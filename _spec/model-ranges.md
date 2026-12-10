# Model ranges

Owner (2026-11-30): "Keep this table in @_spec/ and update if needed with the latest context in session".
The pico through small columns list open-weight local presets in 🇺🇸 then 🇨🇳 order, bracketed by host accelerator
memory. Medium and large are benchmark references, bracketed by estimated weights at ~4.5 bits per parameter
(~0.56 GB per billion). They include closed models for comparison. Charts: `_spec/model-benchmarks/*.mermaid`.
Reasoning and sources: `_spec/model-benchmarks/sources.md` (RE-TABLE).

| | pico | nano | mini | small | medium reference | large reference |
|---|---|---|---|---|---|---|
| **Bracket** | 6–8 GiB host | 8–24 GiB host | 24–96 GiB host | 96–256 GiB host; Flash-Next from 128 | 256–512 GB of weights at ~4.5 bits | 512 GB–2 TB of weights at ~4.5 bits |
| **Params** | 1.7–2.5B | 7.9–9.4B | 26–35B base, plus Qwen 4's embedding and MTP weights | 65–180B | ~455–910B | ~0.9–3.6T |
| **🇺🇸** | LFM3-1.7B | Bolt E4B | Inkling 2 Mini | Ripple-65B | Gemini 4 Hydrogen | Claude Opus 5.5 |
| **🇺🇸 size** | 1.72B · 1.84 GB (Q8_0) | 7.9B · 5.30 GB (Q4_K_M) | 26.3B · ~13.4 GB (IQ3_S), MLX 20.2 GB | 64.7B · 45.75 GB (Q5_K_M) | [Speculation] 0.6–2.3T · 0.34–1.3 TB | [Speculation] ~3T (1.5–5.6T) · ~1.7 TB |
| **🇨🇳** | MiniCPM5-2B | MiMo-V2.6 9B | Qwen 4 35B-A3B (32 GiB, Ollama ≥ 0.40.21); Qwen 3.8 27B fallback | Qwen3.8-Flash-Next | GLM-5.3 | Kimi K3.1 Pro |
| **🇨🇳 size** | 2.51B · 2.07 GB (Q6_K) | 9.4B · 5.19 GB (IQ4_XS) | 35B/3B active + 20B embedding + 2B MTP · 22.18 GB (UD-IQ1_S incl. projector); fallback 16.55 GB (Q4_K_M) | 125B (HF counts 180B) · 93.68 GB (UD-IQ4_XS) | 744B · ~420 GB | 2.78T · 1,561 GB (native INT4) |
| **RAM needed** | ~3–4 GB | ~8 GB | Qwen 4 preset floor 32 GiB; Qwen 3.8 fallback floor 24 GiB | ~62 GB · ~128 GB | — | — |
| **TB 4.0** | no data · no data | no data · no data | 6.57 V · no data | no data · 20.71 † | 54.04 V · 38.89 V | 65.15 V · 63.64 V |
| **SWE-bench Verified** | 43.4 · 46.4 | no data · 61.1 | 79.2 · no data | 76.5 · 78.7 † | no data · 95.4 V | no data · no data |
| **IFBench** | 73.03 · 66.3 | 63.79 · no data | no data · no data | 79.2 · 81.3 | no data · no data | no data · no data |
| **GPQA Diamond** | 63.37 · 70.2 | no data · no data | no data · no data | 85.2 · 91.7 | no data · 88.13 V | 93.9 † · 94.2 |
| **Under review** | — | — | MLX Inkling needs >24 GiB | 🇺🇸 keep Ripple: Inkling Small (276B/12B) has no Ollama path; Nemotron 3.5 Super (120B) loads but scores TB 4.0 1 on its card · 🇨🇳 GLM-5.3-Flash (320B/18B; abliterated GGUF 156.82 GB, ~200 GiB host) wins on Vals (37.37 / 92.0) but loses to Flash-Next on NVIDIA's runs; MiniMax M3.1 Flash is ~428B, beyond small | Hydrogen's size estimate reaches into large | Opus's size is an estimate (±3×) |

Scores read 🇺🇸 · 🇨🇳. V is Vals' run; † is another vendor's card; an unmarked score is the model's own card.

Qwen 4 35B-A3B scores **21.21%** on Terminal-Bench 4.1 and **16.06%** on FrontierCode-AA 2.0. Flash Next scores
**24.24%** and **27.14%** on those tests, respectively. DeepSWE 1.1 and NL2Repo favor Qwen 4. Keep Flash Next in small.
[Comparison and fallback scores](model-benchmarks/sources.md#qwen-4-and-the-small-preset-2026-12-10)

- **Sizes:** preset sizes are the GGUF files on Hugging Face (2026-11-30); params are safetensors totals.
- **RAM needed:** [Inference] (weights + KV cache and runtime) ÷ ~0.75, the GPU's default share of macOS unified memory.
- **Closed references:** Qwen 4 Max discloses 2.4T total and 71B active parameters. Other sizes use estimates
  spanning ≥3×, drawn from knowledge probes, a poll model and a price fit on open models.
- **Under review:** some small-slot candidates have higher scores on Vals. They await research into abliterated
  builds and Ollama support before any preset changes (`_spec/internal/sbx/host-inference.puml`, ABLITERATED).
