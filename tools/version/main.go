// Command version lê e grava a versão 1.MINOR.BUILD do Timesheet (RNF08, DT-11).
// É o único ponto que altera .version e os metadados de build derivados dela.
//
// Uso (na raiz do repositório):
//
//	go run ./tools/version show                    versão atual
//	go run ./tools/version next-build              próxima versão de build (não grava)
//	go run ./tools/version sync VERSAO             grava VERSAO em build/config.yml e build/windows/info.json
//	go run ./tools/version commit-build VERSAO     grava VERSAO em .version após build bem-sucedido
//	go run ./tools/version bump-minor RN## [texto] MINOR +1 por regra concluída e registra no CHANGELOG.md
//	go run ./tools/version release VERSAO          prepara o CHANGELOG para a tag (VERSAO deve ser a de .version)
//	go run ./tools/version check-tag TAG           CI: tag = .version, formato válido e notas no CHANGELOG
//	go run ./tools/version release-notes VERSAO    imprime as notas da versão (descrição da Release)
//	go run ./tools/version release-payload VERSAO URL ARQUIVO...  JSON das notas da release da tag (API v3)
//	go run ./tools/version tag-message VERSAO      mensagem da tag anotada (título + notas)
//
// VERSAO "dev" (build de desenvolvimento) torna sync e commit-build inócuos.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/elias-chacon/timesheet/internal/versao"
)

const versaoDev = "dev"

const (
	arquivoVersao    = ".version"
	arquivoConfig    = "build/config.yml"
	arquivoInfo      = "build/windows/info.json"
	arquivoPlist     = "build/darwin/Info.plist"
	arquivoChangelog = "CHANGELOG.md"
)

var errUso = errors.New("uso: version show | next-build | sync VERSAO | commit-build VERSAO | bump-minor RN## [descrição] | release VERSAO | check-tag TAG | release-notes VERSAO | release-payload VERSAO URL ARQUIVO... | tag-message VERSAO")

func main() {
	if err := executar(os.Args[1:], ".", os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "version:", err)
		os.Exit(1)
	}
}

func executar(args []string, raiz string, saida io.Writer) error {
	if len(args) == 0 {
		return errUso
	}
	comando, resto := args[0], args[1:]
	switch comando {
	case "show":
		atual, err := lerVersao(raiz)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(saida, atual)
		return err
	case "next-build":
		atual, err := lerVersao(raiz)
		if err != nil {
			return err
		}
		proxima, err := atual.ProximoBuild()
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(saida, proxima)
		return err
	case "sync":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return sincronizar(raiz, v) })
	case "commit-build":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return confirmarBuild(raiz, v) })
	case "bump-minor":
		if len(resto) == 0 {
			return errUso
		}
		return subirMinor(raiz, resto[0], strings.Join(resto[1:], " "), saida)
	case "release":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return prepararRelease(raiz, v) })
	case "check-tag":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return conferirTag(raiz, v) })
	case "release-payload":
		if len(resto) < 3 {
			return errUso
		}
		return comArgumentoVersao(resto[:1], func(v versao.Versao) error {
			return imprimirPayload(raiz, v, resto[1], resto[2:], saida)
		})
	case "release-notes":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return imprimirNotas(raiz, v, saida) })
	case "tag-message":
		return comArgumentoVersao(resto, func(v versao.Versao) error { return imprimirMensagemTag(raiz, v, saida) })
	default:
		return fmt.Errorf("comando desconhecido %q; %w", comando, errUso)
	}
}

func comArgumentoVersao(args []string, acao func(versao.Versao) error) error {
	if len(args) != 1 {
		return errUso
	}
	if args[0] == versaoDev {
		return nil
	}
	v, err := versao.Parse(args[0])
	if err != nil {
		return err
	}
	return acao(v)
}

// confirmarBuild grava a versão do build concluído. Mesma versão (CI, que compila
// a tag) não muda nada; saltos ou retrocessos são recusados.
func confirmarBuild(raiz string, v versao.Versao) error {
	atual, err := lerVersao(raiz)
	if err != nil {
		return err
	}
	if v == atual {
		return nil
	}
	esperada, err := atual.ProximoBuild()
	if err != nil {
		return err
	}
	if v != esperada {
		return fmt.Errorf("build %s não é o próximo de %s (esperado %s)", v, atual, esperada)
	}
	return gravarVersao(raiz, v)
}

func subirMinor(raiz, regra, descricao string, saida io.Writer) error {
	atual, err := lerVersao(raiz)
	if err != nil {
		return err
	}
	nova, err := atual.ProximoMinor()
	if err != nil {
		return err
	}
	changelog, err := os.ReadFile(filepath.Join(raiz, arquivoChangelog))
	if err != nil {
		return err
	}
	atualizado, err := versao.RegistrarRegra(string(changelog), regra, descricao)
	if err != nil {
		return err
	}
	if err := sincronizar(raiz, nova); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(raiz, arquivoChangelog), []byte(atualizado), 0o644); err != nil {
		return err
	}
	if err := gravarVersao(raiz, nova); err != nil {
		return err
	}
	_, err = fmt.Fprintf(saida, "%s → %s (%s)\n", atual, nova, regra)
	return err
}

