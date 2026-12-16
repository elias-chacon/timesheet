package domain

import (
	"errors"
	"testing"
)

func TestNomeBusca(t *testing.T) {
	casos := map[string]string{
		"São José dos Pinhais":     "sao jose dos pinhais",
		"  ITAPECERICA   da Serra": "itapecerica da serra",
		"Alta Floresta D'Oeste":    "alta floresta d'oeste",
		"Mogi-Guaçu":               "mogi-guacu",
		"":                         "",
	}
	for entrada, esperado := range casos {
		if got := NomeBusca(entrada); got != esperado {
			t.Errorf("NomeBusca(%q) = %q, esperado %q", entrada, got, esperado)
		}
	}
}

func TestLocalizacaoEfetivaEValidar(t *testing.T) {
	ctba := Municipio{IBGE: 4106902, Nome: "Curitiba", UF: "PR"}
	sp := Municipio{IBGE: 3550308, Nome: "São Paulo", UF: "SP"}
	if ctba.Rotulo() != "Curitiba/PR" || (Municipio{}).Rotulo() != "" {
		t.Error("rótulo")
	}
	colab := FeriadosDoCliente{Fonte: FonteColaborador}
	proprio := FeriadosDoCliente{Fonte: FonteCliente, Municipio: sp}
	if colab.Efetiva(ctba) != ctba || proprio.Efetiva(ctba) != sp || colab.Efetiva(Municipio{}).IBGE != 0 {
		t.Error("efetiva")
	}
	if colab.Validar() != nil || proprio.Validar() != nil {
		t.Error("válidos recusados")
	}
	for _, c := range []FeriadosDoCliente{{Fonte: FonteCliente}, {Fonte: "outra"}} {
		if !errors.Is(c.Validar(), ErrLocalizacaoInvalida) {
			t.Errorf("%+v passou", c)
		}
	}
}

func TestFeriadoLocalDaLocalizacao(t *testing.T) {
	ctba := Municipio{IBGE: 4106902, UF: "PR"}
	londrina := Municipio{IBGE: 4113700, UF: "PR"}
	est := Feriado{Abrangencia: AbrangenciaEstadual}.NaLocalizacao(ctba)
	mun := Feriado{Abrangencia: AbrangenciaMunicipal}.NaLocalizacao(ctba)
	nac := Feriado{Abrangencia: AbrangenciaNacional}
	if est.IBGE != 0 || est.UF != "PR" || mun.IBGE != ctba.IBGE {
		t.Fatalf("na localização: %+v %+v", est, mun)
	}
	if !est.Local() || !mun.Local() || nac.Local() {
		t.Error("Local()")
	}
	if !est.Da(londrina) || !mun.Da(ctba) || mun.Da(londrina) || nac.Da(ctba) || est.Da(Municipio{}) || mun.Da(Municipio{}) {
		t.Error("Da()")
	}
}

func TestConflitoNoCliente(t *testing.T) {
	f := Feriado{ID: 1, Data: data("2026-09-08"), Abrangencia: AbrangenciaMunicipal}
	outro := Feriado{ID: 2, Data: data("2025-09-08"), Repete: true, Motivo: "Padroeira", Abrangencia: AbrangenciaMunicipal}
	if c, ok := ConflitoNoCliente(f, []Feriado{f, outro}); !ok || c.ID != 2 {
		t.Fatalf("conflito = %+v, %v", c, ok)
	}
	outro.Excluido = true
	nacional := Feriado{ID: 3, Data: data("2026-09-08"), Abrangencia: AbrangenciaNacional}
	if _, ok := ConflitoNoCliente(f, []Feriado{outro, nacional}); ok {
		t.Fatal("excluído ou nacional contam")
	}
}
