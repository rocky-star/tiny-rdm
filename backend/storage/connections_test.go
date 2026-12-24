package storage

import (
	"path/filepath"
	"testing"
	"tinyrdm/backend/types"
)

func newTestConnectionsStorage(t *testing.T) *ConnectionsStorage {
	t.Helper()
	return &ConnectionsStorage{
		storage: &localStorage{
			ConfPath: filepath.Join(t.TempDir(), "connections.yaml"),
		},
	}
}

func TestNestedGroupCreateAndOrdering(t *testing.T) {
	store := newTestConnectionsStorage(t)

	if err := store.CreateGroup("prod"); err != nil {
		t.Fatalf("CreateGroup prod failed: %v", err)
	}
	if err := store.CreateGroup("dev"); err != nil {
		t.Fatalf("CreateGroup dev failed: %v", err)
	}
	if err := store.CreateGroup("prod::cache"); err != nil {
		t.Fatalf("CreateGroup prod::cache failed: %v", err)
	}
	if err := store.CreateGroup("prod::cache::l1"); err != nil {
		t.Fatalf("CreateGroup prod::cache::l1 failed: %v", err)
	}
	// Same leaf name under a different parent must be allowed
	if err := store.CreateGroup("dev::cache"); err != nil {
		t.Fatalf("CreateGroup dev::cache failed: %v", err)
	}

	conns := store.GetConnections()
	wantOrder := []string{"prod", "prod::cache", "prod::cache::l1", "dev", "dev::cache"}
	if len(conns) != len(wantOrder) {
		t.Fatalf("expected %d groups, got %d", len(wantOrder), len(conns))
	}
	for i, want := range wantOrder {
		if conns[i].Type != "group" || conns[i].Name != want {
			t.Fatalf("index %d: expected group %q, got type=%q name=%q", i, want, conns[i].Type, conns[i].Name)
		}
	}

	// Duplicate exact group or ancestor conflict
	if err := store.CreateGroup("prod::cache"); err == nil {
		t.Fatalf("expected error for duplicate group prod::cache")
	}
	// Invalid names
	for _, bad := range []string{"", "   ", "a/b", "a\\b", "::a", "a::", "a::::b"} {
		if err := store.CreateGroup(bad); err == nil {
			t.Fatalf("expected error for invalid group name %q", bad)
		}
	}
}

func TestNestedGroupRenameCascade(t *testing.T) {
	store := newTestConnectionsStorage(t)

	_ = store.CreateGroup("prod")
	_ = store.CreateGroup("prod::cache")
	_ = store.CreateGroup("prod::cache::l1")
	_ = store.CreateGroup("prod2")
	_ = store.CreateConnection(types.ConnectionConfig{Name: "r1", Group: "prod::cache::l1", Addr: "10.0.0.1", Port: 6379})

	// Renaming prod should cascade to prod::cache and prod::cache::l1, but NOT prod2
	if err := store.RenameGroup("prod", "production"); err != nil {
		t.Fatalf("RenameGroup prod->production failed: %v", err)
	}

	conns := store.GetConnections()
	want := []string{"production", "production::cache", "production::cache::l1", "prod2"}
	if len(conns) != len(want) {
		t.Fatalf("expected %d groups, got %d", len(want), len(conns))
	}
	for i, w := range want {
		if conns[i].Name != w {
			t.Fatalf("index %d: expected %q, got %q", i, w, conns[i].Name)
		}
	}

	r1 := store.GetConnection("r1")
	if r1 == nil || r1.Group != "production::cache::l1" {
		t.Fatalf("expected r1 in production::cache::l1, got %+v", r1)
	}

	// Conflict with existing group
	if err := store.RenameGroup("production", "prod2"); err == nil {
		t.Fatalf("expected error when renaming into existing group")
	}
	// Cannot move into own subgroup
	if err := store.RenameGroup("production", "production::sub"); err == nil {
		t.Fatalf("expected error when renaming group into its own subgroup")
	}
}

