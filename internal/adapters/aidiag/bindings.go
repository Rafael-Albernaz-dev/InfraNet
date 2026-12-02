package aidiag

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"

	domaidiag "infradesktop/internal/modules/aidiag"
)

type ProviderBinding struct {
	Provider domaidiag.Provider `json:"provider"`
	Model    string             `json:"model"`
	Effort   string             `json:"effort"`
	TestedAt time.Time          `json:"tested_at"`
	TestMS   int64              `json:"test_ms"`
}

type BindingSettings struct {
	Providers  map[domaidiag.Provider]ProviderBinding `json:"providers"`
	Default    domaidiag.Provider                     `json:"default"`
	TimeoutSec int                                    `json:"timeout_sec"`
}

const bindingFilename = "ai-bindings.json"

func LoadBindingSettings(root string) (BindingSettings, error) {
	st := BindingSettings{Providers: map[domaidiag.Provider]ProviderBinding{}, TimeoutSec: 120}
	file, err := os.OpenFile(filepath.Join(root, bindingFilename), os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return st, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > 16*1024 {
		return st, errors.New("arquivo de vínculos inválido")
	}
	dec := json.NewDecoder(io.LimitReader(file, 16*1024))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&st); err != nil {
		return st, err
	}
	if !validBindingSettings(st) {
		return st, errors.New("configuração de IA inválida")
	}
	return st, nil
}

func validBindingSettings(st BindingSettings) bool {
	if st.Providers == nil || !ValidAIResponseDeadline(st.TimeoutSec) {
		return false
	}
	// ignored: only provider membership is needed to validate the default.
	if _, ok := st.Providers[st.Default]; st.Default != "" && !ok {
		return false
	}
	for provider, binding := range st.Providers {
		if binding.Provider != provider || !ValidBindingOptions(provider, binding.Model, binding.Effort) {
			return false
		}
	}
	return true
}

func ValidAIResponseDeadline(secs int) bool { return secs == 60 || secs == 120 || secs == 300 }

func ValidEffort(effort string) bool {
	return effort == "low" || effort == "medium" || effort == "high"
}

func ValidBindingOptions(provider domaidiag.Provider, model, effort string) bool {
	canonical, ok := domaidiag.NormalizeProvider(string(provider))
	return ok && canonical == provider && len(model) <= 100 && ValidEffort(effort)
}

func SaveBindingSettings(root string, st BindingSettings) error {
	if !validBindingSettings(st) {
		return errors.New("configuração de IA inválida")
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(root, ".ai-bindings-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := json.NewEncoder(tmp).Encode(st); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Sync(); err != nil {
		return errors.Join(err, tmp.Close())
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(root, bindingFilename))
}
