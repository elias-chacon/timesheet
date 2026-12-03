package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// pipelinesJSON é a resposta de /pipelines usada pelo servidor falso.
var pipelinesJSON = `[]`

// servidor falso da API v3: devolve as respostas de jobs em sequência (uma por chamada).
func servidor(t *testing.T, respostas []string, trace string) (*cliente, *atomic.Int32) {
	t.Helper()
	var chamadas atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != "segredo" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case strings.HasSuffix(r.URL.Path, "/trace"):
			fmt.Fprint(w, trace)
		case strings.HasSuffix(r.URL.Path, "/pipelines"):
			fmt.Fprint(w, pipelinesJSON)
		case strings.Contains(r.URL.EscapedPath(), "/projects/grupo%2Ftimesheet/repository/commits/abc123/builds"):
			i := int(chamadas.Add(1)) - 1
			if i >= len(respostas) {
				i = len(respostas) - 1
			}
			fmt.Fprint(w, respostas[i])
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return &cliente{base: srv.URL + "/api/v3/projects/grupo%2Ftimesheet", token: "segredo", http: srv.Client(), intervalo: time.Millisecond}, &chamadas
}

func TestEsperaTerminarERelataSucesso(t *testing.T) {
	c, chamadas := servidor(t, []string{
		`[]`,
		`[{"id":1,"name":"bindings","stage":"preparar","status":"running"}]`,
		`[{"id":3,"name":"go","stage":"testar","status":"success"},{"id":1,"name":"bindings","stage":"preparar","status":"success"},
		  {"id":4,"name":"appimage","stage":"compilar","status":"failed","allow_failure":true}]`,
	}, "")
	var saida bytes.Buffer

	if err := acompanhar(context.Background(), c, "abc123", 5, &saida); err != nil {
		t.Fatalf("erro: %v\n%s", err, saida.String())
	}
	if chamadas.Load() != 3 {
		t.Fatalf("esperava 3 consultas, fez %d", chamadas.Load())
	}
	texto := saida.String()
	for _, trecho := range []string{"Pipeline do commit abc123", "go", "ok", "failed (opcional)"} {
		if !strings.Contains(texto, trecho) {
			t.Fatalf("faltou %q em:\n%s", trecho, texto)
		}
	}
	if strings.Contains(texto, "fim do log de appimage") == false {
		t.Fatalf("job opcional com falha também mostra o log:\n%s", texto)
	}
}

func TestFalhaMostraFimDoLogSemCores(t *testing.T) {
	trace := "linha 1\r\nlinha 2\n\x1b[31;1mERROR: Job failed: exit status 1\x1b[0;m\n"
	c, _ := servidor(t, []string{
		`[{"id":7,"name":"go","stage":"testar","status":"failed"},{"id":9,"name":"go","stage":"testar","status":"failed"},
		  {"id":8,"name":"angular","stage":"testar","status":"skipped"}]`,
	}, trace)
	var saida bytes.Buffer

	err := acompanhar(context.Background(), c, "abc123", 2, &saida)

	if !errors.Is(err, errFalhou) {
		t.Fatalf("esperava errFalhou, veio %v", err)
	}
	texto := saida.String()
	if !strings.Contains(texto, "fim do log de go (job 9)") || !strings.Contains(texto, "linha 2\nERROR: Job failed: exit status 1") {
		t.Fatalf("saída:\n%s", texto)
	}
	if strings.Contains(texto, "linha 1") || strings.Contains(texto, "\x1b") || strings.Count(texto, "testar     go") != 1 {
		t.Fatalf("só a retentativa mais recente, sem cores e só 2 linhas:\n%s", texto)
	}
}

func TestTempoEsgotado(t *testing.T) {
	c, _ := servidor(t, []string{`[{"id":1,"name":"go","stage":"testar","status":"pending"}]`}, "")
	ctx, cancelar := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelar()

	err := acompanhar(ctx, c, "abc123", 5, &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "tempo esgotado") || !strings.Contains(err.Error(), "1 jobs") {
		t.Fatalf("erro = %v", err)
	}
}

