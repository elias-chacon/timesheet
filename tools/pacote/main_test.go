package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// origem monta Timesheet.app/Contents/{MacOS/timesheet, Info.plist} e LEIA-ME.txt.
func origem(t *testing.T) (app, leiame string) {
	t.Helper()
	raiz := t.TempDir()
	app = filepath.Join(raiz, "Timesheet.app")
	arquivos := map[string]string{
		"Timesheet.app/Contents/MacOS/timesheet": "binario",
		"Timesheet.app/Contents/Info.plist":      "<plist/>",
		"LEIA-ME.txt":                            "leia",
	}
	for nome, conteudo := range arquivos {
		caminho := filepath.Join(raiz, filepath.FromSlash(nome))
		if err := os.MkdirAll(filepath.Dir(caminho), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(caminho, []byte(conteudo), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return app, filepath.Join(raiz, "LEIA-ME.txt")
}

func conferirSha256(t *testing.T, saida string) {
	t.Helper()
	dados, err := os.ReadFile(saida)
	if err != nil {
		t.Fatal(err)
	}
	soma := sha256.Sum256(dados)
	esperado := hex.EncodeToString(soma[:]) + "  " + filepath.Base(saida) + "\n"
	linha, err := os.ReadFile(saida + ".sha256")
	if err != nil || string(linha) != esperado {
		t.Fatalf("sha256 = %q, esperado %q (%v)", linha, esperado, err)
	}
}

func TestZipComPastaExecutavelESha256(t *testing.T) {
	app, leiame := origem(t)
	saida := filepath.Join(t.TempDir(), "dist", "t.zip")

	if err := executar([]string{"zip", "-exec", "timesheet", saida, app, leiame}); err != nil {
		t.Fatal(err)
	}

	r, err := zip.OpenReader(saida)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	modos := map[string]fs.FileMode{}
	for _, f := range r.File {
		modos[f.Name] = f.Mode()
	}
	if m := modos["Timesheet.app/Contents/MacOS/timesheet"]; m.Perm() != 0o755 {
		t.Fatalf("binário com modo %v; arquivos: %v", m, modos)
	}
	if m := modos["Timesheet.app/Contents/Info.plist"]; m.Perm() != 0o644 {
		t.Fatalf("Info.plist com modo %v", m)
	}
	if m, ok := modos["Timesheet.app/"]; !ok || !m.IsDir() {
		t.Fatalf("pasta ausente ou sem modo de pasta: %v", modos)
	}
	if _, ok := modos["LEIA-ME.txt"]; !ok {
		t.Fatal("LEIA-ME.txt ausente")
	}
	conferirSha256(t, saida)
}

func TestTarGzComExecutavel(t *testing.T) {
	app, leiame := origem(t)
	saida := filepath.Join(t.TempDir(), "t.tar.gz")

	if err := executar([]string{"targz", "-exec", "timesheet", saida, app, leiame}); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open(saida)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	encontrados := map[string]int64{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		encontrados[h.Name] = h.Mode
		if h.Name == "LEIA-ME.txt" {
			conteudo, _ := io.ReadAll(tr)
			if string(conteudo) != "leia" {
				t.Fatalf("conteúdo = %q", conteudo)
			}
		}
	}
	if encontrados["Timesheet.app/Contents/MacOS/timesheet"] != 0o755 || encontrados["Timesheet.app/"] != 0o755 {
		t.Fatalf("modos: %v", encontrados)
	}
	conferirSha256(t, saida)
}

func TestPacoteReproduzivel(t *testing.T) {
	app, leiame := origem(t)
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a.zip"), filepath.Join(dir, "b.zip")
	for _, saida := range []string{a, b} {
		if err := executar([]string{"zip", saida, app, leiame}); err != nil {
			t.Fatal(err)
		}
	}
	ha, _ := os.ReadFile(a + ".sha256")
	hb, _ := os.ReadFile(b + ".sha256")
	if strings.Fields(string(ha))[0] != strings.Fields(string(hb))[0] {
		t.Fatal("mesmo conteúdo gerou hashes diferentes")
	}
}

func TestErros(t *testing.T) {
	app, _ := origem(t)
	saida := filepath.Join(t.TempDir(), "x.zip")
	casos := [][]string{{}, {"zip"}, {"zip", saida}, {"zip", "-x", saida, app}}
	for _, args := range casos {
		if err := executar(args); !errors.Is(err, errUso) {
			t.Errorf("%v: esperado errUso, veio %v", args, err)
		}
	}
	if err := executar([]string{"rar", saida, app}); !errors.Is(err, errUso) {
		t.Errorf("formato desconhecido: %v", err)
	}
	if err := executar([]string{"zip", saida, filepath.Join(app, "nao-existe")}); err == nil {
		t.Error("origem inexistente deveria falhar")
	}
}

func TestOrigemComDestinoESha256Avulso(t *testing.T) {
	app, leiame := origem(t)
	binario := filepath.Join(app, "Contents", "MacOS", "timesheet")
	saida := filepath.Join(t.TempDir(), "linux.tar.gz")

	err := executar([]string{"targz", "-exec", "timesheet", saida, binario + "=timesheet", leiame + "=docs/LEIA-ME.txt"})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(saida)
	defer f.Close()
	gz, _ := gzip.NewReader(f)
	tr := tar.NewReader(gz)
	modos := map[string]int64{}
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		modos[h.Name] = h.Mode
	}
	if modos["timesheet"] != 0o755 || modos["docs/LEIA-ME.txt"] != 0o644 || len(modos) != 2 {
		t.Fatalf("modos = %v", modos)
	}

	if err := executar([]string{"sha256", leiame}); err != nil {
		t.Fatal(err)
	}
	conferirSha256(t, leiame)
	if err := executar([]string{"sha256"}); !errors.Is(err, errUso) {
		t.Fatalf("sha256 sem arquivo: %v", err)
	}
	if err := executar([]string{"zip", saida, "nao-existe=x"}); err == nil {
		t.Fatal("origem com destino inexistente deveria falhar")
	}
}

// O .desktop entra no .deb, no .rpm e no .tar.gz. Linha só com espaço e CRLF
// são erro para o desktop-file-validate (achados na validação no Linux, 2026-12-11).
func TestArquivoDesktop(t *testing.T) {
	conteudo, err := os.ReadFile(filepath.Join("..", "..", "build", "linux", "desktop"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(conteudo), "\r") {
		t.Fatal("CRLF: o desktop-file-validate só aceita LF (.gitattributes fixa eol=lf)")
	}
	linhas := strings.Split(strings.TrimRight(string(conteudo), "\n"), "\n")
	if linhas[0] != "[Desktop Entry]" {
		t.Errorf("primeira linha = %q", linhas[0])
	}
	chaves := map[string]bool{}
	for i, l := range linhas[1:] {
		chave, _, ok := strings.Cut(l, "=")
		if !ok || l != strings.TrimSpace(l) || chave == "" {
			t.Errorf("linha %d inválida: %q", i+2, l)
			continue
		}
		chaves[chave] = true
	}
	for _, k := range []string{"Type", "Name", "Exec", "Icon"} {
		if !chaves[k] {
			t.Errorf("falta %s", k)
		}
	}
}
