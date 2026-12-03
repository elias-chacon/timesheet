package app

import (
	"slices"
	"testing"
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