func TestErrosDaAPI(t *testing.T) {
	c, _ := servidor(t, []string{`não é json`}, "")
	if err := acompanhar(context.Background(), c, "abc123", 5, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "resposta inesperada") {
		t.Fatalf("JSON inválido: %v", err)
	}
	c.token = "errado"
	if err := acompanhar(context.Background(), c, "abc123", 5, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("token errado: %v", err)
	}
	if err := acompanhar(context.Background(), c, "outro", 5, &bytes.Buffer{}); err == nil {
		t.Fatal("commit desconhecido deveria falhar")
	}
}

func TestAuxiliares(t *testing.T) {
	if curto("0123456789") != "01234567" || curto("abc") != "abc" {
		t.Fatal("curto")
	}
	if got := ultimasLinhas("a\nb\nc\n", 5); got != "a\nb\nc" {
		t.Fatalf("ultimasLinhas = %q", got)
	}
	if got := semCores("\x1b[0K\x1b[32;1mok\x1b[0;m fim\x1b["); got != "ok fim" {
		t.Fatalf("semCores = %q", got)
	}
}

func TestStatusDoPipelineDecide(t *testing.T) {
	jobs := []string{`[{"id":1,"name":"go","stage":"testar","status":"success"},{"id":2,"name":"appimage","stage":"compilar","status":"failed"}]`}
	defer func() { pipelinesJSON = `[]` }()

	pipelinesJSON = `[{"id":10,"sha":"abc123","ref":"master","status":"success"},{"id":9,"sha":"outro","ref":"master","status":"failed"}]`
	c, _ := servidor(t, jobs, "log")
	var saida bytes.Buffer
	if err := acompanhar(context.Background(), c, "abc123", 5, &saida); err != nil {
		t.Fatalf("job opcional com falha e pipeline success deveria passar: %v\n%s", err, saida.String())
	}
	if !strings.Contains(saida.String(), "#10 master: success") || strings.Contains(saida.String(), "#9") {
		t.Fatalf("saída:\n%s", saida.String())
	}

	pipelinesJSON = `[{"id":11,"sha":"abc123","ref":"1.0.1","status":"failed"},{"id":10,"sha":"abc123","ref":"master","status":"success"}]`
	if err := acompanhar(context.Background(), c, "abc123", 5, &bytes.Buffer{}); !errors.Is(err, errFalhou) {
		t.Fatalf("um pipeline do commit com falha deveria falhar: %v", err)
	}

	pipelinesJSON = `{`
	if err := acompanhar(context.Background(), c, "abc123", 5, &bytes.Buffer{}); err == nil {
		t.Fatal("JSON inválido em /pipelines deveria falhar")
	}
}

func TestDoRemote(t *testing.T) {
	casos := []struct{ remote, servidor, projeto string }{
		{"https://git.exemplo.com/grupo/timesheet.git", "https://git.exemplo.com", "grupo/timesheet"},
		{"https://git.exemplo.com:8443/a/b/timesheet", "https://git.exemplo.com:8443", "a/b/timesheet"},
		{"git@git.exemplo.com:grupo/timesheet.git", "https://git.exemplo.com", "grupo/timesheet"},
		{"ssh://git@git.exemplo.com:2222/grupo/timesheet.git", "https://git.exemplo.com", "grupo/timesheet"},
	}
	for _, c := range casos {
		s, p, err := doRemote(c.remote)
		if err != nil || s != c.servidor || p != c.projeto {
			t.Errorf("doRemote(%q) = %q, %q, %v", c.remote, s, p, err)
		}
	}
	for _, ruim := range []string{"", "timesheet", "https://git.exemplo.com/", "C:/repo"} {
		if _, _, err := doRemote(ruim); err == nil {
			t.Errorf("doRemote(%q) deveria falhar", ruim)
		}
	}
}
