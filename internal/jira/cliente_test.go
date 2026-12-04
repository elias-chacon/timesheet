package jira

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

func servidor(t *testing.T, h http.HandlerFunc) (*Cliente, Credencial) {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	c := s.Client()
	c.Timeout = time.Second
	return NovoCom(c), Credencial{URL: s.URL, Email: "a@b.com", Token: "segredo"}
}

func issue(chave, categoria, atualizado string) string {
	return fmt.Sprintf(`{"key":%q,"fields":{"summary":"Resumo %s","updated":%q,
		"status":{"name":"S","statusCategory":{"key":%q}},"issuetype":{"name":"Tarefa"}}}`, chave, chave, atualizado, categoria)
}

func TestConta(t *testing.T) {
	c, cred := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		u, s, ok := r.BasicAuth()
		if r.Method != http.MethodGet || r.URL.Path != "/rest/api/3/myself" || !ok || u != "a@b.com" || s != "segredo" {
			http.Error(w, "x", http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"displayName":"Fulano de Tal"}`)
	})
	nome, err := c.Conta(context.Background(), cred)
	if err != nil || nome != "Fulano de Tal" {
		t.Fatalf("Conta = %q, %v", nome, err)
	}
}

func TestTarefasPaginaEOrdena(t *testing.T) {
	var pedidos []string
	c, cred := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		pedidos = append(pedidos, q.Get("nextPageToken")+"|"+q.Get("maxResults"))
		if q.Get("jql") != "project = ABC" || q.Get("fields") != "summary,status,issuetype,updated" {
			http.Error(w, "jql", http.StatusBadRequest)
			return
		}
		if q.Get("nextPageToken") == "" {
			fmt.Fprintf(w, `{"issues":[%s,%s],"nextPageToken":"p2","isLast":false}`,
				issue("ABC-1", "done", "2026-11-30T10:00:00.000-0300"),
				issue("ABC-2", "new", "2026-11-20T10:00:00.000-0300"))
			return
		}
		fmt.Fprintf(w, `{"issues":[%s,%s],"isLast":true}`,
			issue("ABC-3", "indeterminate", "2026-11-10T10:00:00.000-0300"),
			issue("ABC-4", "undefined", "sem data"))
	})
	tarefas, err := c.Tarefas(context.Background(), cred, "project = ABC")
	if err != nil {
		t.Fatal(err)
	}
	var chaves []string
	for _, x := range tarefas {
		chaves = append(chaves, x.Chave)
	}
	if strings.Join(chaves, ",") != "ABC-3,ABC-2,ABC-4,ABC-1" {
		t.Errorf("ordem = %v", chaves)
	}
	if tarefas[0].Resumo != "Resumo ABC-3" || tarefas[0].Tipo != "Tarefa" || tarefas[0].AtualizadoEm.Hour() != 13 {
		t.Errorf("tarefa = %+v", tarefas[0])
	}
	if strings.Join(pedidos, " ") != "|50 p2|48" {
		t.Errorf("páginas = %v", pedidos)
	}
}

func TestTarefasLimite(t *testing.T) {
	c, cred := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		var itens []string
		for i := range 60 {
			itens = append(itens, issue(fmt.Sprintf("ABC-%d", i), "new", "2026-11-20T10:00:00.000-0300"))
		}
		fmt.Fprintf(w, `{"issues":[%s],"nextPageToken":"mais"}`, strings.Join(itens, ","))
	})
	tarefas, err := c.Tarefas(context.Background(), cred, domain.JQLPadrao)
	if err != nil || len(tarefas) != domain.MaxTarefasJira {
		t.Fatalf("Tarefas = %d, %v", len(tarefas), err)
	}
}

func TestErros(t *testing.T) {
	casos := []struct {
		status int
		corpo  string
		erro   error
	}{
		{http.StatusUnauthorized, "", domain.ErrJiraTokenInvalido},
		{http.StatusForbidden, "", domain.ErrJiraSemAcesso},
		{http.StatusNotFound, "", domain.ErrJiraSemAcesso},
		{http.StatusInternalServerError, "", domain.ErrJiraSemResposta},
		{http.StatusOK, "não é json", domain.ErrJiraSemResposta},
	}
	for _, caso := range casos {
		c, cred := servidor(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(caso.status)
			fmt.Fprint(w, caso.corpo)
		})
		if _, err := c.Conta(context.Background(), cred); !errors.Is(err, caso.erro) {
			t.Errorf("HTTP %d = %v, quero %v", caso.status, err, caso.erro)
		}
		if _, err := c.Tarefas(context.Background(), cred, "x"); !errors.Is(err, caso.erro) {
			t.Errorf("Tarefas HTTP %d = %v", caso.status, err)
		}
	}
}

func TestSemRespostaEHTTP(t *testing.T) {
	c, cred := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(1500 * time.Millisecond)
	})
	_, err := c.Conta(context.Background(), cred)
	if !errors.Is(err, domain.ErrJiraSemResposta) || !strings.Contains(err.Error(), "tempo limite") {
		t.Errorf("tempo limite = %v", err)
	}
	if strings.Contains(err.Error(), "segredo") {
		t.Error("token no erro")
	}
	// Certificado não confiável: o cliente padrão recusa (TLS validado, RN20).
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer s.Close()
	if _, err := Novo().Conta(context.Background(), Credencial{URL: s.URL}); !errors.Is(err, domain.ErrJiraSemResposta) {
		t.Errorf("TLS não confiável = %v", err)
	}
	if _, err := Novo().Conta(context.Background(), Credencial{URL: "http://x.test"}); !errors.Is(err, domain.ErrURLJiraHTTP) {
		t.Errorf("http = %v", err)
	}
	if _, err := Novo().Conta(context.Background(), Credencial{URL: "https://x.test\x7f"}); err == nil {
		t.Error("URL inválida")
	}
	if motivoDeRede(errors.New("x")) != "x" {
		t.Error("motivoDeRede")
	}
}
