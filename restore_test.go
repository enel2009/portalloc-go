package main

import (
	"testing"
	"time"
)

func TestRestoreKeepsOnlyLiveLeasesInWindow(t *testing.T) {
	now := time.Date(2024, 5, 2, 9, 0, 0, 0, time.UTC)
	alloc := NewAllocator(PortRange{Low: 9000, High: 9005}, func() time.Time { return now })
	alloc.Restore([]Lease{
		{Port: 9002, Owner: "api", ExpiresAt: now.Add(45 * time.Second)},
		{Port: 9003, Owner: "worker", ExpiresAt: now},
		{Port: 9100, Owner: "outside", ExpiresAt: now.Add(time.Minute)},
	})
	leases := alloc.Leases()
	if len(leases) != 1 {
		t.Fatalf("expected one surviving lease, got %+v", leases)
	}
	if leases[0].Port != 9002 || leases[0].Owner != "api" {
		t.Fatalf("unexpected survivor: %+v", leases[0])
	}
}
