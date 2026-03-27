#!/usr/bin/env bash
# AICiv setup script
set -e

echo "=== AICiv Setup ==="

# ─── MongoDB (Docker) ─────────────────────────────────────────────────────────
if ! command -v docker &>/dev/null; then
  echo "[!] Docker not found. Install from https://docs.docker.com/get-docker/"
  echo "    MongoDB persistence will not be available."
else
  echo "[✓] Docker found: $(docker --version)"
  if docker ps --filter name=aiciv-mongo --format '{{.Names}}' | grep -q aiciv-mongo; then
    echo "[✓] MongoDB container already running"
  elif docker ps -a --filter name=aiciv-mongo --format '{{.Names}}' | grep -q aiciv-mongo; then
    docker start aiciv-mongo
    echo "[✓] MongoDB container started"
  else
    docker run -d --name aiciv-mongo -p 27017:27017 --restart unless-stopped mongo:7
    echo "[✓] MongoDB container created and started"
  fi
fi

# ─── Go server ────────────────────────────────────────────────────────────────
if ! command -v go &>/dev/null; then
  echo "[!] Go not found. Install from https://go.dev/dl/ (1.21+)"
  echo "    e.g.: wget https://go.dev/dl/go1.22.0.linux-amd64.tar.gz"
  echo "          sudo tar -C /usr/local -xzf go1.22.0.linux-amd64.tar.gz"
  echo "          export PATH=\$PATH:/usr/local/go/bin"
else
  echo "[✓] Go found: $(go version)"
  cd server
  go mod tidy
  echo "[✓] Server dependencies installed"
  cd ..
fi

# ─── Viewer ───────────────────────────────────────────────────────────────────
if ! command -v node &>/dev/null; then
  echo "[!] Node.js not found. Install from https://nodejs.org/ (18+)"
else
  echo "[✓] Node found: $(node --version)"
  cd viewer
  npm install
  echo "[✓] Viewer dependencies installed"
  cd ..
fi

# ─── Python agent SDK ─────────────────────────────────────────────────────────
if ! command -v python3 &>/dev/null; then
  echo "[!] Python3 not found."
else
  echo "[✓] Python found: $(python3 --version)"
  cd agent
  python3 -m pip install -e . --quiet
  echo "[✓] Agent SDK installed"
  cd ..
fi

echo ""
echo "=== Ready! ==="
echo ""
echo "To run:"
echo "  1. Start server:   cd server && go run . --mongo mongodb://localhost:27017"
echo "  2. Start viewer:   cd viewer && npm run dev   (open http://localhost:5173)"
echo "  3. Start agents:   cd agent && python3 examples/basic_agent.py"
echo ""
echo "Requires Ollama for agents: https://ollama.com"
echo "  ollama pull qwen2.5-coder:7b"
