package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type config struct {
	LogPath           string   `json:"logPath"`
	MongoURIProtected string   `json:"mongoUriProtected"`
	AlwaysOnTop       bool     `json:"alwaysOnTop"`
	TargetExe         string   `json:"targetExe"`
	TargetTitle       string   `json:"targetTitle"`
	HiddenEvents      []string `json:"hiddenEvents"` // таймеры, снятые галочкой (ЛП/СП/СЛП/ЭП)
	HasPos            bool     `json:"hasPos"`
	TimerX            int32    `json:"timerX"`
	TimerY            int32    `json:"timerY"`
	RaidX             int32    `json:"raidX"`
	RaidY             int32    `json:"raidY"`
}

func configPath() string {
	d, err := os.UserConfigDir()
	if err != nil || d == "" {
		d = "."
	}
	return filepath.Join(d, "EasySAO", "config.json")
}

func defaultLogDir() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = `C:\Users\Admin`
	}
	return filepath.Join(home, ".cristalix", "updates", "Minigames-staging-java21", "logs")
}

func loadConfig() config {
	c := config{LogPath: defaultLogDir()}
	if b, err := os.ReadFile(configPath()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func (c config) save() {
	p := configPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if b, err := json.MarshalIndent(c, "", "  "); err == nil {
		_ = os.WriteFile(p, b, 0o644)
	}
}
