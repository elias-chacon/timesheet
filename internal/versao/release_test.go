package versao

import (
	"errors"
	"strings"
	"testing"
)

const plist = `<plist version="1.0">
    <dict>
        <key>CFBundleVersion</key>
            <string>1.0.0</string>
        <key>CFBundleShortVersionString</key>
            <string>1.0.0</string>
    </dict>
</plist>`

func TestAtualizarInfoPlist(t *testing.T) {
	saida, err := AtualizarInfoPlist(plist, v137)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(saida, "<string>1.3.7</string>") != 2 || strings.Contains(saida, "1.0.0") {
		t.Fatalf("saída:\n%s", saida)
	}
}

func TestAtualizarInfoPlistSemCampo(t *testing.T) {
	casos := []string{
		"<dict></dict>",
		"<key>CFBundleVersion</key>",
		"<key>CFBundleVersion</key>\n<integer>1</integer>",
	}
	for _, c := range casos {
		if _, err := AtualizarInfoPlist(c, v137); !errors.Is(err, ErrSemCampoVersao) {
			t.Errorf("%q: esperado ErrSemCampoVersao, veio %v", c, err)
		}
	}
}

const changelogComVersoes = "# Changelog\n\n## 1.3.7\n\n- RN02: horas\n- RN03: ajuste\n\n## 1.0.0\n\n- Esqueleto.\n"

func TestNotasDaVersao(t *testing.T) {
	notas, err := NotasDaVersao(changelogComVersoes, v137)
	if err != nil {
		t.Fatal(err)
	}
	if notas != "- RN02: horas\n- RN03: ajuste" {
		t.Fatalf("notas = %q", notas)
	}
	ultima, err := NotasDaVersao(changelogComVersoes, Versao{})
	if err != nil || ultima != "- Esqueleto." {
		t.Fatalf("última seção = %q, %v", ultima, err)
	}
}

func TestNotasDaVersaoAusenteOuVazia(t *testing.T) {
	if _, err := NotasDaVersao(changelogComVersoes, Versao{Minor: 9}); !errors.Is(err, ErrSemNotas) {
		t.Fatalf("ausente: %v", err)
	}
	if _, err := NotasDaVersao("## 1.3.7\n\n## 1.0.0\n", v137); !errors.Is(err, ErrSemNotas) {
		t.Fatalf("vazia: %v", err)
	}
}

func TestPublicarVersaoRenomeiaNaoPublicado(t *testing.T) {
	entrada := "# Changelog\n\n## Não publicado\n\n- RN02: horas\n\n## 1.0.0\n"

	saida := PublicarVersao(entrada, v137)

	if saida != "# Changelog\n\n## 1.3.7\n\n- RN02: horas\n\n## 1.0.0\n" {
		t.Fatalf("saída:\n%s", saida)
	}
}

func TestPublicarVersaoSemNaoPublicadoCriaNotaPadrao(t *testing.T) {
	saida := PublicarVersao("# Changelog\n\n## 1.0.0\n\n- Esqueleto.\n", v137)
	if !strings.Contains(saida, "## 1.3.7\n\n"+semRegrasNovas+"\n\n## 1.0.0") {
		t.Fatalf("saída:\n%s", saida)
	}
	vazio := PublicarVersao("# Changelog\n", v137)
	if vazio != "# Changelog\n\n## 1.3.7\n\n"+semRegrasNovas+"\n" {
		t.Fatalf("sem versões: %q", vazio)
	}
}

func TestPublicarVersaoJaPresenteNaoMuda(t *testing.T) {
	if saida := PublicarVersao(changelogComVersoes, v137); saida != changelogComVersoes {
		t.Fatalf("alterou:\n%s", saida)
	}
}
