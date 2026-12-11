package radio

import (
	"strings"
	"sync"

	"infradesktop/internal/modules/equipment"
)

// SharedEnlaceState connects the interactive projection with the collection round.
// The worker and IPC handler can retain independent stores and authorization.
type SharedEnlaceState struct {
	enlaceMu       sync.Mutex
	enlaceViews    map[string]equipment.EnlaceView
	enlaceChoice   map[string]string
	enlacePriority map[string]string
	enlaceCache    map[string]enlaceAPCache
	enlaceVLAN     map[string]map[string]equipment.VLANSuggestion
}

func NewEnlaceState() *SharedEnlaceState {
	return &SharedEnlaceState{
		enlaceViews:    make(map[string]equipment.EnlaceView),
		enlaceChoice:   make(map[string]string),
		enlacePriority: make(map[string]string),
		enlaceCache:    make(map[string]enlaceAPCache),
		enlaceVLAN:     make(map[string]map[string]equipment.VLANSuggestion),
	}
}

func (s *SharedEnlaceState) resetMap(profile string) {
	s.enlaceMu.Lock()
	defer s.enlaceMu.Unlock()
	prefix := profile + "|"
	for key := range s.enlaceViews {
		if strings.HasPrefix(key, prefix) {
			delete(s.enlaceViews, key)
		}
	}
	for key := range s.enlaceChoice {
		if strings.HasPrefix(key, prefix) {
			delete(s.enlaceChoice, key)
		}
	}
	delete(s.enlacePriority, profile)
	delete(s.enlaceVLAN, profile)
}
