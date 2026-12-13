package set_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kode4food/toe/internal/set"
)

type omitEmptyHolder struct {
	Items set.Set[int] `json:"items,omitempty"`
}

func TestSet(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		s := set.Set[string]{}
		assert.True(t, s.IsEmpty())
		assert.Equal(t, 0, s.Len())
	})

	t.Run("of", func(t *testing.T) {
		s := set.Of("a", "b", "c")
		assert.Equal(t, 3, s.Len())
		assert.True(t, s.Contains("a"))
		assert.True(t, s.Contains("b"))
		assert.True(t, s.Contains("c"))
	})

	t.Run("of duplicates", func(t *testing.T) {
		s := set.Of("a", "b", "a", "c", "b")
		assert.Equal(t, 3, s.Len())
	})

	t.Run("add", func(t *testing.T) {
		s := set.Set[int]{}
		s.Add(1)
		s.Add(2)
		s.Add(1)
		assert.Equal(t, 2, s.Len())
		assert.True(t, s.Contains(1))
		assert.True(t, s.Contains(2))
	})

	t.Run("remove", func(t *testing.T) {
		s := set.Of(1, 2, 3)
		s.Remove(2)
		assert.Equal(t, 2, s.Len())
		assert.False(t, s.Contains(2))
		assert.True(t, s.Contains(1))
		assert.True(t, s.Contains(3))
	})

	t.Run("remove missing", func(t *testing.T) {
		s := set.Of(1, 2)
		s.Remove(99)
		assert.Equal(t, 2, s.Len())
	})

	t.Run("contains", func(t *testing.T) {
		s := set.Of("foo", "bar")
		assert.True(t, s.Contains("foo"))
		assert.False(t, s.Contains("baz"))
	})

	t.Run("is empty", func(t *testing.T) {
		s := set.Set[int]{}
		assert.True(t, s.IsEmpty())
		s.Add(1)
		assert.False(t, s.IsEmpty())
		s.Remove(1)
		assert.True(t, s.IsEmpty())
	})
}

func TestSetJSON(t *testing.T) {
	t.Run("marshals sorted list", func(t *testing.T) {
		b, err := json.Marshal(set.Of("c", "a", "b"))
		assert.NoError(t, err)
		assert.Equal(t, `["a","b","c"]`, string(b))
	})

	t.Run("marshals empty", func(t *testing.T) {
		b, err := json.Marshal(set.Set[string]{})
		assert.NoError(t, err)
		assert.Equal(t, `[]`, string(b))
	})

	t.Run("unmarshals list", func(t *testing.T) {
		var s set.Set[string]
		assert.NoError(t, json.Unmarshal([]byte(`["a","b","a"]`), &s))
		assert.Equal(t, set.Of("a", "b"), s)
	})

	t.Run("unmarshals null", func(t *testing.T) {
		var s set.Set[string]
		assert.NoError(t, json.Unmarshal([]byte(`null`), &s))
		assert.True(t, s.IsEmpty())
	})

	t.Run("rejects map", func(t *testing.T) {
		var s set.Set[string]
		assert.Error(t, json.Unmarshal([]byte(`{"a":true}`), &s))
	})

	t.Run("omitempty skips empty", func(t *testing.T) {
		b, err := json.Marshal(omitEmptyHolder{})
		assert.NoError(t, err)
		assert.Equal(t, `{}`, string(b))
	})
}
