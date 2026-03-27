"""
Launch the AICiv Oracle narrator.

Usage:
    cd agent
    pip install -e .                    # basic (no TTS)
    pip install -e ".[oracle]"          # with Kokoro TTS
    python examples/oracle.py
    python examples/oracle.py --model llama3.2:3b --interval 30 --no-tts
"""
import argparse
import asyncio
import logging

from aiciv_agent.oracle_narrator import OllamaOracle

logging.basicConfig(
    level=logging.INFO,
    format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
)


def main() -> None:
    parser = argparse.ArgumentParser(description="AICiv Oracle narrator")
    parser.add_argument("--model", default="llama3.2:3b",
                        help="Ollama model name (default: llama3.2:3b)")
    parser.add_argument("--server", default="ws://localhost:8080/oracle",
                        help="Oracle WebSocket URL")
    parser.add_argument("--interval", type=float, default=30.0,
                        help="Periodic narration interval in seconds (default: 30)")
    parser.add_argument("--voice", default="af_sky",
                        help="Kokoro TTS voice (default: af_sky)")
    parser.add_argument("--no-tts", action="store_true", dest="no_tts",
                        help="Disable TTS audio generation")
    args = parser.parse_args()

    print(f"AICiv Oracle | model={args.model} | server={args.server}")
    print(f"Interval: {args.interval}s | TTS: {'disabled' if args.no_tts else 'enabled'}")
    print("Press Ctrl+C to stop\n")

    oracle = OllamaOracle(
        model=args.model,
        tts_voice=args.voice,
        server_url=args.server,
        commentary_interval=args.interval,
        use_tts=not args.no_tts,
    )

    try:
        asyncio.run(oracle.run())
    except KeyboardInterrupt:
        print("\nOracle stopped.")


if __name__ == "__main__":
    main()
