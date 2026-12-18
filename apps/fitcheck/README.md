# fitcheck

Will this model run on this hardware, and how fast? A small Go service with a plain web UI.
Internal tool for now; one static binary, no database, no Python.

Tabs: **Estimator** (one or more models loaded together, memory per GPU and RAM, context curve, every quantization),
**What fits** (grid of all models × quants on your hardware), **Models** (catalog, abilities, compare, import from Hugging Face),
**Hardware** (profiles, GPU picker, paste a parts list or `detect.sh` output), **Calibrate** (tune against measured runs).

## Run

```sh
go test ./...
go run .                 # http://localhost:8080  (FITCHECK_ADDR=:9000 to change)
docker compose up -d --build
```

Your own models, hardware profiles, tuning and measurements are stored in the browser (localStorage), not on the server.

## How the numbers are made

- **Weights** = params × bits-per-weight ÷ 8. The input embedding table stays in system RAM (llama.cpp default).
- **KV cache** = 2 × full-attention layers × KV heads × head dim × bytes per element × context. Sliding-window layers are capped at the window (× slots). Linear-attention layers (Qwen3.6) add a small fixed state per slot instead. `-c` is shared by all slots.
- **Placement**: layers are split across the selected GPUs by free VRAM (or your split). Layers that do not fit go to system RAM. Each used GPU also pays a CUDA context plus a compute buffer.
- **Generation speed** is memory-bound: per token, each device reads its share of the active weights plus the KV cache, at peak bandwidth × an efficiency factor. MoE models read only their active parameters. Offloaded layers use RAM bandwidth.
- **Prompt speed** is compute-bound: 2 × active params per token ÷ (tensor TFLOPS × efficiency).

Estimates are approximate (roughly ±1 GB and ±20%). The efficiency factors, per-GPU overhead, and everything else are on the Calibrate tab; record measured runs and use *Fit speed*.
GPU TFLOPS values are approximate dense FP16-tensor figures. MoE models are probably optimistic (routing overhead is not modelled).

## Data

`data/*.json` is embedded in the binary. Models marked `"verified": true` had their architecture read from the published config; the rest were entered from memory and show an "(unverified)" tag. Use **Models → Add a model** to import a repo from Hugging Face (the server needs outbound access to huggingface.co).

`web/detect.sh` prints this machine's GPUs, RAM and CPU as JSON for the import box.

## Layout

```
main.go                     HTTP API + embedded UI
internal/engine             estimator, parts-list importer (tested)
internal/hf                 config.json -> model
data/                       models, quants, GPUs, hardware profiles, benchmarks
web/                        single-page UI, no build step
```
