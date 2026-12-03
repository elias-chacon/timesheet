package app

import "testing"

func TestVersaoDevolveVersaoDoBuild(t *testing.T) {
	servico := NewSistemaService("1.0.0")

	if got := servico.Versao(); got != "1.0.0" {
		t.Fatalf("Versao() = %q, esperado %q", got, "1.0.0")
	}
}
