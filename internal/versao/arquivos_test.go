package versao

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var v137 = Versao{Minor: 3, Build: 7}

func TestAtualizarConfigYAMLTrocaSoAVersaoDoInfo(t *testing.T) {
	entrada := "version: '3'\n\ninfo:\n  productName: \"Timesheet\"\n  version: \"1.0.0\" # comentário\n\nios:\n  version: \"9.9.9\"\n"

	saida, err := AtualizarConfigYAML(entrada, v137)
	if err != nil {
		t.Fatal(err)
	}

	esperado := "version: '3'\n\ninfo:\n  productName: \"Timesheet\"\n  version: \"1.3.7\" # comentário\n\nios:\n  version: \"9.9.9\"\n"
	if saida != esperado {
		t.Fatalf("saída:\n%s", saida)
	}
}

func TestAtualizarConfigYAMLSemCampo(t *testing.T) {
	_, err := AtualizarConfigYAML("info:\n  productName: \"x\"\nios:\n  version: \"1.0.0\"\n", v137)
	if !errors.Is(err, ErrSemCampoVersao) {
		t.Fatalf("esperado ErrSemCampoVersao, veio %v", err)
	}
	_, err = AtualizarConfigYAML("info:\n  version: \"1.0.0\n", v137)
	if !errors.Is(err, ErrSemCampoVersao) {
		t.Fatalf("aspas abertas: esperado ErrSemCampoVersao, veio %v", err)
	}
}

func TestAtualizarInfoJSON(t *testing.T) {
	entrada := []byte(`{"fixed":{"file_version":"1.0.0","product_version":"1.0.0"},"info":{"0409":{"FileVersion":"1.0.0","ProductVersion":"1.0.0","ProductName":"Timesheet"}}}`)

	saida, err := AtualizarInfoJSON(entrada, v137)
	if err != nil {
		t.Fatal(err)
	}

	var info struct {
		Fixed map[string]string            `json:"fixed"`
		Info  map[string]map[string]string `json:"info"`
	}
	if err := json.Unmarshal(saida, &info); err != nil {
		t.Fatal(err)
	}
	if info.Fixed["file_version"] != "1.3.7" || info.Fixed["product_version"] != "1.3.7" {
		t.Fatalf("fixed = %v", info.Fixed)
	}
	pt := info.Info["0409"]
	if pt["FileVersion"] != "1.3.7" || pt["ProductVersion"] != "1.3.7" || pt["ProductName"] != "Timesheet" {
		t.Fatalf("info = %v", pt)
	}
}

func TestAtualizarInfoJSONInvalido(t *testing.T) {
	if _, err := AtualizarInfoJSON([]byte("{"), v137); err == nil {
		t.Fatal("JSON inválido deveria falhar")
	}
	if _, err := AtualizarInfoJSON([]byte(`{"info":{}}`), v137); !errors.Is(err, ErrSemCampoVersao) {
		t.Fatalf("sem fixed: esperado ErrSemCampoVersao, veio %v", err)
	}
}

func TestRegistrarRegraCriaSecaoAntesDaUltimaVersao(t *testing.T) {
	entrada := "# Changelog\n\nTexto.\n\n## 1.0.0\n\n- Esqueleto.\n"

	saida, err := RegistrarRegra(entrada, "RN02", "horas da linha")
	if err != nil {
		t.Fatal(err)
	}

	esperado := "# Changelog\n\nTexto.\n\n## Não publicado\n\n- RN02: horas da linha\n\n## 1.0.0\n\n- Esqueleto.\n"
	if saida != esperado {
		t.Fatalf("saída:\n%s", saida)
	}
}

func TestRegistrarRegraAcrescentaNaSecaoExistente(t *testing.T) {
	entrada := "# Changelog\n\n## Não publicado\n\n- RN01: período\n\n## 1.0.0\n"

	saida, err := RegistrarRegra(entrada, "RN02", "")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(saida, "- RN01: período\n- RN02\n\n## 1.0.0") {
		t.Fatalf("saída:\n%s", saida)
	}
}

func TestRegistrarRegraSemVersoesPublicadas(t *testing.T) {
	saida, err := RegistrarRegra("# Changelog\n", "RN1", "x")
	if err != nil {
		t.Fatal(err)
	}
	if saida != "# Changelog\n\n## Não publicado\n\n- RN1: x\n" {
		t.Fatalf("saída:\n%q", saida)
	}
}

func TestRegistrarRegraRecusaCodigoInvalido(t *testing.T) {
	for _, regra := range []string{"", "RN", "rn02", "RF02", "RN0a", "RN 2"} {
		if _, err := RegistrarRegra("# Changelog\n", regra, "x"); !errors.Is(err, ErrRegra) {
			t.Errorf("RegistrarRegra(%q) = %v, esperado ErrRegra", regra, err)
		}
	}
}
