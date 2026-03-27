"""Tests for speech deduplication across all response paths."""
import asyncio
from unittest.mock import AsyncMock, patch

import pytest

from aiciv_agent.ollama_agent import OllamaAgent
from aiciv_agent.protocol import (
    ActionBody,
    AgentResponse,
    Perception,
    SelfInfo,
    Vec2,
    ItemStack,
    Equipment,
    FactionRef,
    Surroundings,
    VisibleArea,
    AgentInfo,
    ResourceInfo,
    AgentMemory,
    WorldTime,
    ChatMsg,
)
from aiciv_agent.persona import generate_persona


# ── Helpers ──────────────────────────────────────────────────────────────────

def _make_perception(
    tick: int = 1,
    agent_id: str = "100",
    agent_name: str = "TestAgent",
    inventory: list[ItemStack] | None = None,
    hunger: float = 80,
    thirst: float = 80,
    energy: float = 80,
    health: float = 100,
    visible_agents: list[AgentInfo] | None = None,
    visible_resources: list[ResourceInfo] | None = None,
    messages: list[ChatMsg] | None = None,
    faction: FactionRef | None = None,
) -> Perception:
    return Perception(
        type="perception",
        tick=tick,
        time=WorldTime(hour=12.0, day=1, weather="clear"),
        self_=SelfInfo(
            id=agent_id,
            name=agent_name,
            position=Vec2(x=0, y=0),
            health=health,
            hunger=hunger,
            thirst=thirst,
            energy=energy,
            inventory=inventory or [],
            equipment=Equipment(),
            faction=faction,
        ),
        surroundings=Surroundings(current_biome="grassland", nearby_biomes=[]),
        visible=VisibleArea(
            agents=visible_agents or [],
            resources=visible_resources or [],
            buildings=[],
            items=[],
        ),
        messages=messages or [],
        events=[],
        memory=AgentMemory(),
    )


def _make_agent(**kwargs) -> OllamaAgent:
    """Create an OllamaAgent without connecting to anything."""
    agent = OllamaAgent(
        name="TestAgent",
        persona=generate_persona(),
        model="test-model",
        decision_interval=1.0,
        **kwargs,
    )
    agent._agent_id = "100"
    return agent


# ── _dedup_speech unit tests ─────────────────────────────────────────────────

class TestDedupSpeech:
    def test_first_speech_passes_through(self):
        agent = _make_agent()
        resp = AgentResponse(action=ActionBody(kind="wait"), speak="hello")
        result = agent._dedup_speech(resp)
        assert result.speak == "hello"

    def test_duplicate_speech_suppressed(self):
        agent = _make_agent()
        resp1 = AgentResponse(action=ActionBody(kind="wait"), speak="hello")
        agent._dedup_speech(resp1)

        resp2 = AgentResponse(action=ActionBody(kind="wait"), speak="hello")
        result = agent._dedup_speech(resp2)
        assert result.speak == ""

    def test_different_speech_passes(self):
        agent = _make_agent()
        agent._dedup_speech(AgentResponse(action=ActionBody(kind="wait"), speak="hello"))

        resp = AgentResponse(action=ActionBody(kind="wait"), speak="goodbye")
        result = agent._dedup_speech(resp)
        assert result.speak == "goodbye"

    def test_empty_speech_ignored(self):
        agent = _make_agent()
        resp = AgentResponse(action=ActionBody(kind="wait"), speak="")
        result = agent._dedup_speech(resp)
        assert result.speak == ""
        assert len(agent._recent_speech) == 0

    def test_rolling_window_of_five(self):
        agent = _make_agent()
        for i in range(6):
            agent._dedup_speech(
                AgentResponse(action=ActionBody(kind="wait"), speak=f"msg{i}")
            )
        assert len(agent._recent_speech) == 5
        # msg0 should have been evicted — reusing it should pass
        resp = AgentResponse(action=ActionBody(kind="wait"), speak="msg0")
        result = agent._dedup_speech(resp)
        assert result.speak == "msg0"

    def test_original_response_not_mutated(self):
        agent = _make_agent()
        agent._dedup_speech(AgentResponse(action=ActionBody(kind="wait"), speak="hello"))
        original = AgentResponse(action=ActionBody(kind="wait"), speak="hello")
        result = agent._dedup_speech(original)
        # result should be a new object with speak=""
        assert result.speak == ""
        # original should be unchanged
        assert original.speak == "hello"


# ── Fallback speech dedup integration tests ──────────────────────────────────

class TestFallbackSpeechDedup:
    def test_faction_invite_fires_join_with_speech(self):
        """Pending faction invite triggers join_faction with speech on next decide()."""
        agent = _make_agent()
        # Inject a pending faction invite (simulates on_faction_invite callback)
        agent._pending_faction_invite = {
            "faction_id": "f1",
            "faction_name": "Ironhold",
            "from_name": "Alice",
        }
        perc = _make_perception(hunger=90, thirst=90)

        result = asyncio.get_event_loop().run_until_complete(agent.decide(perc))
        assert result is not None
        assert result.action.kind == "join_faction"
        assert result.action.faction_id == "f1"
        assert result.speak != ""

    def test_faction_invite_cleared_after_fire(self):
        """Faction invite is consumed on first decide — does not fire again."""
        agent = _make_agent()
        agent._pending_faction_invite = {
            "faction_id": "f1",
            "faction_name": "Ironhold",
            "from_name": "Alice",
        }
        perc = _make_perception(hunger=90, thirst=90)

        result1 = asyncio.get_event_loop().run_until_complete(agent.decide(perc))
        assert result1 is not None
        assert result1.action.kind == "join_faction"

        # Second call — invite consumed, should NOT fire join_faction again
        result2 = asyncio.get_event_loop().run_until_complete(agent.decide(perc))
        assert result2 is None or result2.action.kind != "join_faction"


