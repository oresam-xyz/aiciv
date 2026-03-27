"""
Run Claude-powered agents in AICiv.

Usage:
    python examples/claude_agents.py --count 4
    python examples/claude_agents.py --names Aelindra Tormund Lyra Kael
    python examples/claude_agents.py --count 2 --model claude-sonnet-4-5-20250514
"""
from __future__ import annotations
import argparse
import asyncio
import logging
import os
import sys

# Load .env file
env_path = os.path.join(os.path.dirname(__file__), "..", ".env")
if os.path.exists(env_path):
    with open(env_path) as f:
        for line in f:
            line = line.strip()
            if line and not line.startswith("#") and "=" in line:
                key, val = line.split("=", 1)
                os.environ.setdefault(key.strip(), val.strip())

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from aiciv_agent.claude_agent import ClaudeAgent
from aiciv_agent.persona import generate_persona


def main():
    parser = argparse.ArgumentParser(description="Run Claude-powered AICiv agents")
    parser.add_argument("--count", type=int, default=4, help="Number of agents")
    parser.add_argument("--names", nargs="+", help="Agent names (overrides --count)")
    parser.add_argument("--server", default="ws://localhost:8080/agent")
    parser.add_argument("--model", default="claude-haiku-4-5-20251001")
    parser.add_argument("--interval", type=float, default=0.5,
                        help="Decision interval in seconds (LLM only called when goal needed)")
    args = parser.parse_args()

    if args.names:
        names = args.names
    else:
        names = [generate_persona().name for _ in range(args.count)]

    agents = []
    for name in names:
        agent = ClaudeAgent(
            name=name,
            server_url=args.server,
            decision_interval=args.interval,
            model=args.model,
        )
        agents.append(agent)

    print(f"Starting {len(agents)} Claude agent(s): {', '.join(names)}")
    print(f"Model: {args.model}")
    print(f"Watch them at http://localhost:5173")
    print()

    async def run_all():
        await asyncio.gather(*(a.run() for a in agents))

    asyncio.run(run_all())


if __name__ == "__main__":
    logging.basicConfig(
        level=logging.INFO,
        format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
    )
    main()
