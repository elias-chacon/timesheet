package app

import (
	"errors"

	"github.com/elias-chacon/timesheet/internal/store"
)

// MensagemDeFalha é o texto do aviso quando o app não consegue iniciar (ex.:
// banco de uma versão mais nova, RN29). Os diálogos do Wails só aparecem com o
// app rodando, então main avisa pelo sistema (AvisarFalha).
func MensagemDeFalha(err error) string {
	if errors.Is(err, store.ErrBancoMaisNovo) {
		return "O banco de dados do Timesheet é de uma versão mais nova do que esta.\n\n" +
			"Instale a versão mais recente do Timesheet. Os dados não foram alterados."
	}
	return "Não foi possível abrir o Timesheet.\n\n" + err.Error()
}
