# Private Local AI Infrastructure

A self-hosted AI system that answers questions from technical documents, cites its sources, and keeps all data on hardware I control.

Built and run by Charlie, Noisefloor HQ.

## Why

- **Private:** documents and questions never leave my network.
- **Useful:** every answer comes with sources, so it can be checked.
- **Cost-controlled:** models run on local GPUs, not paid per-call APIs.

## The system at a glance

```mermaid
flowchart LR
  devices["My devices<br/>Mac, iPhone, laptop"] -->|remote access| cf["Cloudflare<br/>Tunnel + Access"]
  cf --> jetson
  devices -->|at home| router
  subgraph home["Home network"]
    router["ISP router"]
    jetson["Jetson Orin Nano<br/>DNS, proxy, tunnel"]
    pve["Proxmox server<br/>Inference + services"]
    router --> jetson
    router --> pve
  end
```

Two machines. A small Nvidia Jetson Orin Nano is the always-on front door. A Proxmox server runs all inference and every service, one container per service.

## What's inside

| Layer | What it does | Doc |
| --- | --- | --- |
| Network and services | Tunnel, proxy, DNS, one container per service | [architecture](docs/architecture.md) |
| AI pipeline | Document ingest, retrieval, reranking, chat | [ai-pipeline](docs/ai-pipeline.md) |
| Model management | Two GPUs, models loaded and unloaded on demand | [ai-pipeline](docs/ai-pipeline.md#gpu-and-model-management) |
| Security | Access control, TLS, encrypted DNS, admin hardening | [security](docs/security.md) |
| Lessons learned | What broke and how I fixed it | [lessons-learned](docs/lessons-learned.md) |
| Command reference | Commands, concepts and troubleshooting used across the lab | [homelab-commands-reference](docs/homelab-commands-reference.md) |
| Scaling | What I would change to run this for a team | [scaling-to-a-team](docs/scaling-to-a-team.md) |

## Stack

- **Hardware:** Proxmox server with an RTX 4080 and an RTX 4070 Ti; Nvidia Jetson Orin Nano
- **Platform:** Proxmox (LXC containers), Docker
- **Inference:** llama.cpp behind llama-swap, which loads and unloads models on demand
- **Models:** gpt-oss-20b (chat), Devstral Small 2 24B (code), Qwen3-Embedding-4B (embeddings), Qwen3-Reranker-4B (reranking), Qwen3-4B-Instruct (small tasks), Qwen3-VL-8B (image descriptions)
- **Application:** Open WebUI, Docling, SearXNG, Nextcloud with ONLYOFFICE
- **Data:** PostgreSQL with pgvector
- **Network and security:** Cloudflare Tunnel and Access, Nginx Proxy Manager, AdGuard Home, Let's Encrypt

## Status

- All inference now runs in one Docker container on Proxmox, managed by llama-swap across both GPUs.
- Retrieval with reranking and Docling ingest (with image descriptions) work end to end.
- Next: ingest AV manuals and spec sheets.

## Repo layout

One folder per machine or container, each holding the configs that run there.

| Folder | Runs on | What's in it |
| --- | --- | --- |
| [`ct105-edge/`](ct105-edge) | Proxmox CT 105 | AdGuard Home, Nginx Proxy Manager (moved off the Jetson Orin Nano) |
| [`ct101-postgres/`](ct101-postgres) | Proxmox CT 101 | PostgreSQL + pgvector, pgAdmin |
| [`ct102-ai/`](ct102-ai) | Proxmox CT 102 (both GPUs) | llama-swap and its model config, Open WebUI + Redis + SearXNG, docling-serve, authentik (single sign-on) |
| [`ct103-timemachine/`](ct103-timemachine) | Proxmox CT 103 | Samba Time Machine target for Macs |
| [`ct104-docs/`](ct104-docs) | Proxmox CT 104 | Nextcloud, ONLYOFFICE, Redis, ClamAV, task worker unit |
| [`ct106-dash/`](ct106-dash) | Proxmox CT 106 | Homepage dashboard, Beszel monitoring hub (temps, GPUs, alerts), Beszel agent for the host |
| [`vm100-win11/`](vm100-win11) | Proxmox VM 100 (Windows 11) | Let's Encrypt certificate for Remote Desktop, auto-renewed |
| [`docs/`](docs) | | Architecture, AI pipeline, security, lessons learned, command reference |
| [`scripts/`](scripts) | Any host | `check-secrets.sh`: read-only check that secrets follow the rules below |

Secrets live in `.env` files on each host (mode 600) and are git-ignored. Each stack has a `.env.example` listing the keys it needs. Compose files reference secrets as `${NAME}`, never as typed-in values. `scripts/check-secrets.sh` checks a host against these rules.

## A note on this repo

Everything here is sanitized. Addresses, domain names, GPU IDs, and secrets are removed or replaced with placeholders like `<ct102-ip>`.
