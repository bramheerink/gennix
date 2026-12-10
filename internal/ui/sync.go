package ui

import (
	"context"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// The catalogues follow the release the configuration builds with: after
// start and then every hour gennix compares them in the background and, when
// the channel moved on, fetches that release's catalogues and swaps them in.
// Without internet nothing changes and the status says so.

type syncMsg struct {
	changed bool
	note    string
}

type syncTickMsg struct{}

// SyncEvery: how often the catalogues are compared with the channel.
var SyncEvery = time.Hour

func (m *Model) syncCatalogues() tea.Cmd {
	m.syncing = true
	a := m.a
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		changed, note := a.SyncCatalogues(ctx)
		return syncMsg{changed, note}
	}
}

func syncLater() tea.Cmd {
	return tea.Tick(SyncEvery, func(time.Time) tea.Msg { return syncTickMsg{} })
}

func loadCatalogues(m *Model) tea.Cmd {
	a := m.a
	return func() tea.Msg {
		ox, err := a.Options(context.Background())
		if err != nil {
			return loadedMsg{err: err}
		}
		ix, err := a.Index(context.Background())
		return loadedMsg{ox: ox, ix: ix, err: err}
	}
}
