package proxy

import (
	"testing"
)

func TestNewUpdateManager(t *testing.T) {
	manager := NewUpdateManager("1.0.0", "https://example.com/update.json")

	if manager == nil {
		t.Fatal("manager should not be nil")
	}

	if manager.currentVersion != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", manager.currentVersion)
	}
}

func TestIsNewerVersion(t *testing.T) {
	manager := NewUpdateManager("1.0.0", "https://example.com/update.json")

	tests := []struct {
		current   string
		new       string
		isNewer   bool
	}{
		{"1.0.0", "1.0.1", true},
		{"1.0.0", "1.1.0", true},
		{"1.0.0", "2.0.0", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.1", "1.0.0", false},
		{"1.1.0", "1.0.1", false},
		{"1.0.0", "0.9.9", false},
	}

	for _, tt := range tests {
		t.Run(tt.current+"->"+tt.new, func(t *testing.T) {
			manager.currentVersion = tt.current
			result := manager.isNewerVersion(tt.new)
			if result != tt.isNewer {
				t.Errorf("isNewerVersion(%s, %s) = %v, want %v", tt.current, tt.new, result, tt.isNewer)
			}
		})
	}
}

func TestNewUpdateScheduler(t *testing.T) {
	manager := NewUpdateManager("1.0.0", "https://example.com/update.json")
	scheduler := NewUpdateScheduler(manager, 3600)

	if scheduler == nil {
		t.Fatal("scheduler should not be nil")
	}

	if scheduler.interval != 3600 {
		t.Errorf("expected interval 3600, got %d", scheduler.interval)
	}
}

func TestUpdateInfoStructure(t *testing.T) {
	info := UpdateInfo{
		Version:     "1.0.1",
		URL:         "https://example.com/update.zip",
		Checksum:    "abc123",
		ReleaseDate: "2024-01-01",
		Changelog:   "Bug fixes",
	}

	if info.Version != "1.0.1" {
		t.Errorf("expected version 1.0.1, got %s", info.Version)
	}

	if info.URL != "https://example.com/update.zip" {
		t.Errorf("unexpected URL: %s", info.URL)
	}
}
