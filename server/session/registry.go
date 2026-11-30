package session

import (
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// MaxNameLength is the longest username, in characters.
const MaxNameLength = 32

// Registry holds the names of the connected players. Names are unique without
// regard to case. It is safe for concurrent use.
type Registry struct {
	mu    sync.Mutex
	names map[string]*Session
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{names: make(map[string]*Session)}
}

// Count returns the number of authenticated players.
func (r *Registry) Count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.names)
}

func (r *Registry) claim(name string, s *Session) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(name)
	if _, taken := r.names[key]; taken {
		return false
	}
	r.names[key] = s
	return true
}

func (r *Registry) release(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.names, strings.ToLower(name))
}

// ValidName reports whether name has 1 to MaxNameLength letters, digits, '_'
// or '-'. Combining marks are allowed after the first character.
func ValidName(name string) bool {
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxNameLength || !utf8.ValidString(name) {
		return false
	}
	for i, r := range name {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '-':
		case unicode.IsMark(r) && i > 0:
		default:
			return false
		}
	}
	return true
}
