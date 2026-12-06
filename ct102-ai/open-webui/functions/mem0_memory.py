"""
title: mem0 Shared Memory
description: Recall and save long-term memories in the self-hosted mem0 server shared with Hermes.
version: 1.1.0
requirements:
"""

# Open WebUI Filter function (Admin Panel > Functions > + > paste, then enable it Globally).
# inlet:  searches mem0 for the user's last message and adds the hits to the system prompt.
# outlet: sends the last user + assistant turn to mem0 in the background; mem0's LLM extracts facts.
# Hermes uses the same server and the same user_id, so both share one memory pool.

import asyncio
import logging
from typing import Optional

import requests
from pydantic import BaseModel, Field

log = logging.getLogger("mem0_filter")


class Filter:
    class Valves(BaseModel):
        priority: int = Field(default=0, description="Filter order (lower runs first).")
        mem0_url: str = Field(default="http://mem0:8000", description="mem0 server URL (on the `ai` network).")
        api_key: str = Field(default="", description="mem0 ADMIN_API_KEY or a per-user m0sk_ key.")
        user_map: str = Field(
            default="",
            description="Comma-separated email=mem0_user_id pairs, e.g. you@example.com=charlie. "
            "Must match Hermes' mem0 user_id to share memory.",
        )
        unmapped_users: str = Field(
            default="own",
            description="own = other users get their own pool (owui-<id>); skip = no memory for them.",
        )
        top_k: int = Field(default=6, description="Max memories to inject per message.")
        threshold: float = Field(default=0.3, description="Minimum similarity score to inject.")
        save: bool = Field(default=True, description="Save new facts after each reply.")
        send_assistant: bool = Field(
            default=False,
            description="Also send the assistant reply for extraction. Off = only your own messages, which avoids saving what the assistant said as 'facts'.",
        )
        max_chars: int = Field(default=2000, description="Per-message cap sent for fact extraction.")
        timeout: float = Field(default=8.0, description="Search timeout in seconds.")

    class UserValves(BaseModel):
        enabled: bool = Field(default=True, description="Use shared memory in my chats.")

    def __init__(self):
        self.valves = self.Valves()
        self._tasks: set = set()

    # ---------- helpers ----------
    def _mem0_user(self, user: Optional[dict]) -> Optional[str]:
        if not user:
            return None
        email = (user.get("email") or "").strip().lower()
        for pair in self.valves.user_map.split(","):
            if "=" in pair:
                k, v = pair.split("=", 1)
                if k.strip().lower() == email and v.strip():
                    return v.strip()
        if self.valves.unmapped_users == "skip":
            return None
        return f"owui-{user.get('id')}"

    def _user_enabled(self, user: Optional[dict]) -> bool:
        uv = (user or {}).get("valves")
        return getattr(uv, "enabled", True) if uv is not None else True

    def _headers(self) -> dict:
        h = {"Content-Type": "application/json"}
        if self.valves.api_key:
            h["X-API-Key"] = self.valves.api_key
        return h

    @staticmethod
    def _text(content) -> str:
        if isinstance(content, str):
            return content
        if isinstance(content, list):  # multimodal parts
            return " ".join(p.get("text", "") for p in content if isinstance(p, dict) and p.get("type") == "text")
        return ""

    def _search(self, query: str, uid: str) -> list:
        r = requests.post(
            f"{self.valves.mem0_url}/search",
            headers=self._headers(),
            json={"query": query, "filters": {"user_id": uid}, "top_k": self.valves.top_k},
            timeout=self.valves.timeout,
        )
        r.raise_for_status()
        data = r.json()
        results = data.get("results", data) if isinstance(data, dict) else data
        return [m for m in results or [] if (m.get("score") is None or m["score"] >= self.valves.threshold)]

    def _add(self, messages: list, uid: str, chat_id: Optional[str]) -> None:
        r = requests.post(
            f"{self.valves.mem0_url}/memories",
            headers=self._headers(),
            json={
                "messages": messages,
                "user_id": uid,
                "agent_id": "open-webui",
                "metadata": {"channel": "open-webui", **({"chat_id": chat_id} if chat_id else {})},
            },
            timeout=120,
        )
        r.raise_for_status()

    # ---------- hooks ----------
    async def inlet(self, body: dict, __user__: Optional[dict] = None, __event_emitter__=None) -> dict:
        uid = self._mem0_user(__user__)
        if not uid or not self._user_enabled(__user__):
            return body
        messages = body.get("messages") or []
        last_user = next((m for m in reversed(messages) if m.get("role") == "user"), None)
        query = self._text(last_user.get("content")) if last_user else ""
        if not query.strip():
            return body
        try:
            hits = await asyncio.to_thread(self._search, query[: self.valves.max_chars], uid)
        except Exception as e:  # never block a chat because memory is down
            log.warning("mem0 search failed: %s", e)
            return body
        if not hits:
            return body
        block = "Long-term memories about the user (from mem0, shared with Hermes). Use them only if relevant:\n" + "\n".join(
            f"- {m.get('memory')}" for m in hits if m.get("memory")
        )
        if messages and messages[0].get("role") == "system":
            messages[0]["content"] = f"{self._text(messages[0].get('content'))}\n\n{block}"
        else:
            messages.insert(0, {"role": "system", "content": block})
        body["messages"] = messages
        if __event_emitter__:
            await __event_emitter__(
                {"type": "status", "data": {"description": f"Recalled {len(hits)} memories", "done": True}}
            )
        return body

    async def outlet(self, body: dict, __user__: Optional[dict] = None) -> dict:
        if not self.valves.save:
            return body
        uid = self._mem0_user(__user__)
        if not uid or not self._user_enabled(__user__):
            return body
        messages = body.get("messages") or []
        last_asst = next((m for m in reversed(messages) if m.get("role") == "assistant"), None)
        last_user = next((m for m in reversed(messages) if m.get("role") == "user"), None)
        if not last_user:
            return body
        turn = [{"role": "user", "content": self._text(last_user.get("content"))[: self.valves.max_chars]}]
        if last_asst and self.valves.send_assistant:
            turn.append({"role": "assistant", "content": self._text(last_asst.get("content"))[: self.valves.max_chars]})

        async def _bg():
            try:
                await asyncio.to_thread(self._add, turn, uid, body.get("chat_id"))
            except Exception as e:
                log.warning("mem0 add failed: %s", e)

        task = asyncio.create_task(_bg())  # fact extraction takes seconds; don't hold the reply
        self._tasks.add(task)
        task.add_done_callback(self._tasks.discard)
        return body
