package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepararNomeCliente(t *testing.T) {
	if nome, err := PrepararNomeCliente("  Empresa   ABC "); err != nil || nome != "Empresa ABC" {
		t.Fatalf("nome = %q, %v", nome, err)
	}
	if _, err := PrepararNomeCliente(" \t "); !errors.Is(err, ErrNomeCliente) {
		t.Fatalf("vazio: %v", err)
	}
	if _, err := PrepararNomeCliente(strings.Repeat("á", MaxNomeCliente)); err != nil {
		t.Fatalf("no limite: %v", err)
	}
	if _, err := PrepararNomeCliente(strings.Repeat("a", MaxNomeCliente+1)); !errors.Is(err, ErrTextoLongo) {
		t.Fatalf("longo: %v", err)
	}
}
