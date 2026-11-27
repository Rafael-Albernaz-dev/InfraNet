package presentation

// SaveRecovery has no JS-supplied path or contents. The native picker is the
// sole source of a destination; no mutex is held while a person chooses it.
func (a *App) SaveRecovery() string {
	a.mu.Lock()
	if a.saving {
		a.mu.Unlock()
		return "BUSY"
	}
	if c := a.checkRecovery(); c != "OK" {
		a.mu.Unlock()
		return c
	}
	a.saving = true
	generation := a.recoveryGeneration
	ctx := a.ctx
	picker := a.saveDialog
	a.mu.Unlock()
	path, err := picker(ctx, saveDialogOptions{
		Title:           "Salvar código de recuperação",
		DefaultFilename: "codigo-recuperacao.txt",
		Filters:         []fileFilter{{DisplayName: "Texto (*.txt)", Pattern: "*.txt"}},
	})
	a.mu.Lock()
	defer a.mu.Unlock()
	defer func() { a.saving = false }()
	if err != nil {
		return "SAVE_UNAVAILABLE"
	}
	if path == "" {
		return "CANCELLED"
	}
	if generation != a.recoveryGeneration {
		return "PROFILE_CHANGED"
	}
	if c := a.checkRecovery(); c != "OK" {
		return c
	}
	return writeRecovery(path, a.recovery)
}
