package versao

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// SecaoNaoPublicada acumula no CHANGELOG as regras concluídas até a próxima tag.
const SecaoNaoPublicada = "## Não publicado"

var (
	// ErrSemCampoVersao indica arquivo de metadados sem o campo de versão esperado.
	ErrSemCampoVersao = errors.New("campo de versão não encontrado")
	// ErrRegra indica código de regra fora do formato RN + dígitos (ex.: RN02).
	ErrRegra = errors.New("regra deve ter o formato RN seguido de dígitos (ex.: RN02)")
)

// AtualizarConfigYAML troca a versão do bloco info de build/config.yml,
// preservando comentários e o resto do arquivo.
func AtualizarConfigYAML(conteudo string, v Versao) (string, error) {
	const prefixo = `  version: "`
	linhas := strings.Split(conteudo, "\n")
	noInfo := false
	for i, linha := range linhas {
		switch {
		case strings.HasPrefix(linha, "info:"):
			noInfo = true
		case noInfo && linha != "" && !strings.HasPrefix(linha, " ") && !strings.HasPrefix(linha, "#"):
			noInfo = false
		case noInfo && strings.HasPrefix(linha, prefixo):
			fim := strings.Index(linha[len(prefixo):], `"`)
			if fim < 0 {
				return "", fmt.Errorf("%w: linha %d sem aspas de fechamento", ErrSemCampoVersao, i+1)
			}
			linhas[i] = prefixo + v.String() + linha[len(prefixo)+fim:]
			return strings.Join(linhas, "\n"), nil
		}
	}
	return "", fmt.Errorf("%w: info.version em config.yml", ErrSemCampoVersao)
}

// AtualizarInfoJSON troca as versões de build/windows/info.json, usado pelo
// `wails3 generate syso` para as propriedades do executável.
func AtualizarInfoJSON(conteudo []byte, v Versao) ([]byte, error) {
	var info map[string]any
	if err := json.Unmarshal(conteudo, &info); err != nil {
		return nil, fmt.Errorf("info.json inválido: %w", err)
	}
	fixo, ok := info["fixed"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: fixed", ErrSemCampoVersao)
	}
	fixo["file_version"] = v.String()
	fixo["product_version"] = v.String()

	textos, _ := info["info"].(map[string]any)
	for _, idioma := range textos {
		if campos, ok := idioma.(map[string]any); ok {
			campos["FileVersion"] = v.String()
			campos["ProductVersion"] = v.String()
		}
	}
	saida, err := json.MarshalIndent(info, "", "\t")
	if err != nil {
		return nil, err
	}
	return append(saida, '\n'), nil
}

// RegistrarRegra acrescenta "- RN##: descrição" à seção "Não publicado" do
// CHANGELOG, criando a seção antes da primeira versão publicada se faltar.
func RegistrarRegra(changelog, regra, descricao string) (string, error) {
	if !regraValida(regra) {
		return "", fmt.Errorf("%w: %q", ErrRegra, regra)
	}
	item := "- " + regra
	if d := strings.TrimSpace(descricao); d != "" {
		item += ": " + d
	}

	linhas := strings.Split(strings.TrimRight(changelog, "\n"), "\n")
	inicio := indiceLinha(linhas, SecaoNaoPublicada, 0)
	if inicio < 0 {
		pos := indiceTitulo(linhas, 0)
		if pos < 0 {
			pos = len(linhas)
		}
		novas := []string{SecaoNaoPublicada, ""}
		inicio = pos
		if pos > 0 && strings.TrimSpace(linhas[pos-1]) != "" {
			novas = append([]string{""}, novas...)
			inicio = pos + 1
		}
		linhas = inserir(linhas, pos, novas...)
	}
	fim := indiceTitulo(linhas, inicio+1)
	if fim < 0 {
		fim = len(linhas)
	}
	ultimo := inicio
	for i := inicio + 1; i < fim; i++ {
		if strings.TrimSpace(linhas[i]) != "" {
			ultimo = i
		}
	}
	if ultimo == inicio {
		linhas = inserir(linhas, inicio+1, "", item)
	} else {
		linhas = inserir(linhas, ultimo+1, item)
	}
	return strings.TrimRight(strings.Join(linhas, "\n"), "\n") + "\n", nil
}

func regraValida(regra string) bool {
	numero, ok := strings.CutPrefix(regra, "RN")
	if !ok || numero == "" {
		return false
	}
	for _, r := range numero {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func indiceLinha(linhas []string, alvo string, desde int) int {
	for i := desde; i < len(linhas); i++ {
		if strings.TrimSpace(linhas[i]) == alvo {
			return i
		}
	}
	return -1
}

func indiceTitulo(linhas []string, desde int) int {
	for i := desde; i < len(linhas); i++ {
		if strings.HasPrefix(linhas[i], "## ") {
			return i
		}
	}
	return -1
}

func inserir(linhas []string, pos int, novas ...string) []string {
	resultado := make([]string, 0, len(linhas)+len(novas))
	resultado = append(resultado, linhas[:pos]...)
	resultado = append(resultado, novas...)
	return append(resultado, linhas[pos:]...)
}
