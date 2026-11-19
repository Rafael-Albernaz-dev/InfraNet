package pppoeparse

import (
	"strings"
	"testing"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-CARTEIRA (Claude, 19/11). Não editar.
// O catálogo passa a ler nome e faixas dos pools (/ip pool), só leitura, para
// saber se o IP da sessão está num pool de bloqueio. Nunca os endereços em uso
// (/ip pool used), que trazem o login de cada cliente.
func TestAceiteCarteiraCatalogoLePoolsSemEnderecosEmUso(t *testing.T) {
	for _, want := range []string{"/ip pool find", "get $i name", "get $i ranges"} {
		if !strings.Contains(PPPCatalogCommand, want) {
			t.Fatalf("comando do catálogo sem %q", want)
		}
	}
	for _, forbidden := range []string{"pool used", "password", " print", " set ", " add ", " remove "} {
		if strings.Contains(PPPCatalogCommand, forbidden) {
			t.Fatalf("comando do catálogo contém %q", forbidden)
		}
	}
	text := "P\t1\npool\t*1\t=bloqueados\t=10.24.0.0/22\n" +
		"pool\t*2\t=corte\t=10.30.0.10-10.30.0.20,10.31.0.0/24\nZ\t2\tfalse\n"
	rows, limited, code := ParsePPPCatalog(text)
	if code != equipment.OK || limited || len(rows) != 2 {
		t.Fatal(code, limited, len(rows))
	}
	got := rows[1].Entry
	if rows[0].Kind != "pool" || got.Kind != "pool" || got.Name != "corte" ||
		got.Ranges != "10.30.0.10-10.30.0.20,10.31.0.0/24" {
		t.Fatalf("pool lido errado: %+v", got)
	}
}
