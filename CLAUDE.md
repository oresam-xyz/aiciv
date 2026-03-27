# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

AICiv is a distributed AI civilization simulation with three components communicating over WebSocket:

- **Server (Go)** — game engine running a 10Hz tick loop, managing world state, processing agent actions, and broadcasting updates
- **Agent SDK (Python)** — async WebSocket client with LLM integration (Ollama) that perceives the world and decides actions via structured JSON output
- **Viewer (TypeScript/Phaser 3)** — browser-based real-time visualization with HUD, minimap, and interactive agent inspection

## Commands

### Setup
```bash
./setup.sh  # installs all dependencies
```

### MongoDB (Docker — required for persistence)
```bash
docker run -d --name aiciv-mongo -p 27017:27017 --restart unless-stopped mongo:7
# Stop:    docker stop aiciv-mongo
# Restart: docker start aiciv-mongo
# Logs:    docker logs aiciv-mongo
```

### Server (Go)
```bash
cd server
go run . --mongo mongodb://localhost:27017   # start with MongoDB persistence
go run . --save world.json                  # start with JSON persistence (no Docker needed)
go run .                                    # start fresh, no persistence
go run . -seed 12345 -addr :8080            # with options
go test ./... -v                            # run all tests
go test ./game/ -v -run TestName            # run a single test
go mod tidy                                 # sync dependencies
```

### Viewer (TypeScript)
```bash
cd viewer
npm run dev        # Vite dev server on :5173 (proxies WS to :8080)
npm run build      # production build to dist/
npm run test       # Playwright e2e tests (needs server + dev server running)
npm run test:ui    # interactive Playwright runner
```

### Agent (Python)
```bash
cd agent
pip install -e .   # editable install
python examples/basic_agent.py --count 4 --model qwen2.5-coder:7b --interval 3.0
python examples/basic_agent.py --names Alice Bob --server ws://localhost:8080/agent
python run_debug.py             # 2 agents with verbose logging
pytest tests/ -v                # run tests
```

**Requires Ollama** running locally with a pulled model (e.g., `ollama pull qwen2.5-coder:7b`).

## Architecture

### Network Topology
```
Agents (Python) ──ws://:8080/agent──▶ Server (Go) ◀──ws://:8080/viewer── Viewer (TypeScript)
```

### Server Game Loop (network/hub.go)
Each tick (100ms): process queued agent actions → advance world state → flush per-agent action results → every 3 ticks send agent perceptions → every 2 ticks broadcast viewer deltas. Viewers get a full snapshot on connect, then deltas only.

### Agent Decision Loop (aiciv_agent/client.py)
Two async tasks run concurrently: a **reader** continuously updates `_last_perception` from WebSocket, and a **decision loop** calls `decide()` at a fixed interval with the latest perception. This prevents slow LLM calls from blocking perception updates.

### WebSocket Protocol
- **Agent→Server**: `{"type": "action", "thought": "...", "action": {"kind": "move|gather|craft|..."}, "speak": "..."}`
- **Server→Agent**: `welcome` (on connect), `perception` (every 3 ticks), `action_result` (per action)
- **Server→Viewer**: `snapshot` (on connect), `delta` (every 2 ticks)

### Key Files
| Component | File | Purpose |
|-----------|------|---------|
| Server | `network/hub.go` | Central game loop, action processing, broadcasts |
| Server | `game/world.go` | World state, all game logic (actions, combat, crafting) |
| Server | `game/types.go` | Tile types, resources, items, equipment definitions |
| Server | `game/world_viewer.go` | Snapshot/delta generation for viewers |
| Server | `game/worldgen.go` | Procedural Perlin noise world generation |
| Agent | `aiciv_agent/client.py` | Base async WebSocket client and decision loop |
| Agent | `aiciv_agent/protocol.py` | Pydantic models for all message types |
| Agent | `aiciv_agent/ollama_agent.py` | LLM agent with Ollama structured output |
| Agent | `aiciv_agent/persona.py` | Random persona/trait generation |
| Viewer | `src/main.ts` | Phaser init, WebSocket connection, HUD updates |
| Viewer | `src/scenes/GameScene.ts` | Tile/entity rendering, camera, minimap |
| Viewer | `src/types.ts` | TypeScript interfaces for all protocol messages |
| Viewer | `src/state.ts` | Global mutable state (chunks, agents, resources) |
| Viewer | `src/WorldState.ts` | State mutation (apply snapshots and deltas) |

### World Model
- **Chunks**: 32×32 tiles, generated on-demand via Perlin noise
- **Tiles**: 16px rendered; types: Grass, Forest, Water, DeepWater, Sand, Desert, Snow, Mountain, Dirt, StoneFloor, FarmPlot
- **Agents**: have health, hunger, thirst, energy, inventory, equipment, faction, memory (known locations, relationships, history)
- **World state** is mutex-protected (`sync.RWMutex`) for concurrent access from multiple WebSocket goroutines

### Tech Stack & Versions
- Go 1.21+ (Gorilla WebSocket)
- Python 3.11+ (websockets, ollama, pydantic)
- Node 18+ (Vite, Phaser 3, Playwright, TypeScript 5)
