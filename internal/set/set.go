package set

import (
	"bytes"
	"encoding/json"
	"slices"
)

// Set is a generic set implementation for comparable values
type Set[K comparable] map[K]struct{}

// Of creates a new set containing the given elements
func Of[K comparable](elements ...K) Set[K] {
	s := make(Set[K], len(elements))
	for _, elem := range elements {
		s[elem] = struct{}{}
	}
	return s
}

// Add adds an element to the set
func (s Set[K]) Add(key K) {
	s[key] = struct{}{}
}

// Remove removes an element from the set
func (s Set[K]) Remove(key K) {
	delete(s, key)
}

// Contains returns true if the element exists in the set
func (s Set[K]) Contains(key K) bool {
	_, ok := s[key]
	return ok
}

// Len returns the number of elements in the set
func (s Set[K]) Len() int {
	return len(s)
}

// IsEmpty returns true if the set is empty
func (s Set[K]) IsEmpty() bool {
	return len(s) == 0
}

// MarshalJSON encodes the set as a JSON array, sorted for stable output
func (s Set[K]) MarshalJSON() ([]byte, error) {
	elems := make([]json.RawMessage, 0, len(s))
	for key := range s {
		b, err := json.Marshal(key)
		if err != nil {
			return nil, err
		}
		elems = append(elems, b)
	}
	slices.SortFunc(elems, func(l, r json.RawMessage) int {
		return bytes.Compare(l, r)
	})
	return json.Marshal(elems)
}

// UnmarshalJSON decodes a JSON array into the set
func (s *Set[K]) UnmarshalJSON(data []byte) error {
	var elems []K
	if err := json.Unmarshal(data, &elems); err != nil {
		return err
	}
	*s = Of(elems...)
	return nil
}