func TestNestedGroupRenameVirtualParent(t *testing.T) {
	store := newTestConnectionsStorage(t)

	// Only descendant exists (virtual parent "team")
	if err := store.CreateGroup("team::alpha"); err != nil {
		t.Fatalf("CreateGroup failed: %v", err)
	}
	if err := store.CreateGroup("team"); err == nil {
		t.Fatalf("expected error creating group that already exists as virtual parent")
	}
	if err := store.RenameGroup("team", "org"); err != nil {
		t.Fatalf("RenameGroup virtual parent failed: %v", err)
	}
	conns := store.GetConnections()
	if len(conns) != 1 || conns[0].Name != "org::alpha" {
		t.Fatalf("expected [org::alpha], got %+v", conns)
	}
}

func TestNestedGroupDeleteCascadeAndPreserve(t *testing.T) {
	store := newTestConnectionsStorage(t)

	_ = store.CreateGroup("prod")
	_ = store.CreateGroup("prod::cache")
	_ = store.CreateGroup("prod::cache::l1")
	_ = store.CreateGroup("prod2")
	_ = store.CreateConnection(types.ConnectionConfig{Name: "r-parent", Group: "prod", Addr: "127.0.0.1", Port: 6379})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "r-child", Group: "prod::cache", Addr: "127.0.0.1", Port: 6380})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "r-grand", Group: "prod::cache::l1", Addr: "127.0.0.1", Port: 6381})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "r-other", Group: "prod2", Addr: "127.0.0.1", Port: 6382})

	// Delete prod::cache while preserving connections (includeConnection=true) -> lifted to parent "prod"
	if err := store.DeleteGroup("prod::cache", true); err != nil {
		t.Fatalf("DeleteGroup preserve failed: %v", err)
	}
	if store.GetGroup("prod::cache") != nil || store.GetGroup("prod::cache::l1") != nil {
		t.Fatalf("expected prod::cache subtree to be deleted")
	}
	if c := store.GetConnection("r-child"); c == nil || c.Group != "prod" {
		t.Fatalf("expected r-child lifted to prod, got %+v", c)
	}
	if c := store.GetConnection("r-grand"); c == nil || c.Group != "prod" {
		t.Fatalf("expected r-grand lifted to prod, got %+v", c)
	}

	// Delete prod including its connections (includeConnection=false) -> removes prod and its conns, keeps prod2
	if err := store.DeleteGroup("prod", false); err != nil {
		t.Fatalf("DeleteGroup cascade failed: %v", err)
	}
	if store.GetConnection("r-parent") != nil || store.GetConnection("r-child") != nil {
		t.Fatalf("expected prod connections to be removed")
	}
	if c := store.GetConnection("r-other"); c == nil || c.Group != "prod2" {
		t.Fatalf("expected prod2 connection r-other to remain, got %+v", c)
	}
}

func TestCreateUpdateAndSortNestedConnections(t *testing.T) {
	store := newTestConnectionsStorage(t)

	// Create connection directly into a non-existent nested group
	if err := store.CreateConnection(types.ConnectionConfig{
		Name:  "redis-1",
		Group: "cloud::aws",
		Addr:  "10.0.0.1",
		Port:  6379,
	}); err != nil {
		t.Fatalf("CreateConnection failed: %v", err)
	}
	if g := store.GetGroup("cloud::aws"); g == nil || len(g.Connections) != 1 {
		t.Fatalf("expected group cloud::aws to be created with Name set, got %+v", g)
	}

	// Update connection moving it to another nested group
	if err := store.UpdateConnection("redis-1", types.ConnectionConfig{
		Name:  "redis-1",
		Group: "cloud::gcp",
		Addr:  "10.0.0.2",
		Port:  6380,
	}); err != nil {
		t.Fatalf("UpdateConnection move group failed: %v", err)
	}
	if c := store.GetConnection("redis-1"); c == nil || c.Group != "cloud::gcp" || c.Port != 6380 {
		t.Fatalf("expected redis-1 moved to cloud::gcp:6380, got %+v", c)
	}

	// SaveSortedConnection moving subgroup path and preserving full server config
	sorted := types.Connections{
		{
			ConnectionConfig: types.ConnectionConfig{Name: "cloud"},
			Type:             "group",
		},
		{
			ConnectionConfig: types.ConnectionConfig{Name: "cloud::gcp::prod"},
			Type:             "group",
			Connections: types.Connections{
				{ConnectionConfig: types.ConnectionConfig{Name: "redis-1"}},
			},
		},
	}
	if err := store.SaveSortedConnection(sorted); err != nil {
		t.Fatalf("SaveSortedConnection failed: %v", err)
	}
	c := store.GetConnection("redis-1")
	if c == nil || c.Group != "cloud::gcp::prod" || c.Addr != "10.0.0.2" || c.Port != 6380 {
		t.Fatalf("expected redis-1 config preserved after sort, got %+v", c)
	}
}

