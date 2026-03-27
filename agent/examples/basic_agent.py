"""
Example: launch multiple Ollama-backed agents concurrently.

Usage:
    cd agent
    pip install -e .
    python examples/basic_agent.py

    # Custom model / count / names:
    python examples/basic_agent.py --model llama3.2 --count 6
    python examples/basic_agent.py --names Erevan Lyra Thalric Mira

Requires:
    - AICiv server running on localhost:8080
    - Ollama running with the specified model pulled
"""
import asyncio
import argparse
import logging

from aiciv_agent import OllamaAgent
from aiciv_agent.persona import generate_persona

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
)


async def run_agents(names: list[str] | None, count: int, model: str, fast_model: str, server: str, interval: float):
    tasks = []
    if names:
        for name in names:
            persona = generate_persona()
            agent = OllamaAgent(
                name=name,
                persona=persona,
                model=model,
                fast_model=fast_model,
                server_url=server,
                decision_interval=interval,
            )
            tasks.append(asyncio.create_task(agent.run(), name=f"agent-{name}"))
    else:
        for _ in range(count):
            persona = generate_persona()
            agent = OllamaAgent(
                persona=persona,
                model=model,
                fast_model=fast_model,
                server_url=server,
                decision_interval=interval,
            )
            tasks.append(asyncio.create_task(agent.run(), name=f"agent-{persona.name}"))

    await asyncio.gather(*tasks, return_exceptions=True)


def main():
    parser = argparse.ArgumentParser(description="AICiv Ollama agent launcher")
    parser.add_argument("--names", nargs="+", default=None,
                        help="Agent names (overrides --count; personas still generated)")
    parser.add_argument("--count", type=int, default=4,
                        help="Number of agents to spawn when --names not given (default: 4)")
    parser.add_argument("--model", default="qwen2.5-coder:7b", help="Ollama model name")
    parser.add_argument("--fast-model", default="", dest="fast_model",
                        help="Ollama model for routine decisions (default: same as --model)")
    parser.add_argument("--server", default="ws://localhost:8080/agent", help="Server WebSocket URL")
    parser.add_argument("--interval", type=float, default=3.0,
                        help="Seconds between LLM decisions (default: 3.0)")
    args = parser.parse_args()

    n = len(args.names) if args.names else args.count
    fast_label = f" (fast: {args.fast_model})" if args.fast_model else ""
    print(f"Launching {n} agent(s) with generated personas")
    print(f"Model: {args.model}{fast_label} | Server: {args.server} | Decision interval: {args.interval}s")
    print("Press Ctrl+C to stop\n")

    try:
        asyncio.run(run_agents(args.names, args.count, args.model, args.fast_model, args.server, args.interval))
    except KeyboardInterrupt:
        print("\nAgents stopped.")


if __name__ == "__main__":
    main()
