# Model ranges

Owner (2026-11-30): "Keep this table in @_spec/ and update if needed with the latest context in session".
Each range holds two selections: 🇺🇸 then 🇨🇳. pico to small are local presets (`internal/run/model_row.go`, `localModels`),
bracketed by host accelerator memory. medium and large are references, bracketed by their weights at ~4.5 bits per
parameter (~0.56 GB per billion), the precision the presets run at. Charts: `_spec/model-benchmarks/*.mermaid`.
Reasoning and sources: `_spec/model-benchmarks/sources.md` (RE-TABLE).

| | pico | nano | mini | small | medium | large |
|---|---|---|---|---|---|---|
| **Bracket** | 6–8 GiB host | 8–24 GiB host | 24–96 GiB host | 96–256 GiB host; Flash-Next from 128 | 256–512 GB of weights at ~4.5 bits | 512 GB–2 TB of weights at ~4.5 bits |
| **Params** | 1.7–2.5B | 7.9–9.4B | 26–28B | 65–180B | ~455–910B | ~0.9–3.6T |
| **🇺🇸** | LFM3-1.7B | Bolt E4B | Inkling 2 Mini | Ripple-65B | Gemini 4 Hydrogen | Claude Opus 5.5 |
| **🇺🇸 size** | 1.72B · 1.84 GB (Q8_0) | 7.9B · 5.30 GB (Q4_K_M) | 26.3B · ~13.4 GB (IQ3_S), MLX 20.2 GB | 64.7B · 45.75 GB (Q5_K_M) | [Speculation] 0.6–2.3T · 0.34–1.3 TB | [Speculation] ~3T (1.5–5.6T) · ~1.7 TB |
| **🇨🇳** | MiniCPM5-2B | MiMo-V2.6 9B | Qwen 3.8 27B | Qwen3.8-Flash-Next | GLM-5.3 | Kimi K3.1 Pro |
| **🇨🇳 size** | 2.51B · 2.07 GB (Q6_K) | 9.4B · 5.19 GB (IQ4_XS) | 27.8B · 16.55 GB (Q4_K_M) | 125B (HF counts 180B) · 93.68 GB (UD-IQ4_XS) | 744B · ~420 GB | 2.78T · 1,561 GB (native INT4) |
| **RAM needed** | ~3–4 GB | ~8 GB | ~20–28 GB | ~62 GB · ~128 GB | — | — |
| **TB 4.0** | no data · no data | no data · no data | 6.57 V · 5.6 † | no data · 20.71 † | 54.04 V · 38.89 V | 65.15 V · 63.64 V |
| **SWE-bench Verified** | 43.4 · 46.4 | no data · 61.1 | 79.2 · 86 V | 76.5 · 78.7 † | no data · 95.4 V | no data · no data |
| **IFBench** | 73.03 · 66.3 | 63.79 · no data | no data · 79.5 | 79.2 · 81.3 | no data · no data | no data · no data |
| **GPQA Diamond** | 63.37 · 70.2 | no data · no data | no data · 88.89 V | 85.2 · 91.7 | no data · 88.13 V | 93.9 † · 94.2 |
| **Under review** | — | — | MLX Inkling needs >24 GiB | 🇺🇸 keep Ripple: Inkling Small (276B/12B) has no Ollama path; Nemotron 3.5 Super (120B) loads but scores TB 4.0 1 on its card · 🇨🇳 GLM-5.3-Flash (320B/18B; abliterated GGUF 156.82 GB, ~200 GiB host) wins on Vals (37.37 / 92.0) but loses to Flash-Next on NVIDIA's runs; MiniMax M3.1 Flash is ~428B, beyond small | Hydrogen's size estimate reaches into large | Opus's size is an estimate (±3×) |

Scores read 🇺🇸 · 🇨🇳. V is Vals' run; † is another vendor's card; an unmarked score is the model's own card.

- **Sizes:** preset sizes are the GGUF files on Hugging Face (2026-11-30); params are safetensors totals.
- **RAM needed:** [Inference] (weights + KV cache and runtime) ÷ ~0.75, the GPU's default share of macOS unified memory.
- **Closed models:** sizes are estimates spreading ≥3×, from knowledge probes (IKP v2), a poll model and a price fit on
  open models. Only Qwen 4 Max (2.4T, 71B active) has a disclosed size, and it is not a selection.
- **Under review:** the small-slot candidates beat the current picks on Vals. They await research into abliterated
  builds and Ollama support before any preset changes (`_spec/internal/sbx/host-inference.puml`, ABLITERATED).
