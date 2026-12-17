package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

// ContaCofreFeriados é a conta da chave da feriadosapi no cofre: do app, não do cliente (RN37).
const ContaCofreFeriados = "feriadosapi"

// ContaCofreSMTP é a conta da senha do SMTP no cofre: do app (RNF15).
const ContaCofreSMTP = "smtp"

// CofreChaveKeyring guarda um segredo do app no cofre de senhas do sistema
// (chave da feriadosapi, RN37; senha do SMTP, RNF15; RNF12).
type CofreChaveKeyring struct {
	cofre cofreDoSistema
	conta string // vazio = feriadosapi
}

// NewCofreChaveKeyring usa o go-keyring para a chave da feriadosapi.
func NewCofreChaveKeyring() *CofreChaveKeyring { return &CofreChaveKeyring{cofre: goKeyring{}} }

// NewCofreSMTPKeyring usa o go-keyring para a senha do SMTP.
func NewCofreSMTPKeyring() *CofreChaveKeyring {
	return &CofreChaveKeyring{cofre: goKeyring{}, conta: ContaCofreSMTP}
}

func (c *CofreChaveKeyring) contaNoCofre() string {
	if c.conta == "" {
		return ContaCofreFeriados
	}
	return c.conta
}

func (c *CofreChaveKeyring) Ler() (string, error) {
	chave, err := c.cofre.Get(ServicoCofre, c.contaNoCofre())
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return chave, err
}

func (c *CofreChaveKeyring) Gravar(chave string) error {
	return c.cofre.Set(ServicoCofre, c.contaNoCofre(), chave)
}

func (c *CofreChaveKeyring) Apagar() error {
	if err := c.cofre.Delete(ServicoCofre, c.contaNoCofre()); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

// CofreChaveE2E guarda a chave em memória: o e2e não grava no cofre do usuário (DT-14).
type CofreChaveE2E struct {
	mu    sync.Mutex
	chave string
}

func (c *CofreChaveE2E) Ler() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.chave, nil
}

func (c *CofreChaveE2E) Gravar(chave string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.chave = chave
	return nil
}

func (c *CofreChaveE2E) Apagar() error { return c.Gravar("") }

// ChaveFeriadosE2E é a única chave que o dublê do e2e aceita.
const ChaveFeriadosE2E = "chave-feriados-e2e"

// FonteFeriadosE2E imita a feriadosapi no e2e, sem rede (RNF14): Curitiba tem
// um municipal no próximo dia útil depois de hoje; outros municípios estão
// fora do plano grátis; UFs não têm estaduais.
type FonteFeriadosE2E struct {
	Agora func() time.Time
}

func (f FonteFeriadosE2E) Testar(_ context.Context, chave string) error {
	if chave != ChaveFeriadosE2E {
		return feriadosapi.ErrChaveInvalida
	}
	return nil
}

func (f FonteFeriadosE2E) Feriados(ctx context.Context, chave string, escopo domain.Escopo, ano int) ([]domain.FeriadoReferencia, error) {
	if err := f.Testar(ctx, chave); err != nil {
		return nil, err
	}
	switch {
	case escopo.UF() != "":
		return nil, nil
	case escopo.IBGE() != 4106902:
		return nil, feriadosapi.ErrForaDoPlano
	}
	dia := ProximoDiaUtil(f.Agora())
	if dia.Year() != ano {
		return nil, nil
	}
	return []domain.FeriadoReferencia{{IDAPI: "e2e-cwb-" + dia.Format("20060102"), Data: dia, Nome: "Feriado municipal da API",
		Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: 4106902}}, nil
}

// ProximoDiaUtil é o primeiro dia de segunda a sexta depois de hoje.
func ProximoDiaUtil(agora time.Time) time.Time {
	d := domain.Dia(agora).AddDate(0, 0, 1)
	for d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
		d = d.AddDate(0, 0, 1)
	}
	return d
}
