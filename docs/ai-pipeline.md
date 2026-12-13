# AI pipeline

## How a question gets answered

```mermaid
flowchart LR
  subgraph ingest["Ingest, once per document"]
    src["PDFs, books"] --> docling["Docling<br/>text + formulas"] --> chunk["Chunker<br/>1000 characters"] --> emb["Embedding model"] --> pgv[("pgvector")]
  end
  subgraph ask["Ask, every question"]
    q["Question"] --> ret["Hybrid retrieval<br/>top 12 chunks"] --> rr["Reranker<br/>keeps best 5"] --> llm["Chat model"] --> ans["Answer with sources"]
  end
  pgv --> ret
  web["SearXNG<br/>web search"] --> llm
  mem["Memory tool"] --> llm
```

**Ingest, once per document.** Docling extracts the text, including formulas. The text is split into chunks, turned into vectors by an embedding model, and stored in PostgreSQL with pgvector.

**Ask, every question.** The system searches by meaning and by keyword and retrieves 12 candidate chunks. A reranking model keeps the best five. The chat model answers from them and shows its sources.

**Extras.** Web search runs through a self-hosted SearXNG instance. A built-in memory tool lets the model recall details across chats.

## Models

| Role | Model |
| --- | --- |
| Chat and agents | Qwen4-35B-A3B, Qwen3.6-27B |
| Code | Devstral Small 2 24B |
| Embeddings | Qwen3-Embedding-4B |
| Reranking | Qwen3-Reranker-4B |
| Small tasks | Qwen3-4B-Instruct-2507 |
| Image descriptions | Qwen3-VL-8B |

## Retrieval settings

- Chunk size 1000, overlap 200
- Retrieve top 12, rerank to top 5
- Hybrid search (meaning plus keyword)

## GPU and model management

The live config is [`ct102-ai/llama-swap/llama-swap.yaml`](../ct102-ai/llama-swap/llama-swap.yaml).


```mermaid
flowchart TB
  owui["Open WebUI"] --> swap["llama-swap<br/>loads, unloads, routes"]
  swap --> g1
  swap --> g2
  subgraph g1["RTX 4070 Ti: helpers, always loaded"]
    e["Embeddings"]
    r["Reranking"]
    t["Small tasks"]
  end
  subgraph g2["RTX 4080: one large model at a time"]
    c["Chat model"]
    k["Code model (Devstral)"]
    s["Specialists, on request"]
  end
```

- **4070 Ti:** the small helper models stay loaded, so retrieval never waits on a model load.
- **4080:** one large model at a time, unloaded when idle.
- **llama-swap:** applications ask for a model by name through one endpoint. It loads and unloads models as needed.

## Status

All inference runs in one Docker container (CT 102) on Proxmox. Retrieval, reranking and Docling ingest work end to end.

## Results

- Indexed a full electronics textbook, about 2,150 chunks, and answered questions from it with cited sources.

