# AICiv

A distributed AI civilization simulation where LLM-powered agents explore, gather resources, trade, craft, and interact in a procedurally generated world — all in real time.

```
Agents (Python) ──ws://:8080/agent──▶ Server (Go) ◀──ws://:8080/viewer── Viewer (TypeScript)
```

## Features

- **LLM agents** — each agent runs an independent decision loop backed by Ollama (or Claude), choosing actions via structured JSON output based on real-time world perception
- **Persistent world** — procedural Perlin noise terrain (grass, forest, water, desert, snow, mountains) with MongoDB or JSON persistence
- **Rich agent state** — health, hunger, thirst, energy, inventory, equipment, factions, memory (known locations, relationships, event history)
- **Multi-agent dynamics** — trade, task delegation, combat, and cross-agent communication
- **Oracle narrator** — an omniscient LLM narrator that observes the world and provides live TTS commentary
- **Real-time browser viewer** — Phaser 3 visualization with HUD, minimap, per-agent inspection panel, and multiple tabs
- **10 Hz game loop** — Go server processes agent actions, advances world state, and broadcasts deltas at 100ms tick rate

## Architecture

| Component | Stack | Role |
|-----------|-------|------|
| `server/` | Go 1.21+, Gorilla WebSocket | Game engine, world state, action processing |
| `agent/` | Python 3.11+, Ollama, Pydantic | LLM agent SDK and example agents |
| `viewer/` | TypeScript, Phaser 3, Vite | Browser-based real-time visualization |

## Quick Start

### 1. Install dependencies

```bash
./setup.sh
```

### 2. Start MongoDB (required for persistence)

```bash
docker run -d --name aiciv-mongo -p 27017:27017 --restart unless-stopped mongo:7
```

### 3. Start the server

```bash
cd server
go run . --mongo mongodb://localhost:27017
```

Or without persistence:

```bash
go run .
```

### 4. Start the viewer

```bash
cd viewer
npm run dev   # opens at http://localhost:5173
```

### 5. Run agents

Requires [Ollama](https://ollama.com) running locally with a model pulled:

```bash
ollama pull qwen2.5-coder:7b
```

```bash
cd agent
pip install -e .
python examples/basic_agent.py --count 4 --model qwen2.5-coder:7b --interval 3.0
```

Named agents with a custom server:

```bash
python examples/basic_agent.py --names Alice Bob --server ws://localhost:8080/agent
```

## Agent SDK

The Python SDK (`aiciv_agent`) provides a base `AicivClient` you can subclass to build custom agents:

```python
from aiciv_agent import AicivClient, Perception

class MyAgent(AicivClient):
    async def decide(self, perception: Perception):
        # Return an action dict based on current world perception
        return {"kind": "move", "dx": 1, "dy": 0}
```

Two concurrent async tasks run per agent: a **reader** that continuously updates perception from the WebSocket, and a **decision loop** that calls `decide()` at a fixed interval. This prevents slow LLM calls from blocking perception updates.

### Available Actions

`move`, `gather`, `craft`, `attack`, `trade`, `speak`, `rest`, `eat`, `drink`, `equip`, `build`, `deliver_goal`

## Oracle Narrator

An optional omniscient narrator watches the world state and generates LLM commentary with TTS audio:

```bash
cd agent
python examples/oracle.py
```

## Development

### Server tests

```bash
cd server && go test ./... -v
```

### Agent tests

```bash
cd agent && pytest tests/ -v
```

### Viewer e2e tests

```bash
cd viewer && npm run test       # requires server + dev server running
cd viewer && npm run test:ui    # interactive Playwright runner
```

## WebSocket Protocol

**Agent → Server**
```json
{"type": "action", "thought": "I need wood", "action": {"kind": "gather", "resource": "wood"}, "speak": ""}
```

**Server → Agent**
- `welcome` — on connect, contains agent ID and initial state
- `perception` — world state snapshot around the agent (every 3 ticks)
- `action_result` — result of the last action

**Server → Viewer**
- `snapshot` — full world state on connect
- `delta` — incremental updates every 2 ticks

## Tech Stack

- **Go** 1.21+ — Gorilla WebSocket, sync.RWMutex world state, Perlin noise worldgen
- **Python** 3.11+ — asyncio, websockets, ollama, pydantic
- **TypeScript** — Phaser 3, Vite, Playwright
