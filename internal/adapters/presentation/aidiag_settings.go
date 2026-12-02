package presentation

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"infradesktop/internal/adapters/aidiag"
	domaidiag "infradesktop/internal/modules/aidiag"
)

type AIBindingTestInput struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

type AIBindingTestResult struct {
	Code      string   `json:"code"`
	ID        string   `json:"id"`
	State     string   `json:"state"`
	Step      int      `json:"step"`
	Details   []string `json:"details"`
	Answer    string   `json:"answer,omitempty"`
	Error     string   `json:"error,omitempty"`
	ElapsedMS int64    `json:"elapsed_ms"`
}

type aiBindingTest struct {
	result  AIBindingTestResult
	binding aidiag.ProviderBinding
	expires time.Time
}

func (a *App) loadAIBindings() (aidiag.BindingSettings, error) {
	root := a.aiStateRoot()
	a.aiDiag.settingsMu.Lock()
	defer a.aiDiag.settingsMu.Unlock()
	return aidiag.LoadBindingSettings(root)
}

func (a *App) updateAIBindings(update func(*aidiag.BindingSettings) bool) string {
	root := a.aiStateRoot()
	a.aiDiag.settingsMu.Lock()
	defer a.aiDiag.settingsMu.Unlock()
	settings, err := aidiag.LoadBindingSettings(root)
	if err != nil {
		return "UNAVAILABLE"
	}
	if !update(&settings) {
		return "INVALID_REQUEST"
	}
	if err := aidiag.SaveBindingSettings(root, settings); err != nil {
		return "UNAVAILABLE"
	}
	return "OK"
}

func (a *App) AIBindingTestStart(input AIBindingTestInput) AIBindingTestResult {
	provider, ok := domaidiag.NormalizeProvider(input.Provider)
	if !ok || !aidiag.ValidBindingOptions(provider, input.Model, input.Effort) {
		return AIBindingTestResult{Code: "INVALID_REQUEST"}
	}
	started := AIBindingTestResult{Code: "OK", ID: uuid.NewString(), State: "RUNNING", Step: 1}
	test := &aiBindingTest{
		result:  started,
		binding: aidiag.ProviderBinding{Provider: provider, Model: strings.TrimSpace(input.Model), Effort: input.Effort},
		expires: time.Now().Add(10 * time.Minute),
	}
	a.aiDiag.mu.Lock()
	if a.aiDiag.tests == nil {
		a.aiDiag.tests = make(map[string]*aiBindingTest)
	}
	for id, prior := range a.aiDiag.tests {
		if time.Now().After(prior.expires) {
			delete(a.aiDiag.tests, id)
		}
	}
	a.aiDiag.tests[started.ID] = test
	a.aiDiag.mu.Unlock()
	go a.runAIBindingTest(test)
	return started
}

func (a *App) runAIBindingTest(test *aiBindingTest) {
	started := time.Now()
	binary, err := a.resolveProductMCPBin()
	if err != nil {
		// Let the test report CLI and login independently of the MCP installation.
		binary = "/nonexistent/infranet-ai-mcp"
	}
	answer, err := aidiag.TestBinding(context.Background(), test.binding, binary, func(check aidiag.BindingCheck) {
		a.aiDiag.mu.Lock()
		defer a.aiDiag.mu.Unlock()
		test.result.Step = check.Step
		if check.Detail != "" {
			test.result.Details = append(test.result.Details, check.Detail)
		}
	})
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	test.result.ElapsedMS = time.Since(started).Milliseconds()
	if err != nil {
		test.result.State, test.result.Error = "FAILED", err.Error()
		return
	}
	test.result.State, test.result.Answer = "SUCCEEDED", answer
	test.binding.TestedAt, test.binding.TestMS = time.Now().UTC(), test.result.ElapsedMS
}

func (a *App) AIBindingTestStatus(id string) AIBindingTestResult {
	a.aiDiag.mu.Lock()
	defer a.aiDiag.mu.Unlock()
	test := a.aiDiag.tests[id]
	if test == nil {
		return AIBindingTestResult{Code: "INVALID_REQUEST"}
	}
	out := test.result
	out.Details = append([]string{}, out.Details...)
	return out
}

func (a *App) AIBindingSave(testID string) string {
	a.aiDiag.mu.Lock()
	test := a.aiDiag.tests[testID]
	if test == nil || test.result.State != "SUCCEEDED" || time.Now().After(test.expires) {
		a.aiDiag.mu.Unlock()
		return "INVALID_REQUEST"
	}
	binding := test.binding
	a.aiDiag.mu.Unlock()

	code := a.updateAIBindings(func(settings *aidiag.BindingSettings) bool {
		settings.Providers[binding.Provider] = binding
		if settings.Default == "" {
			settings.Default = binding.Provider
		}
		return true
	})
	if code == "OK" {
		a.aiDiag.mu.Lock()
		delete(a.aiDiag.tests, testID)
		a.aiDiag.mu.Unlock()
	}
	return code
}

func (a *App) AIBindingRemove(provider string) string {
	return a.updateAIBindings(func(settings *aidiag.BindingSettings) bool {
		key := domaidiag.Provider(provider)
		// ignored: only provider membership is needed.
		if _, ok := settings.Providers[key]; !ok {
			return false
		}
		delete(settings.Providers, key)
		if settings.Default == key {
			settings.Default = firstLinkedProvider(settings.Providers)
		}
		return true
	})
}

func firstLinkedProvider(providers map[domaidiag.Provider]aidiag.ProviderBinding) domaidiag.Provider {
	for _, provider := range []domaidiag.Provider{domaidiag.ProviderClaude, domaidiag.ProviderCodex, domaidiag.ProviderAgy} {
		// ignored: only provider membership is needed.
		if _, ok := providers[provider]; ok {
			return provider
		}
	}
	return ""
}

func (a *App) AIBindingPreferences(provider string, timeout int) string {
	return a.updateAIBindings(func(settings *aidiag.BindingSettings) bool {
		key := domaidiag.Provider(provider)
		// ignored: only provider membership is needed.
		_, found := settings.Providers[key]
		if !aidiag.ValidAIResponseDeadline(timeout) || (provider != "" && !found) {
			return false
		}
		settings.Default, settings.TimeoutSec = key, timeout
		return true
	})
}
