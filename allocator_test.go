package main

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestParsePortRange(t *testing.T) {
	window, err := ParsePortRange("9000-9100")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if window.Low != 9000 || window.High != 9100 || window.Size() != 101 {
		t.Fatalf("unexpected window: %+v", window)
	}
	for _, bad := range []string{"9000", "9100-9000", "0-10", "9000-70000"} {
		if _, err := ParsePortRange(bad); err == nil {
			t.Fatalf("expected error for %q", bad)
		}
	}
}

func TestAllocatePicksLowestFreePort(t *testing.T) {
	alloc := NewAllocator(PortRange{Low: 9000, High: 9002}, nil)
	first, err := alloc.Allocate("alpha", time.Minute)
	if err != nil {
		t.Fatalf("first allocate: %v", err)
	}
	second, err := alloc.Allocate("beta", time.Minute)
	if err != nil {
		t.Fatalf("second allocate: %v", err)
	}
	if first.Port != 9000 || second.Port != 9001 {
		t.Fatalf("unexpected ports: %d %d", first.Port, second.Port)
	}
	if err := alloc.Release(9000); err != nil {
		t.Fatalf("release: %v", err)
	}
	third, err := alloc.Allocate("gamma", time.Minute)
	if err != nil {
		t.Fatalf("third allocate: %v", err)
	}
	if third.Port != 9000 {
		t.Fatalf("expected reuse of 9000, got %d", third.Port)
	}
}

func TestAllocateExhausted(t *testing.T) {
	alloc := NewAllocator(PortRange{Low: 9000, High: 9001}, nil)
	for i := 0; i < 2; i++ {
		if _, err := alloc.Allocate("worker", time.Minute); err != nil {
			t.Fatalf("allocate %d: %v", i, err)
		}
	}
	if _, err := alloc.Allocate("worker", time.Minute); !errors.Is(err, ErrExhausted) {
		t.Fatalf("expected ErrExhausted, got %v", err)
	}
	if _, err := alloc.Allocate("worker", 0); err == nil {
		t.Fatal("expected error for zero ttl")
	}
}

func TestReleaseErrors(t *testing.T) {
	alloc := NewAllocator(PortRange{Low: 9000, High: 9002}, nil)
	if err := alloc.Release(7000); !errors.Is(err, ErrOutOfRange) {
		t.Fatalf("expected ErrOutOfRange, got %v", err)
	}
	if err := alloc.Release(9001); !errors.Is(err, ErrNotLeased) {
		t.Fatalf("expected ErrNotLeased, got %v", err)
	}
}

func TestReapExpiredLeases(t *testing.T) {
	now := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	alloc := NewAllocator(PortRange{Low: 9000, High: 9001}, clock)
	if _, err := alloc.Allocate("svc", 30*time.Second); err != nil {
		t.Fatalf("allocate: %v", err)
	}
	now = now.Add(31 * time.Second)
	freed := alloc.Reap()
	if len(freed) != 1 || freed[0] != 9000 {
		t.Fatalf("unexpected freed ports: %v", freed)
	}
	if len(alloc.Leases()) != 0 {
		t.Fatalf("expected empty lease set, got %v", alloc.Leases())
	}
}

func TestRestoreDropsExpiredAndForeignLeases(t *testing.T) {
	now := time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC)
	alloc := NewAllocator(PortRange{Low: 9000, High: 9010}, func() time.Time { return now })
	alloc.Restore([]Lease{
		{Port: 9000, Owner: "live", ExpiresAt: now.Add(time.Minute)},
		{Port: 9001, Owner: "stale", ExpiresAt: now.Add(-time.Minute)},
		{Port: 4000, Owner: "elsewhere", ExpiresAt: now.Add(time.Minute)},
	})
	leases := alloc.Leases()
	if len(leases) != 1 || leases[0].Port != 9000 {
		t.Fatalf("unexpected leases: %+v", leases)
	}
}

func TestStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	expires := time.Date(2024, 3, 1, 12, 5, 0, 0, time.UTC)
	if err := SaveState(path, []Lease{{Port: 9000, Owner: "svc", ExpiresAt: expires}}); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded) != 1 || loaded[0].Port != 9000 || loaded[0].Owner != "svc" {
		t.Fatalf("unexpected state: %+v", loaded)
	}
	if !loaded[0].ExpiresAt.Equal(expires) {
		t.Fatalf("expiry drifted: %v", loaded[0].ExpiresAt)
	}
	missing, err := LoadState(filepath.Join(dir, "absent.json"))
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing file should be empty: %v %v", missing, err)
	}
}
