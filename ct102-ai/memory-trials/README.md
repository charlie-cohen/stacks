# Memory service trials

Goal: replace Open WebUI's built-in memory with something more proactive and system-aware, attached to Open WebUI as an MCP tool server.
Candidates, heaviest first: Graphiti (+FalkorDB), Cognee, Letta, Hindsight. Status: only Hindsight has a compose scaffold; none are deployed.

Method: each candidate gets a throwaway bank, the same ~20 project facts, the same ~15 questions (some multi-hop). Compare answer quality, write latency, RAM. Tear down losers.

Notes
- All need an LLM for extraction with strict JSON output; use qwen3.6-27b via llama-swap (the 4B `task` model is probably too weak). Writes wait on model swap; acceptable for background ingestion.
- Graphiti: needs FalkorDB/Neo4j; MCP server is experimental with no auth, keep it on the `ai` network only. Images `falkordb/falkordb`, `zepai/knowledge-graph-mcp:standalone`; custom OpenAI base URL variable still to confirm.
- Cognee: local-model structured output reported failing on Ollama; llama.cpp grammar output may help.
- Letta: Docker image no longer supported upstream; wants to be the agent harness. Lowest priority.
- Do not deploy while GPU benchmarks / llama-swap.yaml edits from the docling thread are in progress.
