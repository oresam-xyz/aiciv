package main

import (
	"aiciv/server/game"
	"aiciv/server/network"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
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

	// Graceful shutdown: save on SIGINT/SIGTERM
	if *savePath != "" {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sigCh
			log.Printf("Shutting down, saving to %s...", *savePath)
			if err := world.Save(*savePath); err != nil {
				log.Printf("Save on shutdown failed: %v", err)
			} else {
				log.Printf("Saved successfully")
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
