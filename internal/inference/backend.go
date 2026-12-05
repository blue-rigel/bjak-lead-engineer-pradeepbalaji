package inference

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/hybridgroup/yzma/pkg/llama"
)

type backendSlot uint8

const (
	generationSlot backendSlot = 1 << iota
	embeddingSlot
)

// yzma's core library handles and function table live for the process. Its
// dynamically registered compute backends live until the last model closes.
var backend struct {
	sync.Mutex
	lib   string
	slots backendSlot
}

func acquireBackend(lib string, slot backendSlot) error {
	path, err := filepath.Abs(lib)
	if err != nil {
		return err
	}
	backend.Lock()
	defer backend.Unlock()
	if backend.slots&slot != 0 {
		return ErrBusy
	}
	if backend.lib == "" {
		if err := llama.Load(path); err != nil {
			return fmt.Errorf("load native libraries: %w", err)
		}
		backend.lib = path
	} else if backend.lib != path {
		return fmt.Errorf("native libraries already loaded from %q, requested %q", backend.lib, path)
	}
	if backend.slots == 0 {
		if err := llama.Init(); err != nil {
			llama.Close() // Init calls BackendInit before registering compute backends.
			return fmt.Errorf("initialize native backend: %w", err)
		}
	}
	backend.slots |= slot
	return nil
}

func releaseBackend(slot backendSlot) {
	backend.Lock()
	defer backend.Unlock()
	backend.slots &^= slot
	if backend.slots == 0 {
		llama.Close()
	}
}
