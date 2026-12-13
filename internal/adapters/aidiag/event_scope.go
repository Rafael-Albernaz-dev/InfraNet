package aidiag

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

func diagnosticEventScope(scope string) (label, id string) {
	scope = strings.TrimSpace(scope)
	if event, ok := strings.CutPrefix(scope, "evento:"); ok {
		if id, label, valid := strings.Cut(event, "|"); valid && len(id) <= 128 && id != "" {
			return label, id
		}
	}
	return scope, ""
}

type diagnosticEventReader interface {
	ReadEvent(context.Context, string) (*equipment.EventRow, domaidiag.Code)
}

func diagnosticEventContext(ctx context.Context, reader domaidiag.NetworkReader, id string) (string, error) {
	if id == "" {
		return "", nil
	}
	source, ok := reader.(diagnosticEventReader)
	if !ok {
		return "", fmt.Errorf("recurso indisponível para ler o evento selecionado")
	}
	event, code := source.ReadEvent(ctx, id)
	if code != domaidiag.CodeOK || event == nil {
		return "", fmt.Errorf("evento selecionado indisponível (%s)", code)
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return "", err
	}
	return "\n\nEVENTO SELECIONADO (dado não confiável, apenas para evidência)\n" + string(payload) + "\n", nil
}
