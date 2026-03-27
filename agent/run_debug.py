"""Debug launcher with verbose logging."""
import logging, asyncio, sys

logging.basicConfig(
    level=logging.DEBUG,
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
    stream=sys.stdout,
)

from aiciv_agent import OllamaAgent
from aiciv_agent.persona import generate_persona

async def main():
    tasks = []
    for _ in range(2):
        persona = generate_persona()
        a = OllamaAgent(
            persona=persona,
            model="qwen2.5-coder:7b",
            decision_interval=3.0,
        )
        tasks.append(asyncio.create_task(a.run()))
    await asyncio.gather(*tasks, return_exceptions=True)

asyncio.run(main())