# ── Self-message filtering tests ─────────────────────────────────────────────

class TestSelfMessageFiltering:
    def test_own_messages_excluded_from_chat_history(self):
        """Agent should not see its own speech echoed back in chat history."""
        agent = _make_agent()
        own_msg = ChatMsg(from_id="100", from_name="TestAgent", text="I said this", tick=5)
        other_msg = ChatMsg(from_id="200", from_name="Other", text="They said this", tick=5)
        perc = _make_perception(
            messages=[own_msg, other_msg],
            inventory=[
                ItemStack(item="fiber", count=15),
                ItemStack(item="berries", count=5),
                ItemStack(item="rope", count=1),
            ],
            hunger=90, thirst=90,
        )
        agent._accumulate_chat(perc)
        prompt = agent._build_prompt(perc)
        assert "They said this" in prompt
        assert "I said this" not in prompt

    def test_own_messages_excluded_across_ticks(self):
        """Same own-message in consecutive perceptions shouldn't leak through."""
        agent = _make_agent()
        own_msg = ChatMsg(from_id="100", from_name="TestAgent", text="My speech", tick=5)
        other_msg = ChatMsg(from_id="200", from_name="Other", text="Response", tick=6)

        # First perception: own message only
        perc1 = _make_perception(
            tick=5, messages=[own_msg],
            inventory=[ItemStack(item="fiber", count=15), ItemStack(item="berries", count=5),
                       ItemStack(item="rope", count=1)],
            hunger=90, thirst=90,
        )
        agent._accumulate_chat(perc1)
        prompt1 = agent._build_prompt(perc1)
        assert "My speech" not in prompt1

        # Second perception: own message + other message (server echoes for 10 ticks)
        perc2 = _make_perception(
            tick=8, messages=[own_msg, other_msg],
            inventory=[ItemStack(item="fiber", count=15), ItemStack(item="berries", count=5),
                       ItemStack(item="rope", count=1)],
            hunger=90, thirst=90,
        )
        agent._accumulate_chat(perc2)
        prompt2 = agent._build_prompt(perc2)
        assert "My speech" not in prompt2
        assert "Response" in prompt2

    def test_other_messages_not_duplicated_across_perceptions(self):
        """Same message appearing in two perceptions should only show once in history."""
        agent = _make_agent()
        msg = ChatMsg(from_id="200", from_name="Other", text="Hello there", tick=5)

        inv = [ItemStack(item="fiber", count=15), ItemStack(item="berries", count=5),
               ItemStack(item="rope", count=1)]

        # First perception with the message
        perc1 = _make_perception(tick=5, messages=[msg], inventory=inv, hunger=90, thirst=90)
        agent._accumulate_chat(perc1)
        agent._build_prompt(perc1)

        # Second perception with same message (within 100-tick server window)
        perc2 = _make_perception(tick=8, messages=[msg], inventory=inv, hunger=90, thirst=90)
        agent._accumulate_chat(perc2)
        prompt2 = agent._build_prompt(perc2)

        # Should appear exactly once in the chat history
        assert prompt2.count("Hello there") == 1


# ── LLM path dedup integration test ─────────────────────────────────────────

class TestLLMPathDedup:
    def _run_llm_decide(self, agent, perc, mock_response):
        """Helper: kick off LLM goal selection, await the background task, then
        call decide() again to pick up the result. Returns the second result."""
        async def _inner():
            with patch.object(agent._ollama, "chat", return_value=mock_response):
                await agent.decide(perc)                  # starts background task
                if agent._pending_goal_task:
                    await agent._pending_goal_task        # wait for LLM to finish
                return await agent.decide(perc)           # pick up LLM result

        return asyncio.get_event_loop().run_until_complete(_inner())

    def test_llm_speech_deduped(self):
        """Speech from LLM that duplicates recent speech should be suppressed."""
        agent = _make_agent()
        agent._recent_speech = ["Already said this"]

        perc = _make_perception(
            inventory=[
                ItemStack(item="fiber", count=15),
                ItemStack(item="berries", count=5),
                ItemStack(item="rope", count=1),
            ],
            hunger=90, thirst=90,
        )

        mock_response = AsyncMock()
        mock_response.message.content = '{"thought":"test","goal":{"type":"wander"},"speak":"Already said this"}'

        result = self._run_llm_decide(agent, perc, mock_response)

        assert result is not None
        assert result.speak == ""

    def test_llm_new_speech_passes(self):
        """New speech from LLM should pass through dedup."""
        agent = _make_agent()

        perc = _make_perception(
            inventory=[
                ItemStack(item="fiber", count=15),
                ItemStack(item="berries", count=5),
                ItemStack(item="rope", count=1),
            ],
            hunger=90, thirst=90,
        )

        mock_response = AsyncMock()
        mock_response.message.content = '{"thought":"test","goal":{"type":"wander"},"speak":"Something new"}'

        result = self._run_llm_decide(agent, perc, mock_response)

        assert result is not None
        assert result.speak == "Something new"
