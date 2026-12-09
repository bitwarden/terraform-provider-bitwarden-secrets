package provider

import (
	"strings"
	"sync"
)

// The access policy API only replaces a target's whole policy set, so grants on the
// same target must not interleave their read-modify-write cycles. This only covers
// one provider process; separate runs against the same target are not protected.
var accessPolicyLocks = newKeyedMutex()

func lockAccessPolicyTarget(targetType, targetID string) func() {
	return accessPolicyLocks.Lock(targetType + ":" + strings.ToLower(targetID))
}

type keyedMutex struct {
	mu    sync.Mutex
	locks map[string]*keyedMutexEntry
}

type keyedMutexEntry struct {
	mu   sync.Mutex
	refs int
}

func newKeyedMutex() *keyedMutex {
	return &keyedMutex{locks: map[string]*keyedMutexEntry{}}
}

// Lock blocks until key is free and returns the function that releases it.
func (k *keyedMutex) Lock(key string) func() {
	k.mu.Lock()
	entry, ok := k.locks[key]
	if !ok {
		entry = &keyedMutexEntry{}
		k.locks[key] = entry
	}
	entry.refs++
	k.mu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		k.mu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(k.locks, key)
		}
		k.mu.Unlock()
	}
}
