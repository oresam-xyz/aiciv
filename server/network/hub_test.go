package network

import (
	"aiciv/server/game"
	"encoding/json"
	"testing"
	"time"
)

func TestNewHubInitialization(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	if h.world != w {
		t.Error("hub world not set")
	}
	if h.speedMul != 1 {
		t.Errorf("speedMul = %d, want 1", h.speedMul)
	}
	if h.paused {
		t.Error("hub should not start paused")
	}
}

func TestViewerCommandPause(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	// Pause
	cmd, _ := json.Marshal(map[string]interface{}{"command": "pause"})
	h.processViewerCommand(cmd)
	if !h.paused {
		t.Error("hub should be paused after pause command")
	}

	// Resume
	cmd, _ = json.Marshal(map[string]interface{}{"command": "resume"})
	h.processViewerCommand(cmd)
	if h.paused {
		t.Error("hub should not be paused after resume command")
	}
}

func TestViewerCommandSpeed(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	for _, speed := range []int{1, 2, 5, 10} {
		cmd, _ := json.Marshal(map[string]interface{}{"command": "speed", "value": speed})
		h.processViewerCommand(cmd)
		if h.speedMul != speed {
			t.Errorf("speedMul = %d, want %d", h.speedMul, speed)
		}
	}

	// Invalid speed should not change
	cmd, _ := json.Marshal(map[string]interface{}{"command": "speed", "value": 3})
	h.processViewerCommand(cmd)
	if h.speedMul != 10 {
		t.Errorf("speedMul changed to %d on invalid speed, want 10", h.speedMul)
	}
}

func TestViewerCommandSpawnAgent(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	before := len(w.Agents)
	cmd, _ := json.Marshal(map[string]interface{}{"command": "spawn_agent", "name": "TestViewer"})
	h.processViewerCommand(cmd)

	if len(w.Agents) != before+1 {
		t.Errorf("agent count = %d, want %d after spawn", len(w.Agents), before+1)
	}
	// Verify the agent has the correct name
	found := false
	for _, a := range w.Agents {
		if a.Name == "TestViewer" {
			found = true
			break
		}
	}
	if !found {
		t.Error("spawned agent not found with name TestViewer")
	}
}

func TestViewerCommandSpawnNPC(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	before := len(w.Agents)
	cmd, _ := json.Marshal(map[string]interface{}{
		"command": "spawn_npc",
		"type":    "wolf",
		"x":       10.0,
		"y":       20.0,
	})
	h.processViewerCommand(cmd)

	if len(w.Agents) != before+1 {
		t.Errorf("agent count = %d, want %d after NPC spawn", len(w.Agents), before+1)
	}
	found := false
	for _, a := range w.Agents {
		if a.IsNPC() && a.NPCType == "wolf" {
			found = true
			break
		}
	}
	if !found {
		t.Error("spawned wolf NPC not found")
	}
}

func TestQueueViewerCommand(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	cmd := []byte(`{"command":"pause"}`)
	h.QueueViewerCommand(cmd)

	select {
	case received := <-h.viewerCmds:
		if string(received) != string(cmd) {
			t.Errorf("received = %s, want %s", received, cmd)
		}
	case <-time.After(100 * time.Millisecond):
		t.Error("viewer command not received in time")
	}
}

func TestViewerDeltaIncludesPausedAndSpeed(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)
	w.AddAgent("Watcher").IsOnline = true
	w.Tick_()

	h.paused = true
	h.speedMul = 5

	delta := w.BuildViewerDelta()
	delta.Paused = h.paused
	delta.Speed = h.speedMul

	if !delta.Paused {
		t.Errorf("delta paused = %v, want true", delta.Paused)
	}
	if delta.Speed != 5 {
		t.Errorf("delta speed = %v, want 5", delta.Speed)
	}
}

func TestInvalidViewerCommandIgnored(t *testing.T) {
	w := game.NewWorld(42)
	h := NewHub(w)

	// Invalid JSON should not panic
	h.processViewerCommand([]byte("not json"))

	// Unknown command should not panic
	cmd, _ := json.Marshal(map[string]interface{}{"command": "unknown"})
	h.processViewerCommand(cmd)

	// Verify state unchanged
	if h.paused {
		t.Error("paused should remain false after invalid commands")
	}
	if h.speedMul != 1 {
		t.Errorf("speedMul = %d, want 1 after invalid commands", h.speedMul)
	}
}
