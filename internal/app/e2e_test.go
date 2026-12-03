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
