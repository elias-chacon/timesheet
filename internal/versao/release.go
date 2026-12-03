package versao

import (
	"errors"
	"fmt"
	"strings"
)

// ErrSemNotas indica CHANGELOG sem seção (ou com seção vazia) para a versão.
var ErrSemNotas = errors.New("CHANGELOG sem notas para a versão")

// semRegrasNovas é a nota usada ao publicar versão sem itens em "Não publicado".
const semRegrasNovas = "- Sem regras de negócio novas nesta versão."

// AtualizarInfoPlist troca CFBundleVersion e CFBundleShortVersionString do
// build/darwin/Info.plist (macOS lê a versão do pacote .app daí).
func AtualizarInfoPlist(conteudo string, v Versao) (string, error) {
	linhas := strings.Split(conteudo, "\n")
	for _, chave := range []string{"CFBundleVersion", "CFBundleShortVersionString"} {
		i := indiceContendo(linhas, "<key>"+chave+"</key>", 0)
		if i < 0 || i+1 >= len(linhas) {
			return "", fmt.Errorf("%w: %s no Info.plist", ErrSemCampoVersao, chave)
		}
		linha := linhas[i+1]
		ini, fim := strings.Index(linha, "<string>"), strings.Index(linha, "</string>")
		if ini < 0 || fim < ini {
			return "", fmt.Errorf("%w: valor de %s no Info.plist", ErrSemCampoVersao, chave)
		}
		linhas[i+1] = linha[:ini+len("<string>")] + v.String() + linha[fim:]
	}
	return strings.Join(linhas, "\n"), nil
}

// NotasDaVersao devolve o corpo da seção "## VERSÃO" do CHANGELOG, usado como
// descrição da Release no GitLab.
func NotasDaVersao(changelog string, v Versao) (string, error) {
	linhas := strings.Split(changelog, "\n")
	inicio := indiceLinha(linhas, "## "+v.String(), 0)
	if inicio < 0 {
		return "", fmt.Errorf("%w %s", ErrSemNotas, v)
	}
	fim := indiceTitulo(linhas, inicio+1)
	if fim < 0 {
		fim = len(linhas)
	}
	notas := strings.TrimSpace(strings.Join(linhas[inicio+1:fim], "\n"))
	if notas == "" {
		return "", fmt.Errorf("%w %s (seção vazia)", ErrSemNotas, v)
	}
	return notas, nil
}

// PublicarVersao prepara o CHANGELOG para a tag: renomeia "Não publicado" para a
// versão; sem essa seção, cria a da versão com nota padrão. Versão já presente
// deixa o texto como está.
func PublicarVersao(changelog string, v Versao) string {
	titulo := "## " + v.String()
	linhas := strings.Split(changelog, "\n")
	if indiceLinha(linhas, titulo, 0) >= 0 {
		return changelog
	}
	if i := indiceLinha(linhas, SecaoNaoPublicada, 0); i >= 0 {
		linhas[i] = titulo
		return strings.Join(linhas, "\n")
	}
	pos := indiceTitulo(linhas, 0)
	if pos < 0 {
		return strings.TrimRight(changelog, "\n") + "\n\n" + titulo + "\n\n" + semRegrasNovas + "\n"
	}
	return strings.Join(inserir(linhas, pos, titulo, "", semRegrasNovas, ""), "\n")
}

func indiceContendo(linhas []string, trecho string, desde int) int {
	for i := desde; i < len(linhas); i++ {
		if strings.Contains(linhas[i], trecho) {
			return i
		}
	}
	return -1
}
