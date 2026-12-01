package main

import (
	"context"
	"time"

	"ramos/internal/preference"
)

func (a *App) GetPreferences() (preference.Snapshot, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.ready(); err != nil {
		return preference.Snapshot{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return a.store.Preferences(ctx)
}

func (a *App) SavePreferences(values preference.Values, revision int64) (preference.Snapshot, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.ready(); err != nil {
		return preference.Snapshot{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	return a.store.SavePreferences(ctx, values, revision)
}
