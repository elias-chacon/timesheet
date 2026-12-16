package app

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/elias-chacon/timesheet/internal/localizacao"
)

func TestArgumentosNavegadorE2E(t *testing.T) {
	casos := map[string][]string{
		"":      nil,
		"abc":   nil,
		"80":    nil,
		"70000": nil,
		"9333":  {"--remote-debugging-port=9333"},
	}
	for valor, esperado := range casos {
		got := ArgumentosNavegadorE2E(func(string) string { return valor })
		if !slices.Equal(got, esperado) {
			t.Errorf("%q: %v, esperado %v", valor, got, esperado)
		}
	}
}

func TestIdentificadorInstancia(t *testing.T) {
	if got := IdentificadorInstancia("app", func(string) string { return "" }); got != "app" {
		t.Errorf("sem e2e = %q", got)
	}
	if got := IdentificadorInstancia("app", func(string) string { return "80" }); got != "app" {
		t.Errorf("porta inválida = %q", got)
	}
	if got := IdentificadorInstancia("app", func(string) string { return "9333" }); got != "app.e2e.9333" {
		t.Errorf("e2e = %q", got)
	}
}

func TestDeteccaoDeNoE2E(t *testing.T) {
	ctx := context.Background()
	real := func(context.Context) (localizacao.Lugar, error) { return localizacao.Lugar{Cidade: "real"}, nil }
	fora := func(string) string { return "" }
	if l, _ := DeteccaoDe(fora, real)(ctx); l.Cidade != "real" {
		t.Fatalf("fora do e2e = %+v", l)
	}
	env := map[string]string{VariavelPortaE2E: "9333", VariavelLocalizacaoE2E: "Curitiba/PR/ip"}
	if l, err := DeteccaoDe(func(k string) string { return env[k] }, real)(ctx); err != nil ||
		l != (localizacao.Lugar{Cidade: "Curitiba", UF: "PR", Fonte: "ip"}) {
		t.Fatalf("e2e = %+v, %v", l, err)
	}
	delete(env, VariavelLocalizacaoE2E)
	if _, err := DeteccaoDe(func(k string) string { return env[k] }, real)(ctx); !errors.Is(err, localizacao.ErrIndisponivel) {
		t.Fatalf("e2e sem variável = %v", err)
	}
}
