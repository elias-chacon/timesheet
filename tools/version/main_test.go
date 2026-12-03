package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const configYAML = "version: '3'\ninfo:\n  productName: \"Timesheet\"\n  version: \"1.0.0\" # comentário\n"
const infoJSON = `{"fixed":{"file_version":"1.0.0","product_version":"1.0.0"},"info":{"0409":{"FileVersion":"1.0.0","ProductVersion":"1.0.0"}}}`
const changelog = "# Changelog\n\n## 1.0.0\n\n- Esqueleto.\n"
const infoPlist = "<key>CFBundleVersion</key>\n<string>1.0.0</string>\n<key>CFBundleShortVersionString</key>\n<string>1.0.0</string>\n"

func projeto(t *testing.T, versaoAtual string) string {
	t.Helper()
	raiz := t.TempDir()
	arquivos := map[string]string{
		arquivoVersao:    versaoAtual + "\n",
		arquivoConfig:    configYAML,
		arquivoInfo:      infoJSON,
		arquivoChangelog: changelog,
		arquivoPlist:     infoPlist,
	}
	for nome, conteudo := range arquivos {
		caminho := filepath.Join(raiz, nome)
		if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(caminho, []byte(conteudo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return raiz
}

func rodar(t *testing.T, raiz string, args ...string) (string, error) {
	t.Helper()
	var saida bytes.Buffer
	err := executar(args, raiz, &saida)
	return strings.TrimSpace(saida.String()), err
}

func ler(t *testing.T, raiz, nome string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(raiz, nome))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestShowENextBuildNaoGravam(t *testing.T) {
	raiz := projeto(t, "1.2.57")

	if out, err := rodar(t, raiz, "show"); err != nil || out != "1.2.57" {
		t.Fatalf("show = %q, %v", out, err)
	}
	if out, err := rodar(t, raiz, "next-build"); err != nil || out != "1.2.58" {
		t.Fatalf("next-build = %q, %v", out, err)
	}
	if got := ler(t, raiz, arquivoVersao); got != "1.2.57\n" {
		t.Fatalf(".version alterado: %q", got)
	}
}

func TestBuildCompletoSincronizaEConfirma(t *testing.T) {
	raiz := projeto(t, "1.0.0")

	if _, err := rodar(t, raiz, "sync", "1.0.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := rodar(t, raiz, "commit-build", "1.0.1"); err != nil {
		t.Fatal(err)
	}

	if got := ler(t, raiz, arquivoVersao); got != "1.0.1\n" {
		t.Fatalf(".version = %q", got)
	}
	if !strings.Contains(ler(t, raiz, arquivoConfig), `version: "1.0.1" # comentário`) {
		t.Fatalf("config.yml:\n%s", ler(t, raiz, arquivoConfig))
	}
	if !strings.Contains(ler(t, raiz, arquivoInfo), `"FileVersion": "1.0.1"`) {
		t.Fatalf("info.json:\n%s", ler(t, raiz, arquivoInfo))
	}
}

func TestCommitBuildMesmaVersaoEDevNaoMudamNada(t *testing.T) {
	raiz := projeto(t, "1.3.58")

	for _, v := range []string{"1.3.58", "dev"} {
		if _, err := rodar(t, raiz, "commit-build", v); err != nil {
			t.Fatalf("commit-build %s: %v", v, err)
		}
	}
	if _, err := rodar(t, raiz, "sync", "dev"); err != nil {
		t.Fatal(err)
	}
	if got := ler(t, raiz, arquivoVersao); got != "1.3.58\n" {
		t.Fatalf(".version = %q", got)
	}
	if ler(t, raiz, arquivoConfig) != configYAML {
		t.Fatal("sync dev alterou config.yml")
	}
}

func TestCommitBuildRecusaSaltoERetrocesso(t *testing.T) {
	raiz := projeto(t, "1.3.58")

	for _, v := range []string{"1.3.60", "1.3.57", "1.4.59"} {
		if _, err := rodar(t, raiz, "commit-build", v); err == nil {
			t.Errorf("commit-build %s deveria falhar", v)
		}
	}
	if _, err := rodar(t, raiz, "commit-build", "2.0.0"); err == nil {
		t.Error("MAJOR 2 deveria falhar")
	}
}

func TestBumpMinorRegistraRegraEMantemBuild(t *testing.T) {
	raiz := projeto(t, "1.2.57")

	out, err := rodar(t, raiz, "bump-minor", "RN02", "horas", "da", "linha")
	if err != nil {
		t.Fatal(err)
	}

	if out != "1.2.57 → 1.3.57 (RN02)" {
		t.Fatalf("saída = %q", out)
	}
	if got := ler(t, raiz, arquivoVersao); got != "1.3.57\n" {
		t.Fatalf(".version = %q", got)
	}
	if !strings.Contains(ler(t, raiz, arquivoChangelog), "## Não publicado\n\n- RN02: horas da linha\n") {
		t.Fatalf("CHANGELOG:\n%s", ler(t, raiz, arquivoChangelog))
	}
	if !strings.Contains(ler(t, raiz, arquivoConfig), `version: "1.3.57"`) {
		t.Fatal("config.yml não sincronizado")
	}
}

func TestBumpMinorComRegraInvalidaNaoAlteraNada(t *testing.T) {
	raiz := projeto(t, "1.2.57")

	if _, err := rodar(t, raiz, "bump-minor", "RF02"); err == nil {
		t.Fatal("regra inválida deveria falhar")
	}
	if ler(t, raiz, arquivoVersao) != "1.2.57\n" || ler(t, raiz, arquivoChangelog) != changelog {
		t.Fatal("arquivos alterados apesar do erro")
	}
}

func TestUsoInvalido(t *testing.T) {
	raiz := projeto(t, "1.0.0")
	casos := [][]string{{}, {"desconhecido"}, {"sync"}, {"commit-build", "a", "b"}, {"bump-minor"}}
	for _, args := range casos {
		if _, err := rodar(t, raiz, args...); !errors.Is(err, errUso) {
			t.Errorf("%v: esperado errUso, veio %v", args, err)
		}
	}
	if _, err := rodar(t, raiz, "sync", "x.y"); err == nil {
		t.Error("versão inválida deveria falhar")
	}
}

func TestErrosDeArquivo(t *testing.T) {
	vazio := t.TempDir()
	for _, args := range [][]string{{"show"}, {"next-build"}, {"commit-build", "1.0.1"}, {"bump-minor", "RN01"}, {"sync", "1.0.1"}} {
		if _, err := rodar(t, vazio, args...); err == nil {
			t.Errorf("%v sem arquivos deveria falhar", args)
		}
	}
	raiz := projeto(t, "1.0.0")
	if err := os.Remove(filepath.Join(raiz, arquivoChangelog)); err != nil {
		t.Fatal(err)
	}
	if _, err := rodar(t, raiz, "bump-minor", "RN01"); err == nil {
		t.Error("bump-minor sem CHANGELOG deveria falhar")
	}
	if err := os.WriteFile(filepath.Join(raiz, arquivoInfo), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := rodar(t, raiz, "sync", "1.0.1"); err == nil {
		t.Error("info.json inválido deveria falhar")
	}
}

func TestSyncAtualizaInfoPlist(t *testing.T) {
	raiz := projeto(t, "1.0.0")
	if _, err := rodar(t, raiz, "sync", "1.0.1"); err != nil {
		t.Fatal(err)
	}
	if strings.Count(ler(t, raiz, arquivoPlist), "<string>1.0.1</string>") != 2 {
		t.Fatalf("Info.plist:\n%s", ler(t, raiz, arquivoPlist))
	}
}

func TestFluxoDeRelease(t *testing.T) {
	raiz := projeto(t, "1.2.57")
	if _, err := rodar(t, raiz, "bump-minor", "RN02", "horas"); err != nil {
		t.Fatal(err)
	}
	if _, err := rodar(t, raiz, "check-tag", "1.3.57"); err == nil {
		t.Fatal("check-tag antes do release deveria falhar (sem seção da versão)")
	}
	if _, err := rodar(t, raiz, "release", "1.3.57"); err != nil {
		t.Fatal(err)
	}
	if _, err := rodar(t, raiz, "check-tag", "1.3.57"); err != nil {
		t.Fatalf("check-tag: %v", err)
	}
	notas, err := rodar(t, raiz, "release-notes", "1.3.57")
	if err != nil || notas != "- RN02: horas" {
		t.Fatalf("release-notes = %q, %v", notas, err)
	}
}

func TestTagDiferenteDoVersionFalha(t *testing.T) {
	raiz := projeto(t, "1.0.0")
	for _, args := range [][]string{{"check-tag", "1.0.1"}, {"release", "1.0.1"}} {
		if _, err := rodar(t, raiz, args...); err == nil {
			t.Errorf("%v deveria falhar", args)
		}
	}
	if _, err := rodar(t, raiz, "check-tag", "v1.0.0"); err == nil {
		t.Error("tag com prefixo v deveria falhar")
	}
}

func TestReleasePayload(t *testing.T) {
	raiz := projeto(t, "1.0.0")
	url := "https://git/grupo/timesheet/builds/artifacts/1.0.0/download?job=pacotes-release"
	out, err := rodar(t, raiz, "release-payload", "1.0.0", url, "dist/a.zip", "dist/b.deb")
	if err != nil {
		t.Fatal(err)
	}
	var p payloadRelease
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, out)
	}
	esperado := "- Esqueleto.\n\n### Pacotes\n\n- `a.zip`\n- `b.deb`\n\n[Baixar todos os pacotes](" + url + ")"
	if p.Descricao != esperado {
		t.Fatalf("descrição =\n%s", p.Descricao)
	}
	if _, err := rodar(t, raiz, "release-payload", "1.0.0", "url"); !errors.Is(err, errUso) {
		t.Fatalf("sem arquivos: %v", err)
	}
	if _, err := rodar(t, raiz, "release-payload", "1.9.9", "url", "a"); err == nil {
		t.Fatal("versão sem notas deveria falhar")
	}
}

func TestTagMessage(t *testing.T) {
	raiz := projeto(t, "1.0.0")
	out, err := rodar(t, raiz, "tag-message", "1.0.0")
	if err != nil || out != "Timesheet 1.0.0\n\n- Esqueleto." {
		t.Fatalf("tag-message = %q, %v", out, err)
	}
	if _, err := rodar(t, raiz, "tag-message", "1.9.9"); err == nil {
		t.Fatal("versão sem notas deveria falhar")
	}
}
