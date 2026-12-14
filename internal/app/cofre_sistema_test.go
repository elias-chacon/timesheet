package app

import (
	"os"
	"testing"
)

// TestCofreDoSistemaReal grava, lê e apaga o token no cofre de verdade do
// sistema (Secret Service, Chaveiro, Gerenciador de Credenciais). Só roda com
// TIMESHEET_TESTE_COFRE=sessao-isolada, porque mexe no cofre do usuário
// (entrada Timesheet/jira-cliente-999999): use numa sessão descartável, como a de validação no Linux
// (dbus-run-session com um gnome-keyring próprio; Comandos de Referência).
func TestCofreDoSistemaReal(t *testing.T) {
	if os.Getenv("TIMESHEET_TESTE_COFRE") != "sessao-isolada" {
		t.Skip("cofre real só em sessão isolada (TIMESHEET_TESTE_COFRE=sessao-isolada)")
	}
	c := NewCofreKeyring()
	const cliente = 999999 // conta que nenhum cliente real usa
	if err := c.Gravar(cliente, "token-de-teste"); err != nil {
		t.Fatalf("Gravar: %v", err)
	}
	if v, err := c.Ler(cliente); err != nil || v != "token-de-teste" {
		t.Fatalf("Ler = %q, %v", v, err)
	}
	if err := c.Apagar(cliente); err != nil {
		t.Fatalf("Apagar: %v", err)
	}
	if v, err := c.Ler(cliente); err != nil || v != "" {
		t.Fatalf("depois de apagar, Ler = %q, %v", v, err)
	}
	if err := c.Apagar(cliente); err != nil {
		t.Fatalf("Apagar de novo: %v", err)
	}
}
