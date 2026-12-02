package merge

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestMerge3Clean verifies a non-overlapping edit merges without conflict.
func TestMerge3Clean(t *testing.T) {
	base := "line1\nline2\nline3"
	left := "line1\nLEFT\nline3"
	right := "line1\nline2\nline3"

	merged, conflicts, err := Merge3(base, left, right)
	require.NoError(t, err)
	require.Empty(t, conflicts)
	require.Equal(t, left, merged)
}

// TestMerge3Conflict verifies overlapping edits on the same line are detected.
func TestMerge3Conflict(t *testing.T) {
	base := "line1\nline2\nline3"
	left := "line1\nLEFT\nline3"
	right := "line1\nRIGHT\nline3"

	merged, conflicts, err := Merge3(base, left, right)
	require.NoError(t, err)
	require.Len(t, conflicts, 1)

	c := conflicts[0]
	require.Equal(t, 2, c.Line) // 1-based base line
	require.Equal(t, "line2", c.Base)
	require.Equal(t, "LEFT", c.Left)
	require.Equal(t, "RIGHT", c.Right)
	require.NotEmpty(t, merged)
}

// TestMerge3Insertion verifies pure insertions merge cleanly.
func TestMerge3Insertion(t *testing.T) {
	base := "line1\nline3"
	left := "line0\nline1\nline3"
	right := "line1\nline2\nline3"

	merged, conflicts, err := Merge3(base, left, right)
	require.NoError(t, err)
	require.Empty(t, conflicts)
	require.Equal(t, "line0\nline1\nline2\nline3", merged)
}

// TestSortConflicts verifies conflicts are sorted by line.
func TestSortConflicts(t *testing.T) {
	cs := []ConflictInfo{
		{Line: 3, Base: "c"},
		{Line: 1, Base: "a"},
	}
	SortConflicts(cs)
	require.Equal(t, []int{1, 3}, []int{cs[0].Line, cs[1].Line})
}

// TestMerge3ReturnsConflictSlice verifies the conflict type shape.
func TestMerge3ReturnsConflictSlice(t *testing.T) {
	_, conflicts, err := Merge3("a", "b", "c")
	require.NoError(t, err)
	require.NotNil(t, conflicts)
	_ = reflect.TypeOf(conflicts)
}