func TestBatchDeleteAndFilterConnections(t *testing.T) {
	store := newTestConnectionsStorage(t)

	_ = store.CreateGroup("prod")
	_ = store.CreateGroup("prod::cache")
	_ = store.CreateGroup("empty-group")
	_ = store.CreateConnection(types.ConnectionConfig{Name: "top-1", Addr: "10.0.0.1", Port: 6379})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "top-2", Addr: "10.0.0.2", Port: 6379})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "prod-1", Group: "prod", Addr: "10.0.0.3", Port: 6379})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "prod-2", Group: "prod", Addr: "10.0.0.4", Port: 6379})
	_ = store.CreateConnection(types.ConnectionConfig{Name: "cache-1", Group: "prod::cache", Addr: "10.0.0.5", Port: 6379})

	// FilterConnections: partial server in group + top-level server + empty group
	filtered := store.FilterConnections([]string{"top-1", "prod-1"}, []string{"empty-group"})
	if len(filtered) != 3 {
		t.Fatalf("expected 3 filtered top-level entries, got %d: %+v", len(filtered), filtered)
	}
	foundProdGroup := false
	foundEmptyGroup := false
	foundTop1 := false
	for _, item := range filtered {
		if item.Type == "group" && item.Name == "prod" {
			foundProdGroup = true
			if len(item.Connections) != 1 || item.Connections[0].Name != "prod-1" {
				t.Fatalf("expected prod group to only contain prod-1, got %+v", item.Connections)
			}
		} else if item.Type == "group" && item.Name == "empty-group" {
			foundEmptyGroup = true
		} else if item.Type != "group" && item.Name == "top-1" {
			foundTop1 = true
		}
	}
	if !foundProdGroup || !foundEmptyGroup || !foundTop1 {
		t.Fatalf("unexpected filtered result: %+v", filtered)
	}

	// FilterConnections: whole group cascades to nested subgroups
	filteredGroup := store.FilterConnections(nil, []string{"prod"})
	if len(filteredGroup) != 2 {
		t.Fatalf("expected 2 groups (prod and prod::cache), got %d: %+v", len(filteredGroup), filteredGroup)
	}

	// DeleteConnections: delete nested group prod (cascades to prod::cache) and top-1
	if err := store.DeleteConnections([]string{"top-1"}, []string{"prod"}); err != nil {
		t.Fatalf("DeleteConnections failed: %v", err)
	}
	if store.GetConnection("top-1") != nil || store.GetConnection("prod-1") != nil || store.GetConnection("cache-1") != nil {
		t.Fatalf("expected top-1, prod-1, cache-1 to be deleted")
	}
	if store.GetGroup("prod") != nil || store.GetGroup("prod::cache") != nil {
		t.Fatalf("expected prod and prod::cache to be deleted")
	}
	if store.GetConnection("top-2") == nil || store.GetGroup("empty-group") == nil {
		t.Fatalf("expected top-2 and empty-group to remain")
	}
}
