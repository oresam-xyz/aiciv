"""
Base WebSocket client for AICiv agents.
Subclass this and implement `decide()` to build your agent.
"""
from __future__ import annotations
import asyncio
import json
import logging
import time
from typing import Any

import websockets
from websockets.asyncio.client import ClientConnection

from .protocol import Perception, ActionResult, AgentResponse

logger = logging.getLogger("aiciv.client")


class AgentClient:
    """
    Base agent client. Override `decide()` to implement agent logic.

    Architecture:
    - A reader task continuously reads WebSocket messages and updates
      self._last_perception (always the freshest state).
    - A decision loop calls decide() at a fixed interval using the latest
      perception, so slow LLM calls never cause a backlog.
    """

    def __init__(
        self,
        name: str,
        server_url: str = "ws://localhost:8080/agent",
        reconnect: bool = True,
        decision_interval: float = 0.3,  # seconds between decide() calls
    ):
        self.name = name
        self.server_url = server_url
        self.reconnect = reconnect
        self.decision_interval = decision_interval

        self._agent_id: str | None = None
        self._conn: ClientConnection | None = None
        self._running = False
        self._last_perception: Perception | None = None
        self._last_full_perception: Perception | None = None  # last perception with memory (Opt 3)
        self._perception_event = asyncio.Event()

    @property
    def agent_id(self) -> str | None:
        return self._agent_id

    @property
    def last_perception(self) -> Perception | None:
        return self._last_perception

    async def decide(self, perception: Perception) -> AgentResponse | None:
        """
        Override this. Called whenever a new perception is ready.
        Return None to skip this turn.
        """
        raise NotImplementedError

    async def on_action_result(self, result: ActionResult) -> None:
        if not result.success:
            logger.warning("[%s] action failed: %s", self.name, result.message)

    def get_personality(self) -> dict[str, str] | None:
        """Override to provide personality traits sent during registration."""
        return None

    def on_connect(self) -> None:
        """Called on each (re)connect. Override to reset internal state."""
        pass

    async def on_trade_offer(self, msg: dict) -> None:
        pass

    async def on_faction_invite(self, msg: dict) -> None:
        pass

    async def on_action_complete(self, msg: dict) -> None:
        """Called when the server confirms an action finished. Override to react."""
        pass

    async def _prepare_name(self) -> None:
        """Called once before the first server connection. Override to generate name via LLM."""
        pass

    async def run(self) -> None:
        self._running = True
        delay = 1.0
        while self._running:
            try:
                self._perception_event = asyncio.Event()
                await self._connect_and_run()
                delay = 1.0
            except (ConnectionRefusedError, OSError) as e:
                logger.warning("[%s] connection failed: %s", self.name, e)
            except Exception as e:
                logger.error("[%s] unexpected error: %s", self.name, e, exc_info=True)
            if not self.reconnect or not self._running:
                break
            logger.info("[%s] reconnecting in %.1fs…", self.name, delay)
            await asyncio.sleep(delay)
            delay = min(delay * 2, 30)

    def stop(self) -> None:
        self._running = False

    async def _connect_and_run(self) -> None:
        await self._prepare_name()
        async with websockets.connect(
            self.server_url,
            ping_interval=20,
            ping_timeout=30,
            max_size=2**20,
        ) as conn:
            self._conn = conn
            logger.info("[%s] connected to %s", self.name, self.server_url)

            # Register
            reg_msg: dict[str, Any] = {"type": "register", "name": self.name}
            personality = self.get_personality()
            if personality:
                reg_msg["personality"] = personality
            await conn.send(json.dumps(reg_msg))

            # Welcome
            raw = await conn.recv()
            welcome = json.loads(raw)
            self._agent_id = welcome.get("agent_id")
            self._last_perception = None
            self._last_full_perception = None
            self.on_connect()
            logger.info("[%s] spawned as agent_id=%s at %s",
                        self.name, self._agent_id, welcome.get("position"))

            # Run reader and decision loop concurrently
            reader = asyncio.create_task(self._reader_loop(conn), name=f"{self.name}-reader")
            decider = asyncio.create_task(self._decision_loop(conn), name=f"{self.name}-decider")

            try:
                done, pending = await asyncio.wait(
                    [reader, decider],
                    return_when=asyncio.FIRST_COMPLETED,
                )
                for task in pending:
                    task.cancel()
                    try:
                        await task
                    except (asyncio.CancelledError, Exception):
                        pass
                # Log and re-raise any exception
                for task in done:
                    if not task.cancelled():
                        exc = task.exception()
                        if exc:
                            logger.warning("[%s] task %s exited: %s: %s",
                                           self.name, task.get_name(),
                                           type(exc).__name__, exc)
                            raise exc
            finally:
                reader.cancel()
                decider.cancel()

    async def _reader_loop(self, conn: ClientConnection) -> None:
        """Continuously reads WebSocket messages, updating _last_perception."""
        async for raw_msg in conn:
            if not self._running:
                break
            # Messages may be newline-batched; process all lines
            for line in str(raw_msg).splitlines():
                line = line.strip()
                if not line:
                    continue
                try:
                    msg = json.loads(line)
                except json.JSONDecodeError:
                    continue
                await self._handle_non_perception(conn, msg)

    async def _handle_non_perception(self, conn: ClientConnection, msg: dict) -> None:
        """Handle all message types. Perceptions just update _last_perception."""
        msg_type = msg.get("type")

        if msg_type == "perception":
            try:
                perc = Perception.model_validate(msg)
                # Opt 3: if memory is absent, merge from last full perception
                if perc.memory is None and self._last_full_perception is not None:
                    perc = perc.model_copy(update={"memory": self._last_full_perception.memory})
                else:
                    self._last_full_perception = perc
                self._last_perception = perc
                self._perception_event.set()
            except Exception as e:
                logger.debug("[%s] perception parse error: %s", self.name, e)

        elif msg_type == "action_complete":
            # Server signals action finished — wake the decision loop immediately
            # so the agent can pick its next action without waiting for the timer.
            self._perception_event.set()
            await self.on_action_complete(msg)

        elif msg_type == "action_result":
            try:
                await self.on_action_result(ActionResult.model_validate(msg))
            except Exception:
                pass

        elif msg_type == "trade_offer":
            await self.on_trade_offer(msg)

        elif msg_type == "faction_invite":
            await self.on_faction_invite(msg)

        elif msg_type == "death":
            logger.warning("[%s] died: %s — will reconnect", self.name, msg.get("text", ""))
            await conn.close()

        elif msg_type == "event":
            logger.debug("[%s] event: %s", self.name, msg.get("text", ""))

    async def _decision_loop(self, conn: ClientConnection) -> None:
        """Calls decide() whenever a perception or action_complete event arrives.

        With the event-driven perception system the server already rate-limits
        sends to at most once per 3 ticks (300ms via PerceptionMinGap). There is
        no reason to add an extra sleep here — doing so would delay reactions to
        action_complete and make agents appear idle between events.

        decision_interval is kept as a *minimum* gap only when no event arrives
        (heartbeat path), so it continues to act as a safety throttle.
        """
        _heartbeat_timeout = 15.0

        while self._running:
            # Wait for a perception or action_complete, with heartbeat fallback.
            # Track whether we were woken by a real event or by timeout so we
            # know whether to apply the decision_interval rate-limit.
            woken_by_event = True
            try:
                await asyncio.wait_for(self._perception_event.wait(), timeout=_heartbeat_timeout)
            except asyncio.TimeoutError:
                woken_by_event = False  # heartbeat: apply rate-limit below
            self._perception_event.clear()

            perception = self._last_perception
            if perception is None:
                await asyncio.sleep(0.05)
                continue

            try:
                response = await self.decide(perception)
            except Exception as e:
                logger.error("[%s] decide() error: %s", self.name, e, exc_info=True)
                await asyncio.sleep(self.decision_interval)
                continue

            if response is not None:
                await self._send_response(conn, response)

            # Only rate-limit on the heartbeat path (no event arrived).
            # When woken by a real event, return to waiting immediately — the
            # server's PerceptionMinGap (300ms) already handles pacing.
            if not woken_by_event:
                await asyncio.sleep(self.decision_interval)

    async def _send_response(self, conn: ClientConnection, response: AgentResponse) -> None:
        try:
            await conn.send(response.model_dump_json(exclude_none=True))
        except Exception as e:
            logger.error("[%s] send error: %s", self.name, e)

    async def send_raw(self, msg: dict) -> None:
        if self._conn:
            await self._conn.send(json.dumps(msg))
