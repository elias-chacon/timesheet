package app

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/store"
)

func TestMensagemDeFalha(t *testing.T) {
	mais := fmt.Errorf("error starting service 'app.Banco': %w", store.ErrBancoMaisNovo)
	if m := MensagemDeFalha(mais); !strings.Contains(m, "versão mais nova") || strings.Contains(m, "error starting") {
		t.Errorf("banco mais novo = %q", m)
	}
	if m := MensagemDeFalha(errors.New("disco cheio")); !strings.Contains(m, "disco cheio") {
		t.Errorf("outra falha = %q", m)
	}
}
