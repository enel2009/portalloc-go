package main

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sentinel errors returned by the allocator. Callers use errors.Is to map
// them onto exit codes or CLI messages.
var (
	ErrExhausted  = errors.New("port range exhausted")
	ErrOutOfRange = errors.New("port outside configured range")
	ErrNotLeased  = errors.New("port has no active lease")
)

// PortRange is an inclusive window of local ports.
type PortRange struct {
	Low  int `json:"low"`
	High int `json:"high"`
}

// ParsePortRange reads a "low-high" string such as 9000-9100.
func ParsePortRange(spec string) (PortRange, error) {
	parts := strings.SplitN(spec, "-", 2)
	if len(parts) != 2 {
		return PortRange{}, fmt.Errorf("range %q is not low-high", spec)
	}
	low, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return PortRange{}, fmt.Errorf("range low: %w", err)
	}
	high, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return PortRange{}, fmt.Errorf("range high: %w", err)
	}
	if low < 1 || high > 65535 || low > high {
		return PortRange{}, fmt.Errorf("range %q is outside 1-65535", spec)
	}
	return PortRange{Low: low, High: high}, nil
}

// Contains reports whether port sits inside the window.
func (r PortRange) Contains(port int) bool { return port >= r.Low && port <= r.High }

// Size is the number of ports the window can hand out.
func (r PortRange) Size() int { return r.High - r.Low + 1 }

// Lease records one reservation. ExpiresAt is serialised as an RFC 3339
// timestamp so the state file stays readable across machines.
type Lease struct {
	Port      int       `json:"port"`
	Owner     string    `json:"owner"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Expired reports whether the lease is due for reaping at now.
func (l Lease) Expired(now time.Time) bool { return !l.ExpiresAt.After(now) }

// Allocator hands out ports from a window while keeping reservations in
// memory. Persistence lives in store.go so the allocation rules stay testable.
type Allocator struct {
	Range  PortRange
	leases map[int]Lease
	now    func() time.Time
}

// NewAllocator builds an allocator over r with an injected clock.
func NewAllocator(r PortRange, now func() time.Time) *Allocator {
	if now == nil {
		now = time.Now
	}
	return &Allocator{Range: r, leases: map[int]Lease{}, now: now}
}

// Reap drops every expired lease and returns the ports that were freed.
func (a *Allocator) Reap() []int {
	now := a.now()
	freed := make([]int, 0, len(a.leases))
	for port, lease := range a.leases {
		if lease.Expired(now) {
			delete(a.leases, port)
			freed = append(freed, port)
		}
	}
	sort.Ints(freed)
	return freed
}

// Allocate reserves the lowest free port in the window for owner. Lower ports
// win so repeated runs stay predictable.
func (a *Allocator) Allocate(owner string, ttl time.Duration) (Lease, error) {
	if ttl <= 0 {
		return Lease{}, fmt.Errorf("lease duration must be positive, got %s", ttl)
	}
	a.Reap()
	for port := a.Range.Low; port <= a.Range.High; port++ {
		if _, taken := a.leases[port]; taken {
			continue
		}
		lease := Lease{Port: port, Owner: owner, ExpiresAt: a.now().Add(ttl)}
		a.leases[port] = lease
		return lease, nil
	}
	return Lease{}, ErrExhausted
}

// Release removes the lease for port, reporting whether one existed.
func (a *Allocator) Release(port int) error {
	if !a.Range.Contains(port) {
		return fmt.Errorf("%w: %d", ErrOutOfRange, port)
	}
	if _, ok := a.leases[port]; !ok {
		return fmt.Errorf("%w: %d", ErrNotLeased, port)
	}
	delete(a.leases, port)
	return nil
}

// Leases returns the active reservations ordered by port.
func (a *Allocator) Leases() []Lease {
	a.Reap()
	out := make([]Lease, 0, len(a.leases))
	for _, lease := range a.leases {
		out = append(out, lease)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// Restore seeds the allocator from persisted leases, dropping any that have
// already expired or fall outside the configured window.
func (a *Allocator) Restore(leases []Lease) {
	now := a.now()
	for _, lease := range leases {
		if lease.Expired(now) || !a.Range.Contains(lease.Port) {
			continue
		}
		a.leases[lease.Port] = lease
	}
}
