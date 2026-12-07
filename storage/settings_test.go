package storage

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCorpusSettings(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "test.db"))
	require.NoError(t, err)
	defer db.Close()

	var attrs []string
	ok, err := db.CorpusSetting("syn", "x", &attrs)
	require.NoError(t, err)
	assert.False(t, ok)

	require.NoError(t, db.SetCorpusSetting("syn", "x", []string{"word", "tag"}))
	require.NoError(t, db.SetCorpusSetting("syn", "x", []string{"lemma"}))
	ok, err = db.CorpusSetting("syn", "x", &attrs)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, []string{"lemma"}, attrs)

	ok, _ = db.CorpusSetting("bnc", "x", &attrs)
	assert.False(t, ok)

	require.NoError(t, db.DeleteCorpusSetting("syn", "x"))
	ok, _ = db.CorpusSetting("syn", "x", &attrs)
	assert.False(t, ok)
}