// prepararRelease deixa a seção da versão no CHANGELOG antes de criar a tag.
func prepararRelease(raiz string, v versao.Versao) error {
	if err := exigirVersaoAtual(raiz, v); err != nil {
		return err
	}
	caminho := filepath.Join(raiz, arquivoChangelog)
	changelog, err := os.ReadFile(caminho)
	if err != nil {
		return err
	}
	return os.WriteFile(caminho, []byte(versao.PublicarVersao(string(changelog), v)), 0o644)
}

// conferirTag é a primeira etapa do pipeline de release (RNF09).
func conferirTag(raiz string, v versao.Versao) error {
	if err := exigirVersaoAtual(raiz, v); err != nil {
		return err
	}
	return imprimirNotas(raiz, v, io.Discard)
}

func imprimirNotas(raiz string, v versao.Versao, saida io.Writer) error {
	changelog, err := os.ReadFile(filepath.Join(raiz, arquivoChangelog))
	if err != nil {
		return err
	}
	notas, err := versao.NotasDaVersao(string(changelog), v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(saida, notas)
	return err
}

// payloadRelease é o corpo de POST /projects/:id/repository/tags/:tag/release
// da API v3 (GitLab CE 8.13, sem API de Releases nem de pacotes).
type payloadRelease struct {
	Descricao string `json:"description"`
}

// imprimirPayload monta as notas da release da tag: notas do CHANGELOG, nomes
// dos pacotes e o link de download dos artefatos do job que os gerou.
func imprimirPayload(raiz string, v versao.Versao, url string, arquivos []string, saida io.Writer) error {
	var texto strings.Builder
	if err := imprimirNotas(raiz, v, &texto); err != nil {
		return err
	}
	texto.WriteString("\n### Pacotes\n\n")
	for _, arquivo := range arquivos {
		fmt.Fprintf(&texto, "- `%s`\n", filepath.Base(arquivo))
	}
	fmt.Fprintf(&texto, "\n[Baixar todos os pacotes](%s)\n", url)
	return json.NewEncoder(saida).Encode(payloadRelease{Descricao: strings.TrimSpace(texto.String())})
}

// imprimirMensagemTag escreve a mensagem da tag anotada: título e notas da
// versão, visíveis na página de tags do GitLab mesmo sem release.
func imprimirMensagemTag(raiz string, v versao.Versao, saida io.Writer) error {
	if _, err := fmt.Fprintf(saida, "Timesheet %s\n\n", v); err != nil {
		return err
	}
	return imprimirNotas(raiz, v, saida)
}

func exigirVersaoAtual(raiz string, v versao.Versao) error {
	atual, err := lerVersao(raiz)
	if err != nil {
		return err
	}
	if v != atual {
		return fmt.Errorf("versão %s difere de .version (%s)", v, atual)
	}
	return nil
}

func sincronizar(raiz string, v versao.Versao) error {
	caminhoConfig := filepath.Join(raiz, arquivoConfig)
	config, err := os.ReadFile(caminhoConfig)
	if err != nil {
		return err
	}
	novoConfig, err := versao.AtualizarConfigYAML(string(config), v)
	if err != nil {
		return err
	}
	caminhoInfo := filepath.Join(raiz, arquivoInfo)
	info, err := os.ReadFile(caminhoInfo)
	if err != nil {
		return err
	}
	novoInfo, err := versao.AtualizarInfoJSON(info, v)
	if err != nil {
		return err
	}
	caminhoPlist := filepath.Join(raiz, arquivoPlist)
	plist, err := os.ReadFile(caminhoPlist)
	if err != nil {
		return err
	}
	novoPlist, err := versao.AtualizarInfoPlist(string(plist), v)
	if err != nil {
		return err
	}
	if err := os.WriteFile(caminhoConfig, []byte(novoConfig), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(caminhoPlist, []byte(novoPlist), 0o644); err != nil {
		return err
	}
	return os.WriteFile(caminhoInfo, novoInfo, 0o644)
}

func lerVersao(raiz string) (versao.Versao, error) {
	conteudo, err := os.ReadFile(filepath.Join(raiz, arquivoVersao))
	if err != nil {
		return versao.Versao{}, err
	}
	return versao.Parse(string(conteudo))
}

func gravarVersao(raiz string, v versao.Versao) error {
	return os.WriteFile(filepath.Join(raiz, arquivoVersao), []byte(v.String()+"\n"), 0o644)
}
