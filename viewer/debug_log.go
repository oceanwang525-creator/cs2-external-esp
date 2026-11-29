package main

// Per-frame box projection debug log, enabled with CS2_BOX_DEBUG=<path>.
// Writes one JSON Lines object per player per frame with the camera,
// projection and weapon data needed to diagnose box jitter.

import (
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"
)

var (
	debugLogOnce sync.Once
	debugLogFile *os.File
	debugLogMu   sync.Mutex
)

// DebugBoxEntry captures one player's projected box for one frame.
type DebugBoxEntry struct {
	Time     string  `json:"time"`
	Seq      uint32  `json:"seq"`
	Index    int8    `json:"player_index"`
	Name     string  `json:"player_name"`
	Weapon   string  `json:"weapon"`
	WeaponID uint16  `json:"weapon_id"`
	CameraX  float32 `json:"cam_x"`
	CameraY  float32 `json:"cam_y"`
	CameraZ  float32 `json:"cam_z"`
	AngleX   float32 `json:"angle_x"`
	AngleY   float32 `json:"angle_y"`
	FOV      float32 `json:"fov"`
	MinX     float32 `json:"box_min_x"`
	MinY     float32 `json:"box_min_y"`
	MaxX     float32 `json:"box_max_x"`
	MaxY     float32 `json:"box_max_y"`
	ScreenW  float32 `json:"screen_w"`
	ScreenH  float32 `json:"screen_h"`
}

func initDebugLog() {
	debugLogOnce.Do(func() {
		path := os.Getenv("CS2_BOX_DEBUG")
		if path == "" {
			return
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[box_debug] cannot open %s: %v\n", path, err)
			return
		}
		debugLogFile = f
		fmt.Fprintf(os.Stderr, "[box_debug] logging to %s\n", path)
	})
}

func DebugLogEnabled() bool {
	initDebugLog()
	return debugLogFile != nil
}

func WriteBoxDebug(e *DebugBoxEntry) {
	if debugLogFile == nil {
		return
	}
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	debugLogMu.Lock()
	defer debugLogMu.Unlock()
	debugLogFile.Write(append(data, '\n'))
}

func NewBoxEntry(seq uint32, now time.Time) *DebugBoxEntry {
	return &DebugBoxEntry{Time: now.UTC().Format(time.RFC3339Nano), Seq: seq}
}
