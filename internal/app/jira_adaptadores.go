package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/jira"
)

// Onde o token fica no cofre de senhas do sistema (DT-10): Gerenciador de
// Credenciais no Windows, Secret Service no Linux, Chaveiro no macOS.
const (
	ServicoCofre = "Timesheet"
	ContaCofre   = "jira"
)

// cofreDoSistema é a parte do go-keyring usada aqui.
type cofreDoSistema interface {
	Get(servico, conta string) (string, error)
	Set(servico, conta, segredo string) error
	Delete(servico, conta string) error
}

type goKeyring struct{}

func (goKeyring) Get(s, c string) (string, error) { return keyring.Get(s, c) }
func (goKeyring) Set(s, c, v string) error        { return keyring.Set(s, c, v) }
func (goKeyring) Delete(s, c string) error        { return keyring.Delete(s, c) }

// CofreKeyring guarda o token do Jira no cofre de senhas do sistema (RN20).
type CofreKeyring struct {
	cofre cofreDoSistema
}

// NewCofreKeyring usa o go-keyring.
func NewCofreKeyring() *CofreKeyring { return &CofreKeyring{cofre: goKeyring{}} }

func (c *CofreKeyring) Ler() (string, error) {
	token, err := c.cofre.Get(ServicoCofre, ContaCofre)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return token, err
}

func (c *CofreKeyring) Gravar(token string) error {
	return c.cofre.Set(ServicoCofre, ContaCofre, token)
}

func (c *CofreKeyring) Apagar() error {
	if err := c.cofre.Delete(ServicoCofre, ContaCofre); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// CofreE2E guarda o token em memória: o e2e não grava no cofre do usuário (DT-14).
type CofreE2E struct {
	mu    sync.Mutex
	token string
}

func (c *CofreE2E) Ler() (string, error)  { c.mu.Lock(); defer c.mu.Unlock(); return c.token, nil }
func (c *CofreE2E) Gravar(t string) error { c.mu.Lock(); c.token = t; c.mu.Unlock(); return nil }
func (c *CofreE2E) Apagar() error         { c.mu.Lock(); c.token = ""; c.mu.Unlock(); return nil }

// Tokens que o dublê do e2e reconhece.
const (
	TokenE2EValido  = "token-e2e"
	TokenE2EVencido = "token-e2e-vencido"
)

// FonteJiraE2E responde como o Jira sem rede (DT-14): TokenE2EValido dá a
// conta e três tasks; TokenE2EVencido, 401; qualquer outro, sem resposta.
type FonteJiraE2E struct {
	Agora func() time.Time
}

func (f FonteJiraE2E) erro(token string) error {
	switch token {
	case TokenE2EValido:
		return nil
	case TokenE2EVencido:
		return domain.ErrJiraTokenInvalido
	}
	return domain.ErrJiraSemResposta
}

func (f FonteJiraE2E) Conta(_ context.Context, cred jira.Credencial) (string, error) {
	if err := f.erro(cred.Token); err != nil {
		return "", err
	}
	return "Pessoa E2E", nil
}

func (f FonteJiraE2E) Tarefas(_ context.Context, cred jira.Credencial, _ string) ([]domain.TarefaJira, error) {
	if err := f.erro(cred.Token); err != nil {
		return nil, err
	}
	agora := f.Agora()
	tarefas := []domain.TarefaJira{
		{Chave: "E2E-3", Resumo: "Documentar a entrega", Situacao: "Concluído", Categoria: domain.CategoriaConcluida, Tipo: "Tarefa", AtualizadoEm: agora},
		{Chave: "E2E-2", Resumo: "Revisar testes do XYZ", Situacao: "A fazer", Categoria: domain.CategoriaAFazer, Tipo: "Tarefa", AtualizadoEm: agora},
		{Chave: "E2E-1", Resumo: "[SR-1234- ABC] Ajustar relatório mensal", Situacao: "Em andamento", Categoria: domain.CategoriaEmAndamento, Tipo: "Subtarefa", AtualizadoEm: agora.Add(-time.Hour)},
	}
	domain.OrdenarTarefas(tarefas)
	return tarefas, nil
}
