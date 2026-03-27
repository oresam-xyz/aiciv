package main

import (
	"aiciv/server/game"
	"aiciv/server/network"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
	ReadBufferSize:  4096,
	WriteBufferSize: 8192,
}

func main() {
	addr := flag.String("addr", ":8080", "server address")
	seed := flag.Int64("seed", time.Now().UnixNano(), "world seed")
	savePath := flag.String("save", "", "save file path (enables persistence)")
	autosave := flag.Int("autosave", 300, "auto-save interval in seconds (0 to disable)")
	agentModel := flag.String("agent-model", "qwen2.5-coder:7b", "Ollama model for auto-launched agents")
	agentInterval := flag.Float64("agent-interval", 3.0, "decision interval for auto-launched agents (seconds)")
	noAutoAgents := flag.Bool("no-auto-agents", false, "disable auto-launching agents from save file")
	flag.Parse()

	var world *game.World

	// Load from save file if it exists
	if *savePath != "" {
		if _, err := os.Stat(*savePath); err == nil {
			log.Printf("Loading world from %s", *savePath)
			w, err := game.LoadWorld(*savePath)
			if err != nil {
				log.Fatalf("Failed to load save: %v", err)
			}
			world = w
			log.Printf("World loaded (tick: %d)", world.Tick)
		}
	}

	if world == nil {
		log.Printf("AICiv server starting on %s (seed: %d)", *addr, *seed)
		world = game.NewWorld(*seed)
	}

	hub := network.NewHub(world)
	go hub.Run()

	// Auto-launch Python agents for saved non-NPC agents
	var agentCmd *exec.Cmd
	if !*noAutoAgents {
		names := world.SavedAgentNames()
		if len(names) > 0 {
			agentCmd = launchAgents(names, *addr, *agentModel, *agentInterval)
		}
	}

	// Auto-save goroutine
	if *savePath != "" && *autosave > 0 {
		go func() {
			ticker := time.NewTicker(time.Duration(*autosave) * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				if err := world.Save(*savePath); err != nil {
					log.Printf("Auto-save failed: %v", err)
				} else {
					log.Printf("Auto-saved to %s", *savePath)
				}
			}
		}()
	}

	// Graceful shutdown: save on SIGINT/SIGTERM, kill agent subprocess
	{
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			if agentCmd != nil && agentCmd.Process != nil {
				log.Printf("Stopping agent subprocess (pid %d)...", agentCmd.Process.Pid)
				agentCmd.Process.Signal(syscall.SIGTERM)
			}
			if *savePath != "" {
				log.Printf("Shutting down, saving to %s...", *savePath)
				if err := world.Save(*savePath); err != nil {
					log.Printf("Save on shutdown failed: %v", err)
				} else {
					log.Printf("Saved successfully")
				}
			}
			os.Exit(0)
		}()
	}

	// Agent WebSocket endpoint
	http.HandleFunc("/agent", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("agent upgrade error: %v", err)
			return
		}
		ac := network.NewAgentConn(hub, conn)
		go ac.Serve()
	})

	// Viewer WebSocket endpoint
	http.HandleFunc("/viewer", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("viewer upgrade error: %v", err)
			return
		}
		vc := network.NewViewerConn(hub, conn)
		go vc.Serve()
	})

	// Serve viewer static files
	http.Handle("/", http.FileServer(http.Dir("../viewer/dist")))

	// Health check
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	log.Printf("Agent WS:  ws://%s/agent", *addr)
	log.Printf("Viewer WS: ws://%s/viewer", *addr)
	log.Printf("Viewer:    http://%s/", *addr)
	if *savePath != "" {
		log.Printf("Save file: %s (auto-save every %ds)", *savePath, *autosave)
	}

	log.Fatal(http.ListenAndServe(*addr, nil))
}

// launchAgents starts a Python agent subprocess for the given agent names.
// It waits briefly for the server to be ready before connecting.
func launchAgents(names []string, addr, model string, interval float64) *exec.Cmd {
	// Build WebSocket URL from server address
	host := addr
	if strings.HasPrefix(host, ":") {
		host = "localhost" + host
	}
	wsURL := fmt.Sprintf("ws://%s/agent", host)

	args := []string{
		"examples/basic_agent.py",
		"--names",
	}
	args = append(args, names...)
	args = append(args, "--model", model)
	args = append(args, "--server", wsURL)
	args = append(args, "--interval", fmt.Sprintf("%.1f", interval))

	cmd := exec.Command("python", args...)
	cmd.Dir = "../agent"
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	// Use process group so we can kill the whole tree
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	go func() {
		// Give the HTTP server a moment to start
		time.Sleep(500 * time.Millisecond)
		log.Printf("Auto-launching %d agent(s): %s", len(names), strings.Join(names, ", "))
		log.Printf("Agent command: python %s", strings.Join(args, " "))
		if err := cmd.Start(); err != nil {
			log.Printf("Failed to launch agents: %v", err)
			return
		}
		log.Printf("Agent subprocess started (pid %d)", cmd.Process.Pid)
		if err := cmd.Wait(); err != nil {
			log.Printf("Agent subprocess exited: %v", err)
		}
	}()

	return cmd
}
