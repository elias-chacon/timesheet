package app

import "strconv"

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
