"""
Base Oracle client for AICiv — omniscient observer with LLM narration.

Connects to ws://host:8080/oracle and receives the full viewer stream
(snapshot + deltas). Does NOT use the agent protocol.

Override narrate_event() and narrate_periodic() in subclasses.
"""
from __future__ import annotations
import asyncio
import json
import logging
from typing import Any

import websockets
from websockets.asyncio.client import ClientConnection

logger = logging.getLogger("aiciv.oracle")


class OracleClient:
    """
    Standalone Oracle client. NOT a subclass of AgentClient — different protocol.

    Receives the full viewer stream (snapshot + deltas), maintains a lightweight
    world summary, and drives two narration loops:
      - Reactive: fires immediately when notable world events arrive.
      - Periodic: summarises the world every commentary_interval seconds.
    """

    NOTABLE_EVENTS = {"death", "faction_formed", "faction_dissolved", "invention"}

    def __init__(
        self,
        server_url: str = "ws://localhost:8080/oracle",
        commentary_interval: float = 30.0,
        reconnect: bool = True,
    ):
        self.server_url = server_url
        self.commentary_interval = commentary_interval
        self.reconnect = reconnect

        self._world_summary: dict = {}
        self._event_queue: asyncio.Queue = asyncio.Queue()
        self._conn: ClientConnection | None = None
        self._running = False
        self._snapshot_received: asyncio.Event = asyncio.Event()

    # ── Lifecycle ─────────────────────────────────────────────────────────────

    async def run(self) -> None:
        self._running = True
        delay = 1.0
        while self._running:
            try:
                self._snapshot_received = asyncio.Event()
                await self._connect_and_run()
                delay = 1.0
            except (ConnectionRefusedError, OSError) as e:
                logger.warning("[oracle] connection failed: %s", e)
            except Exception as e:
                logger.error("[oracle] unexpected error: %s", e, exc_info=True)
            if not self.reconnect or not self._running:
                break
            logger.info("[oracle] reconnecting in %.1fs…", delay)
            await asyncio.sleep(delay)
            delay = min(delay * 2, 30)

    def stop(self) -> None:
        self._running = False

    async def _connect_and_run(self) -> None:
        async with websockets.connect(
            self.server_url,
            ping_interval=20,
            ping_timeout=30,
            max_size=4 * 2**20,  # 4 MB — snapshot + audio base64 can be large
        ) as conn:
            self._conn = conn
            logger.info("[oracle] connected to %s", self.server_url)

            reader = asyncio.create_task(self._reader_loop(conn), name="oracle-reader")
            narrator = asyncio.create_task(self._narrator_loop(conn), name="oracle-narrator")

            try:
                done, pending = await asyncio.wait(
                    [reader, narrator],
                    return_when=asyncio.FIRST_COMPLETED,
                )
                for task in pending:
                    task.cancel()
                    try:
                        await task
                    except (asyncio.CancelledError, Exception):
                        pass
                for task in done:
                    if not task.cancelled():
                        exc = task.exception()
                        if exc:
                            raise exc
            finally:
                reader.cancel()
                narrator.cancel()

    # ── Reader ────────────────────────────────────────────────────────────────

    async def _reader_loop(self, conn: ClientConnection) -> None:
        async for raw_msg in conn:
            if not self._running:
                break
            try:
                msg = json.loads(raw_msg)
            except json.JSONDecodeError:
                continue

            msg_type = msg.get("type")
            if msg_type == "snapshot":
                self._apply_snapshot(msg)
                self._snapshot_received.set()
                logger.debug("[oracle] snapshot received tick=%s", msg.get("tick"))
            elif msg_type == "delta":
                self._apply_delta(msg)

    def _apply_snapshot(self, msg: dict) -> None:
        agents = {a["id"]: a for a in msg.get("agents", [])}
        factions = {f["id"]: f for f in msg.get("factions", [])}
        self._world_summary = {
            "tick": msg.get("tick", 0),
            "time": msg.get("time", {}),
            "agents": agents,
            "factions": factions,
            "recent_events": [],
            "recent_chat": [c["text"] for c in msg.get("chat_log", [])[-5:]],
        }

    def _apply_delta(self, msg: dict) -> None:
        ws = self._world_summary
        ws["tick"] = msg.get("tick", ws.get("tick", 0))
        ws["time"] = msg.get("time", ws.get("time", {}))

        # Merge agent updates
        for agent_data in msg.get("agent_updates", []) or []:
            ws["agents"][agent_data["id"]] = agent_data

        # Remove dead/removed entities
        for rid in msg.get("removed_ids", []) or []:
            ws["agents"].pop(rid, None)

        # Merge faction updates
        for f in msg.get("faction_updates", []) or []:
            ws["factions"][f["id"]] = f

        # Queue notable events
        notable = []
        for ev in msg.get("events", []) or []:
            if ev.get("type") in self.NOTABLE_EVENTS:
                notable.append(ev)
                self._event_queue.put_nowait(ev)

        ws["recent_events"] = (ws.get("recent_events", []) + notable)[-10:]

        # Rolling recent chat
        chat = msg.get("chat", []) or []
        ws["recent_chat"] = (
            ws.get("recent_chat", []) + [c["text"] for c in chat]
        )[-10:]

    def _build_world_summary_text(self) -> str:
        ws = self._world_summary
        tick = ws.get("tick", 0)
        time_info = ws.get("time", {})
        hour = time_info.get("hour", 0)
        day = time_info.get("day", 0)
        weather = time_info.get("weather", "clear")
        hh = int(hour)
        mm = int((hour % 1) * 60)

        agents = list(ws.get("agents", {}).values())
        online = [a for a in agents if a.get("is_online") and not a.get("npc_type")]
        factions = list(ws.get("factions", {}).values())
        faction_id_to_name = {f["id"]: f["name"] for f in factions}

        lines = [
            f"Tick {tick} (Day {day}, {hh:02d}:{mm:02d}, {weather.title()}). "
            f"{len(online)} agents online, {len(factions)} factions.",
        ]

        for f in factions[:5]:
            member_count = len(f.get("members", []))
            diplo = f.get("diplomacy", {}) or {}
            hostile_to = [
                faction_id_to_name.get(fid, fid)
                for fid, stance in diplo.items()
                if stance in ("hostile", "war")
            ]
            diplo_str = f", hostile to {', '.join(hostile_to)}" if hostile_to else ""
            lines.append(f"  Faction: {f['name']} [{member_count} members{diplo_str}]")

        # Show agents sorted by health (lowest first — most dramatic)
        notable_agents = sorted(online, key=lambda a: a.get("health", 100))[:5]
        for a in notable_agents:
            hp = int(a.get("health", 100))
            faction_name = faction_id_to_name.get(a.get("faction_id", ""), "")
            faction_str = f", {faction_name}" if faction_name else ""
            lines.append(f"  Agent: {a['name']} ({a.get('role', 'wanderer')}{faction_str}, {hp}hp)")

        recent_events = (ws.get("recent_events", []) or [])[-5:]
        if recent_events:
            lines.append("Recent events: " + "; ".join(
                e.get("description", "") for e in recent_events
            ))

        recent_chat = (ws.get("recent_chat", []) or [])[-3:]
        if recent_chat:
            lines.append("Chat: " + " | ".join(f'"{c}"' for c in recent_chat))

        return "\n".join(lines)

    # ── Narrator ──────────────────────────────────────────────────────────────

    async def _narrator_loop(self, conn: ClientConnection) -> None:
        try:
            await asyncio.wait_for(self._snapshot_received.wait(), timeout=30.0)
        except asyncio.TimeoutError:
            logger.warning("[oracle] timed out waiting for initial snapshot")
            return

        periodic = asyncio.create_task(self._periodic_narrator(conn), name="oracle-periodic")
        reactive = asyncio.create_task(self._event_narrator(conn), name="oracle-reactive")
        try:
            done, pending = await asyncio.wait(
                [periodic, reactive],
                return_when=asyncio.FIRST_COMPLETED,
            )
            for task in pending:
                task.cancel()
                try:
                    await task
                except (asyncio.CancelledError, Exception):
                    pass
        finally:
            periodic.cancel()
            reactive.cancel()

    async def _periodic_narrator(self, conn: ClientConnection) -> None:
        while self._running:
            await asyncio.sleep(self.commentary_interval)
            if not self._running:
                break
            summary = self._build_world_summary_text()
            try:
                result = await self.narrate_periodic(summary)
                if result:
                    text, audio_b64 = result if isinstance(result, tuple) else (result, None)
                    if text:
                        await self.send_commentary(conn, text, "periodic", dramatic=False,
                                                   audio_b64=audio_b64)
            except Exception as e:
                logger.error("[oracle] periodic narration error: %s", e, exc_info=True)

    async def _event_narrator(self, conn: ClientConnection) -> None:
        while self._running:
            try:
                event = await asyncio.wait_for(self._event_queue.get(), timeout=5.0)
            except asyncio.TimeoutError:
                continue
            summary = self._build_world_summary_text()
            try:
                result = await self.narrate_event(event, summary)
                if result:
                    if isinstance(result, tuple) and len(result) == 3:
                        text, dramatic, audio_b64 = result
                    elif isinstance(result, tuple) and len(result) == 2:
                        text, dramatic = result
                        audio_b64 = None
                    else:
                        text, dramatic, audio_b64 = str(result), False, None
                    if text:
                        await self.send_commentary(conn, text, "major_event",
                                                   dramatic=dramatic, audio_b64=audio_b64)
            except Exception as e:
                logger.error("[oracle] event narration error: %s", e, exc_info=True)

    # ── Send helpers ──────────────────────────────────────────────────────────

    async def send_commentary(
        self,
        conn: ClientConnection,
        text: str,
        event_type: str,
        dramatic: bool,
        audio_b64: str | None = None,
    ) -> None:
        msg: dict[str, Any] = {
            "type": "oracle_commentary",
            "text": text,
            "event_type": event_type,
            "dramatic": dramatic,
            "tick": self._world_summary.get("tick", 0),
        }
        if audio_b64:
            msg["audio"] = audio_b64
        logger.info("[oracle] commentary (%s, dramatic=%s): %s", event_type, dramatic, text[:80])
        try:
            await conn.send(json.dumps(msg))
        except Exception as e:
            logger.error("[oracle] send_commentary error: %s", e)

    async def send_god_command(self, command: str, **kwargs: Any) -> None:
        if self._conn is None:
            logger.warning("[oracle] send_god_command called while disconnected")
            return
        msg = {"type": "oracle_command", "command": command, **kwargs}
        try:
            await self._conn.send(json.dumps(msg))
            logger.info("[oracle] god command: %s %s", command, kwargs)
        except Exception as e:
            logger.error("[oracle] send_god_command error: %s", e)

    # ── Subclass API ──────────────────────────────────────────────────────────

    async def narrate_event(
        self, event: dict, world_summary: str
    ) -> tuple[str, bool, str | None] | None:
        """Override: return (text, is_dramatic, audio_b64_or_None) or None to skip."""
        return None

    async def narrate_periodic(
        self, world_summary: str
    ) -> tuple[str, str | None] | None:
        """Override: return (text, audio_b64_or_None) or None to skip."""
        return None
