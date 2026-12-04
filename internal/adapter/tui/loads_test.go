package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTabLoadsCancelsTheSupersededLoadOfTheSameTab(t *testing.T) {
	t.Parallel()

	l := newTabLoads(len(tabNames))
	first := l.begin(context.Background(), tabQueue)
	other := l.begin(context.Background(), tabAlbums)
	second := l.begin(context.Background(), tabQueue)

	assert.ErrorIs(t, first.Err(), context.Canceled)
	assert.NoError(t, other.Err())
	assert.NoError(t, second.Err())
}

func TestTabLoadsNilKeepsParent(t *testing.T) {
	t.Parallel()

	var l *tabLoads
	assert.Equal(t, context.Background(), l.begin(context.Background(), tabQueue))
}

func TestCanceledLoadShowsNoNotice(t *testing.T) {
	t.Parallel()

	m := update(t, newFollowApp(&stubController{}), tabItemsMsg{tab: tabQueue, err: context.Canceled, view: queueView{}})
	assert.Empty(t, m.notice)

	m = update(t, m, tabItemsMsg{tab: tabQueue, err: errors.New("boom"), view: queueView{}})
	assert.NotEmpty(t, m.notice)
}
