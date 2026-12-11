package app

import (
	"os"
	"testing"
)

// TestCofreDoSistemaReal grava, lê e apaga o token no cofre de verdade do
// sistema (Secret Service, Chaveiro, Gerenciador de Credenciais). Só roda com
// TIMESHEET_TESTE_COFRE=sessao-isolada, porque sobrescreve a entrada
// Timesheet/jira: use numa sessão descartável, como a de validação no Linux
// (dbus-run-session com um gnome-keyring próprio; Comandos de Referência).
func TestCofreDoSistemaReal(t *testing.T) {
	if os.Getenv("TIMESHEET_TESTE_COFRE") != "sessao-isolada" {
		t.Skip("cofre real só em sessão isolada (TIMESHEET_TESTE_COFRE=sessao-isolada)")
	}
	c := NewCofreKeyring()
	if err := c.Gravar("token-de-teste"); err != nil {
		t.Fatalf("Gravar: %v", err)
	}
	if v, err := c.Ler(); err != nil || v != "token-de-teste" {
		t.Fatalf("Ler = %q, %v", v, err)
	}
	if err := c.Apagar(); err != nil {
		t.Fatalf("Apagar: %v", err)
	}
	if v, err := c.Ler(); err != nil || v != "" {
		t.Fatalf("depois de apagar, Ler = %q, %v", v, err)
	}
	if err := c.Apagar(); err != nil {
		t.Fatalf("Apagar de novo: %v", err)
	}
}
