package proxy

import (
	"testing"
	"time"
)

func TestNewServerSelector(t *testing.T) {
	servers := []string{"server1:443", "server2:443", "server3:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	if selector == nil {
		t.Fatal("selector should not be nil")
	}

	if len(selector.servers) != len(servers) {
		t.Errorf("expected %d servers, got %d", len(servers), len(selector.servers))
	}
}

func TestServerSelectorAddServer(t *testing.T) {
	selector := NewServerSelector([]string{}, 30*time.Second)

	selector.AddServer("server1:443")
	if len(selector.servers) != 1 {
		t.Errorf("expected 1 server, got %d", len(selector.servers))
	}

	selector.AddServer("server1:443")
	if len(selector.servers) != 1 {
		t.Error("duplicate server should not be added")
	}

	selector.AddServer("server2:443")
	if len(selector.servers) != 2 {
		t.Errorf("expected 2 servers, got %d", len(selector.servers))
	}
}

func TestServerSelectorRemoveServer(t *testing.T) {
	servers := []string{"server1:443", "server2:443", "server3:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	selector.RemoveServer("server2:443")
	if len(selector.servers) != 2 {
		t.Errorf("expected 2 servers after removal, got %d", len(selector.servers))
	}

	selector.RemoveServer("nonexistent:443")
	if len(selector.servers) != 2 {
		t.Error("removing nonexistent server should not affect count")
	}
}

func TestServerSelectorGetServerByAddress(t *testing.T) {
	servers := []string{"server1:443", "server2:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	server := selector.GetServerByAddress("server1:443")
	if server == nil {
		t.Error("server should be found")
	}

	if server.Address != "server1:443" {
		t.Errorf("expected address server1:443, got %s", server.Address)
	}

	server = selector.GetServerByAddress("nonexistent:443")
	if server != nil {
		t.Error("nonexistent server should return nil")
	}
}

func TestServerSelectorMarkServerFailed(t *testing.T) {
	servers := []string{"server1:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	for i := 0; i < 3; i++ {
		selector.MarkServerFailed("server1:443")
	}

	server := selector.GetServerByAddress("server1:443")
	if server.IsAvailable {
		t.Error("server should be marked as unavailable after max failures")
	}
}

func TestServerSelectorGetAvailableServers(t *testing.T) {
	servers := []string{"server1:443", "server2:443", "server3:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	selector.servers[0].IsAvailable = true
	selector.servers[1].IsAvailable = false
	selector.servers[2].IsAvailable = true

	available := selector.GetAvailableServers()
	if len(available) != 2 {
		t.Errorf("expected 2 available servers, got %d", len(available))
	}
}

func TestServerSelectorGetServerStats(t *testing.T) {
	servers := []string{"server1:443", "server2:443"}
	selector := NewServerSelector(servers, 30*time.Second)

	stats := selector.GetServerStats()
	if len(stats) != len(servers) {
		t.Errorf("expected %d stats, got %d", len(servers), len(stats))
	}

	for i, stat := range stats {
		if stat["address"] == nil {
			t.Errorf("stat %d missing address", i)
		}
	}
}

func TestServerInfoDefaults(t *testing.T) {
	selector := NewServerSelector([]string{"server1:443"}, 30*time.Second)

	server := selector.servers[0]
	if server.Weight != 1 {
		t.Errorf("expected default weight 1, got %d", server.Weight)
	}

	if server.MaxFailCount != 3 {
		t.Errorf("expected default MaxFailCount 3, got %d", server.MaxFailCount)
	}

	if server.IsAvailable != false {
		t.Error("server should be unavailable by default")
	}
}
