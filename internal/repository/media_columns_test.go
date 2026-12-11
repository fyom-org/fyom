package repository

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrefixedMediaColumns(t *testing.T) {
	prefixed := PrefixedMediaColumns("m")
	cols := strings.Split(MediaColumns, ",")
	prefixedCols := strings.Split(prefixed, ",")

	require.Len(t, prefixedCols, len(cols))
	for i, c := range cols {
		require.Equal(t, "m."+strings.TrimSpace(c), strings.TrimSpace(prefixedCols[i]))
	}
}
