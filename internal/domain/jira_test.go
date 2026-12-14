package domain

import (
	"errors"
	"testing"
	"time"
)

func TestNormalizarURLJira(t *testing.T) {
	casos := []struct {
		entrada, saida string
		erro           error
	}{
		{"", "", nil},
		{"empresa.atlassian.net/jira/your-work", "https://empresa.atlassian.net", nil},
		{" https://Empresa.atlassian.net/ ", "https://empresa.atlassian.net", nil},
		{"https://empresa.atlassian.net/browse/ABC-1?x=1#y", "https://empresa.atlassian.net", nil},
		{"https://jira.exemplo.test:8443/", "https://jira.exemplo.test:8443", nil},
		{"http://empresa.atlassian.net", "", ErrURLJiraHTTP},
		{"https://", "", ErrURLJira},
		{"https://usuario@empresa.atlassian.net", "https://empresa.atlassian.net", nil},
		{"https://emp resa.net", "", ErrURLJira},
		{"://x", "", ErrURLJira},
	}
	for _, c := range casos {
		got, err := NormalizarURLJira(c.entrada)
		if got != c.saida || !errors.Is(err, c.erro) {
			t.Errorf("NormalizarURLJira(%q) = %q, %v; quero %q, %v", c.entrada, got, err, c.saida, c.erro)
		}
	}
}

func TestPrepararJira(t *testing.T) {
	p, err := PrepararJira(ConfigJira{URL: "empresa.atlassian.net/x", Email: " a@b.com "}, false)
	if err != nil || p.URL != "https://empresa.atlassian.net" || p.Email != "a@b.com" || p.JQL != JQLPadrao {
		t.Fatalf("PrepararJira = %+v, %v", p, err)
	}
	if _, err := PrepararJira(ConfigJira{Ativo: true, URL: "https://x.net", Email: "a@b.com"}, false); !errors.Is(err, ErrJiraIncompleto) {
		t.Errorf("ligado sem token = %v", err)
	}
	if _, err := PrepararJira(ConfigJira{Ativo: true, Email: "a@b.com"}, true); !errors.Is(err, ErrJiraIncompleto) {
		t.Errorf("ligado sem URL = %v", err)
	}
	if p, err := PrepararJira(ConfigJira{Ativo: true, URL: "x.net", Email: "a@b.com", JQL: " project = ABC "}, true); err != nil || p.JQL != "project = ABC" {
		t.Errorf("ligado completo = %+v, %v", p, err)
	}
	for _, ruim := range []string{"a", "Fulano <a@b.com>", "a@"} {
		if _, err := PrepararJira(ConfigJira{Email: ruim}, true); !errors.Is(err, ErrEmailJira) {
			t.Errorf("e-mail %q = %v", ruim, err)
		}
	}
	if _, err := PrepararJira(ConfigJira{URL: "http://x.net"}, true); !errors.Is(err, ErrURLJiraHTTP) {
		t.Errorf("http = %v", err)
	}
	if !JiraLigado(ConfigJira{Ativo: true, URL: "https://x.net", Email: "a@b.com"}, true) ||
		JiraLigado(ConfigJira{URL: "https://x.net", Email: "a@b.com"}, true) {
		t.Error("JiraLigado")
	}
}

func TestOrdenarTarefas(t *testing.T) {
	d := func(dia int) time.Time { return time.Date(2026, 11, dia, 10, 0, 0, 0, time.UTC) }
	tarefas := []TarefaJira{
		{Chave: "C-1", Categoria: CategoriaConcluida, AtualizadoEm: d(30)},
		{Chave: "F-1", Categoria: CategoriaAFazer, AtualizadoEm: d(10)},
		{Chave: "A-1", Categoria: CategoriaEmAndamento, AtualizadoEm: d(5)},
		{Chave: "F-2", Categoria: CategoriaAFazer, AtualizadoEm: d(20)},
		{Chave: "A-2", Categoria: CategoriaEmAndamento, AtualizadoEm: d(25)},
	}
	OrdenarTarefas(tarefas)
	var chaves []string
	for _, t := range tarefas {
		chaves = append(chaves, t.Chave)
	}
	want := []string{"A-2", "A-1", "F-2", "F-1", "C-1"}
	for i := range want {
		if chaves[i] != want[i] {
			t.Fatalf("ordem = %v, quero %v", chaves, want)
		}
	}
	if CategoriaConhecida("undefined") != CategoriaAFazer || CategoriaConhecida(CategoriaConcluida) != CategoriaConcluida {
		t.Error("CategoriaConhecida")
	}
}

func TestProjetoSugerido(t *testing.T) {
	projetos := []string{"ABC", "XYZ", "XYZ/ABC", "Portal"}
	casos := []struct{ resumo, ultimo, quero string }{
		{"[SR-663823- ABC] Melhoria - desativação", "", "ABC"},
		{"[PROJ-309][SR-593447][XYZ]: ajuste", "", "XYZ"},
		{"SR-621489 - XYZ (JAVA) - correção", "", "XYZ"},
		{"Migração XYZ/ABC para nuvem", "", "XYZ/ABC"},
		{"ABCD não é ABC... ou é", "", "ABC"},
		{"ABCD e XYZW", "Portal", "Portal"},
		{"portal do cliente", "", "Portal"},
		{"sem projeto", "", ""},
		{"", "XYZ", "XYZ"},
	}
	for _, c := range casos {
		if got := ProjetoSugerido(c.resumo, projetos, c.ultimo); got != c.quero {
			t.Errorf("ProjetoSugerido(%q) = %q, quero %q", c.resumo, got, c.quero)
		}
	}
	if got := ProjetoSugerido("ABC", []string{" ", ""}, "x"); got != "x" {
		t.Errorf("lista vazia = %q", got)
	}
}

func TestSituacaoDoErro(t *testing.T) {
	casos := map[string]error{
		JiraConectado:     nil,
		JiraTokenInvalido: ErrJiraTokenInvalido,
		JiraSemAcesso:     ErrJiraSemAcesso,
		JiraSemResposta:   errors.New("timeout"),
	}
	for quero, err := range casos {
		if got := SituacaoDoErro(err); got != quero {
			t.Errorf("SituacaoDoErro(%v) = %q", err, got)
		}
	}
}
