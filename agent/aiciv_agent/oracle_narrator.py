"""
OllamaOracle — LLM-backed oracle narrator with optional Kokoro TTS.

Usage:
    oracle = OllamaOracle(model="llama3.2:3b")
    asyncio.run(oracle.run())
"""
from __future__ import annotations
import asyncio
import base64
import io
import json
import logging
from typing import Any

import ollama

from .oracle_client import OracleClient

logger = logging.getLogger("aiciv.oracle.narrator")

# ── LLM schemas ───────────────────────────────────────────────────────────────

_NARRATION_SCHEMA = {
    "type": "object",
    "properties": {
        "narration": {
            "type": "string",
            "description": "1-3 dramatic sentences narrating the event or world state.",
        },
        "dramatic": {
            "type": "boolean",
            "description": "True only for truly momentous events: deaths, faction births/deaths, major inventions.",
        },
        "intervene": {
            "description": "Optional divine intervention. null to do nothing.",
            "oneOf": [
                {"type": "null"},
                {
                    "type": "object",
                    "properties": {
                        "command": {
                            "type": "string",
                            "enum": ["set_weather", "grant_item", "send_message_to_agent"],
                        },
                        "reason": {"type": "string"},
                        "agent_id": {"type": "string"},
                        "item_id": {"type": "string"},
                        "count": {"type": "integer"},
                        "weather": {"type": "string", "enum": ["clear", "cloudy", "rain", "storm"]},
                        "message": {"type": "string"},
                    },
                    "required": ["command", "reason"],
                },
            ],
        },
    },
    "required": ["narration", "dramatic", "intervene"],
}

_EVENT_SYSTEM = (
    "You are the omniscient narrator of a civilization simulation — ancient, impartial, "
    "and awe-inspiring. You observe mortal struggles from above. "
    "Speak in 1-3 sentences. Be evocative and dramatic but concise. "
    "You may suggest a rare divine intervention only when truly warranted."
)

_PERIODIC_SYSTEM = (
    "You are the omniscient narrator of a civilization simulation. "
    "Every 30 seconds you survey all and offer a brief world-state narration. "
    "1-2 sentences capturing the current mood and state of civilization."
)


class OllamaOracle(OracleClient):
    """Oracle narrator backed by a local Ollama LLM and optional Kokoro TTS."""

    def __init__(
        self,
        model: str = "llama3.2:3b",
        tts_voice: str = "af_sky",
        server_url: str = "ws://localhost:8080/oracle",
        commentary_interval: float = 30.0,
        reconnect: bool = True,
        use_tts: bool = True,
    ):
        super().__init__(
            server_url=server_url,
            commentary_interval=commentary_interval,
            reconnect=reconnect,
        )
        self.model = model
        self.tts_voice = tts_voice
        self.use_tts = use_tts
        self._tts_available: bool | None = None  # None = not yet tested
        self._ollama = ollama.AsyncClient()

    # ── Subclass overrides ────────────────────────────────────────────────────

    async def narrate_event(
        self, event: dict, world_summary: str
    ) -> tuple[str, bool, str | None] | None:
        event_type = event.get("type", "")
        event_desc = event.get("description", "")

        prompt = (
            f"World state:\n{world_summary}\n\n"
            f"Event: [{event_type}] {event_desc}\n\n"
            "Narrate this event as the Oracle."
        )
        result = await self._llm_narrate(_EVENT_SYSTEM, prompt)
        if not result:
            return None

        text: str = result.get("narration", "").strip()
        dramatic: bool = bool(result.get("dramatic", False))
        if not text:
            return None

        # Optional divine intervention
        intervene = result.get("intervene")
        if intervene and isinstance(intervene, dict):
            cmd = intervene.get("command", "")
            if cmd:
                kwargs: dict[str, Any] = {k: v for k, v in intervene.items()
                                          if k not in ("command", "reason")}
                await self.send_god_command(cmd, **kwargs)

        audio_b64 = await asyncio.get_event_loop().run_in_executor(None, self._tts, text)
        return text, dramatic, audio_b64

    async def narrate_periodic(
        self, world_summary: str
    ) -> tuple[str, str | None] | None:
        prompt = (
            f"Current world state:\n{world_summary}\n\n"
            "Give a brief periodic world-survey narration."
        )
        result = await self._llm_narrate(_PERIODIC_SYSTEM, prompt)
        if not result:
            return None

        text = result.get("narration", "").strip()
        if not text:
            return None

        audio_b64 = await asyncio.get_event_loop().run_in_executor(None, self._tts, text)
        return text, audio_b64

    # ── LLM ───────────────────────────────────────────────────────────────────

    async def _llm_narrate(self, system: str, prompt: str) -> dict | None:
        try:
            response = await self._ollama.chat(
                model=self.model,
                messages=[
                    {"role": "system", "content": system},
                    {"role": "user", "content": prompt},
                ],
                format=_NARRATION_SCHEMA,
                options={"temperature": 0.85, "num_predict": 256},
            )
            return json.loads(response.message.content)
        except Exception as e:
            logger.error("[oracle] LLM error: %s", e)
            return None

    # ── TTS ───────────────────────────────────────────────────────────────────

    def _tts(self, text: str) -> str | None:
        """
        Run Kokoro TTS synchronously (called via executor).
        Returns base64-encoded WAV or None if TTS is unavailable.
        Gracefully degrades: oracle still works without Kokoro installed.
        """
        if not self.use_tts:
            return None
        if self._tts_available is False:
            return None

        try:
            from kokoro import KPipeline  # type: ignore
        except ImportError:
            logger.info("[oracle] kokoro not installed — TTS disabled. "
                        "Install with: pip install 'aiciv-agent[oracle]'")
            self._tts_available = False
            return None

        try:
            import numpy as np          # type: ignore
            import soundfile as sf      # type: ignore

            pipeline = KPipeline(lang_code="a")
            chunks = []
            for _, _, audio in pipeline(text, voice=self.tts_voice):
                chunks.append(audio)
            if not chunks:
                return None

            combined = np.concatenate(chunks)
            buf = io.BytesIO()
            sf.write(buf, combined, 24000, format="WAV", subtype="PCM_16")
            buf.seek(0)
            self._tts_available = True
            return base64.b64encode(buf.read()).decode("ascii")
        except Exception as e:
            logger.warning("[oracle] TTS error: %s", e)
            self._tts_available = False
            return None
