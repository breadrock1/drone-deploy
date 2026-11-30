package manager

import (
	"errors"
	"fmt"
	"sync"

	"drone-deploy/internal/shared/kernel"
)

// ErrInstanceNotFound reports that no docker connection is registered for the
// requested instance id.
var ErrInstanceNotFound = errors.New("docker instance not found in pool")

// Pool holds named docker connections, selected by instance id. Connections
// are registered once at startup and looked up on every request; reads are
// safe for concurrent use.
type Pool struct {
	mu        sync.RWMutex
	instances map[kernel.InstanceID]IDeployManager
}

func NewPool() *Pool {
	return &Pool{
		instances: make(map[kernel.InstanceID]IDeployManager),
	}
}

// Register binds a manager to an id, overwriting any previous binding.
func (p *Pool) Register(id kernel.InstanceID, m IDeployManager) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.instances[id] = m
}

// Get returns the manager registered under id, or ErrInstanceNotFound.
func (p *Pool) Get(id kernel.InstanceID) (IDeployManager, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()

	m, ok := p.instances[id]
	if !ok {
		return nil, fmt.Errorf("docker instance %q: %w", id, ErrInstanceNotFound)
	}
	return m, nil
}

// Close closes every registered manager (best-effort).
func (p *Pool) Close() {
	p.mu.RLock()
	defer p.mu.RUnlock()

	for _, m := range p.instances {
		m.CloseClient()
	}
}
