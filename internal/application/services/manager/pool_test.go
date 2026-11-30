package manager_test

import (
	"errors"
	"testing"

	"drone-deploy/internal/application/services/manager"
	"drone-deploy/internal/application/services/manager/mocks"
)

func TestPool_RegisterGet(t *testing.T) {
	m := mocks.NewIDeployManager(t)
	pool := manager.NewPool()
	pool.Register("main", m)

	got, err := pool.Get("main")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != m {
		t.Error("Get did not return the registered manager")
	}
}

func TestPool_GetUnknownInstance(t *testing.T) {
	pool := manager.NewPool()
	if _, err := pool.Get("nope"); !errors.Is(err, manager.ErrInstanceNotFound) {
		t.Fatalf("Get(\"nope\") err = %v, want ErrInstanceNotFound", err)
	}
}

func TestPool_RegisterOverwrites(t *testing.T) {
	first := mocks.NewIDeployManager(t)
	second := mocks.NewIDeployManager(t)
	pool := manager.NewPool()
	pool.Register("main", first)
	pool.Register("main", second)

	got, err := pool.Get("main")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != second {
		t.Error("Register must overwrite; the last registration wins")
	}
}

func TestPool_CloseClosesAll(t *testing.T) {
	m1 := mocks.NewIDeployManager(t)
	m2 := mocks.NewIDeployManager(t)
	m1.On("CloseClient")
	m2.On("CloseClient")

	pool := manager.NewPool()
	pool.Register("a", m1)
	pool.Register("b", m2)

	pool.Close()
	// NewIDeployManager registers AssertExpectations as a t.Cleanup handler,
	// which verifies CloseClient was invoked on both managers.
}
