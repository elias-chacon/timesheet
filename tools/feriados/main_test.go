package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func ibgeFalso(t *testing.T, municipios int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/estados":
			var b strings.Builder
			b.WriteString("[")
			for i := range 27 {
				if i > 0 {
					b.WriteString(",")
				}
				b.WriteString(`{"sigla":"` + string(rune('A'+i/26)) + string(rune('A'+i%26)) + `","nome":"Estado ` + string(rune('A'+i)) + `"}`)
			}
			b.WriteString("]")
			_, _ = w.Write([]byte(b.String()))
		case "/municipios":
			var b strings.Builder
			b.WriteString(`[{"municipio-id":1,"municipio-nome":"São João d'Aliança","UF-sigla":"AA"}`)
			for i := 2; i <= municipios; i++ {
				b.WriteString(`,{"municipio-id":` + strconv.Itoa(i) + `,"municipio-nome":"Cidade","UF-sigla":"AB"}`)
			}
			b.WriteString("]")
			_, _ = w.Write([]byte(b.String()))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return s
}

func TestGeraUmaVezEAtualizaSoPorPedido(t *testing.T) {
	ibge := ibgeFalso(t, 5100)
	dir := t.TempDir()
	ctx := context.Background()
	agora := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	var saida bytes.Buffer
	if err := executar(ctx, dir, ibge.URL, false, agora, &saida); err != nil {
		t.Fatal(err)
	}
	conteudo, err := os.ReadFile(filepath.Join(dir, arquivoBase))
	if err != nil {
		t.Fatal(err)
	}
	texto := string(conteudo)
	if !strings.Contains(texto, "INSERT OR IGNORE INTO estado") || !strings.Contains(texto, "(1, 'São João d''Aliança', 'sao joao d''alianca', 'AA')") {
		t.Fatalf("script:\n%.400s", texto)
	}
	if strings.Count(texto, "INSERT OR IGNORE INTO municipio") != 11 { // blocos de 500
		t.Errorf("blocos = %d", strings.Count(texto, "INSERT OR IGNORE INTO municipio"))
	}
	// Existindo, não consulta (servidor fechado prova).
	ibge.Close()
	saida.Reset()
	if err := executar(ctx, dir, ibge.URL, false, agora, &saida); err != nil || !strings.Contains(saida.String(), "já existe") {
		t.Fatalf("segunda vez = %v, %s", err, saida.String())
	}
	// Pedido explícito com o IBGE fora: avisa, não grava, não falha o build.
	if err := executar(ctx, dir, ibge.URL, true, agora, &saida); err == nil {
		t.Fatal("IBGE fora não avisou")
	}
	ibge2 := ibgeFalso(t, 5100)
	if err := executar(ctx, dir, ibge2.URL, true, agora, &saida); err != nil {
		t.Fatal(err)
	}
	nova, err := os.ReadFile(filepath.Join(dir, "municipios-20261216.sql"))
	if err != nil || !strings.Contains(string(nova), "INSERT OR REPLACE INTO municipio") {
		t.Fatalf("atualização = %v", err)
	}
}

func TestRespostaIncompletaNaoGera(t *testing.T) {
	ibge := ibgeFalso(t, 10)
	dir := t.TempDir()
	if err := executar(context.Background(), dir, ibge.URL, false, time.Now(), &bytes.Buffer{}); err == nil ||
		!strings.Contains(err.Error(), "incompleta") {
		t.Fatalf("incompleta = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, arquivoBase)); !os.IsNotExist(err) {
		t.Fatal("gravou resposta incompleta")
	}
}
