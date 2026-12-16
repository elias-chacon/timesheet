package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/elias-chacon/timesheet/internal/localizacao"
)

// VariavelPortaE2E liga a porta de depuração do WebView2 para os testes e2e
// (Playwright conecta por CDP). Sem a variável, nada muda (DT-14).
const VariavelPortaE2E = "TIMESHEET_E2E_CDP_PORT"

// ArgumentosNavegadorE2E devolve o argumento do WebView2 que abre a porta de
// depuração quando a variável traz uma porta válida (1024–65535); senão, nada.
// O WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS não serve: o Wails já passa
// argumentos pela API e o WebView2 ignora a variável nesse caso.
func ArgumentosNavegadorE2E(getenv func(string) string) []string {
	porta, err := strconv.Atoi(getenv(VariavelPortaE2E))
	if err != nil || porta < 1024 || porta > 65535 {
		return nil
	}
	return []string{"--remote-debugging-port=" + strconv.Itoa(porta)}
}

// IdentificadorInstancia devolve o ID da instância única. Em teste e2e (porta
// válida em TIMESHEET_E2E_CDP_PORT) usa um ID próprio por porta, para o app de
// teste abrir mesmo com o Timesheet do usuário aberto (cada um com seu banco).
func IdentificadorInstancia(base string, getenv func(string) string) string {
	if len(ArgumentosNavegadorE2E(getenv)) == 0 {
		return base
	}
	return base + ".e2e." + getenv(VariavelPortaE2E)
}

// ModoE2E diz se o app roda sob o e2e (porta de depuração válida): toast e
// início com o sistema viram dublês, sem efeito no Windows do usuário.
func ModoE2E(getenv func(string) string) bool {
	return len(ArgumentosNavegadorE2E(getenv)) > 0
}

// VariavelLocalizacaoE2E é a cidade que o "Detectar localização" devolve no
// e2e ("Cidade/UF/fonte", fonte sistema ou ip): o teste nunca lê o serviço de
// localização nem chama a internet (RN40). Vazia = detecção indisponível.
const VariavelLocalizacaoE2E = "TIMESHEET_E2E_LOCALIZACAO"

// DeteccaoDe devolve a detecção real ou, no e2e, a da variável.
func DeteccaoDe(getenv func(string) string, real func(context.Context) (localizacao.Lugar, error)) func(context.Context) (localizacao.Lugar, error) {
	if !ModoE2E(getenv) {
		return real
	}
	partes := strings.Split(getenv(VariavelLocalizacaoE2E), "/")
	return func(context.Context) (localizacao.Lugar, error) {
		if len(partes) != 3 {
			return localizacao.Lugar{}, localizacao.ErrIndisponivel
		}
		return localizacao.Lugar{Cidade: partes[0], UF: partes[1], Fonte: partes[2]}, nil
	}
}
