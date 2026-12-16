package domain

import (
	"strings"
	"testing"
	"time"
)

func TestAbasDoAno(t *testing.T) {
	d := func(s string) time.Time {
		v, err := time.Parse(FormatoData, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	p := func(id int64, inicio, fim string) Planilha {
		return Planilha{ID: id, Inicio: d(inicio), Fim: d(fim), Titulo: inicio + "/" + fim}
	}
	todas := []Planilha{
		p(6, "2027-01-16", "2027-02-15"), // ano seguinte: fora
		p(5, "2026-12-16", "2027-01-15"), // fim em 2027: fora
		p(4, "2026-11-16", "2026-12-15"),
		p(3, "2026-10-16", "2026-11-15"),
		// setembro não existe: pulado
		p(2, "2026-08-16", "2026-09-15"),
		p(1, "2025-12-16", "2026-01-15"), // começa em 2025, termina em 2026: entra (P33)
		p(0, "2025-11-16", "2025-12-15"), // ano anterior: fora
	}
	titulos := func(ps []Planilha) string {
		var s []string
		for _, x := range ps {
			s = append(s, x.Titulo)
		}
		return strings.Join(s, " ")
	}
	if got := titulos(AbasDoAno(todas, todas[3])); got != "2026-10-16/2026-11-15 2026-08-16/2026-09-15 2025-12-16/2026-01-15" {
		t.Fatalf("aberta outubro = %s", got)
	}
	if got := titulos(AbasDoAno(todas, todas[1])); got != "2026-12-16/2027-01-15" {
		t.Fatalf("aberta dez/jan (ano 2027) = %s", got)
	}
	if got := titulos(AbasDoAno(todas, todas[2])); !strings.HasPrefix(got, "2026-11-16/2026-12-15 2026-10-16/2026-11-15") || strings.Count(got, " ")+1 != 4 {
		t.Fatalf("aberta novembro = %s", got)
	}
	if got := AbasDoAno(nil, todas[2]); len(got) != 1 || got[0].ID != 4 {
		t.Fatalf("sem lista = %v", got)
	}
}
