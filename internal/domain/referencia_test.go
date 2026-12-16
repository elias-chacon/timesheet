package domain

import (
	"strings"
	"testing"
)

func TestEscopos(t *testing.T) {
	m := Municipio{IBGE: 4106902, Nome: "Curitiba", UF: "PR"}
	e := EscoposDe(m)
	if len(e) != 2 || e[0] != "uf:PR" || e[1] != "ibge:4106902" || e[0].UF() != "PR" || e[1].IBGE() != 4106902 ||
		e[0].IBGE() != 0 || e[1].UF() != "" {
		t.Fatalf("escopos = %v", e)
	}
	if EscoposDe(Municipio{}) != nil {
		t.Error("sem localização tem escopo")
	}
	for _, invalido := range []Escopo{"uf:pr", "uf:PRR", "ibge:12", "ibge:x", "nacional"} {
		if invalido.Valido() {
			t.Errorf("%q válido", invalido)
		}
	}
}

func TestReferenciaDe(t *testing.T) {
	if _, ok, err := ReferenciaDe(ItemAPI{ID: "n", Data: "01/01/2026", Nome: "Ano Novo", Tipo: "NACIONAL"}); ok || err != nil {
		t.Error("nacional entrou")
	}
	if _, ok, err := ReferenciaDe(ItemAPI{ID: "f", Data: "16/02/2026", Nome: "Carnaval", Tipo: "FACULTATIVO"}); ok || err != nil {
		t.Error("facultativo nacional entrou")
	}
	r, ok, err := ReferenciaDe(ItemAPI{ID: " m ", Data: "2026-09-08", Nome: strings.Repeat("á", 120), Tipo: "municipal",
		UF: "pr", CodigoIBGE: 4106902})
	if err != nil || !ok || r.IDAPI != "m" || r.UF != "PR" || r.Escopo() != "ibge:4106902" {
		t.Fatalf("municipal = %+v, %v, %v", r, ok, err)
	}
	f := r.Feriado()
	if len([]rune(f.Motivo)) != MaxMotivoFeriado || f.Origem != OrigemReferencia || f.IBGE != 4106902 || f.IDAPI != "m" {
		t.Fatalf("feriado = %+v", f)
	}
	e, _, _ := ReferenciaDe(ItemAPI{ID: "e", Data: "09/07/2026", Nome: "Revolução", Tipo: "ESTADUAL", UF: "SP", CodigoIBGE: 0})
	if e.Escopo() != "uf:SP" || e.Feriado().IBGE != 0 || e.Feriado().Abrangencia != AbrangenciaEstadual {
		t.Fatalf("estadual = %+v", e)
	}
	for _, ruim := range []ItemAPI{
		{ID: "a", Data: "31/02/2026", Nome: "X", Tipo: "ESTADUAL", UF: "SP"},
		{ID: "b", Data: "01/02/2026", Nome: "X", Tipo: "OUTRO", UF: "SP"},
		{ID: "", Data: "01/02/2026", Nome: "X", Tipo: "ESTADUAL", UF: "SP"},
		{ID: "c", Data: "01/02/2026", Nome: " ", Tipo: "ESTADUAL", UF: "SP"},
	} {
		if _, _, err := ReferenciaDe(ruim); err == nil {
			t.Errorf("aceitou %+v", ruim)
		}
	}
}
