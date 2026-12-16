// Package feriadosapi é o único ponto que fala com a feriadosapi (RN35, RN37):
// só GET, chave no cabeçalho X-API-Key (nunca na URL, em erro ou no log),
// TLS validado e tempo limite curto. Serve ao app (chave do usuário) e ao
// build (FERIADOSAPI_TOKEN, RN34).
package feriadosapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Base fixa da API (RF28: não é gravada nem editável).
const Base = "https://feriadosapi.com/api/v1"

// PaginaCadastro é onde se cria a conta grátis e a chave (RN37).
const PaginaCadastro = "https://feriadosapi.com/signup"

// TempoLimite de cada chamada: a API nunca trava o app (RN35, RNF04).
const TempoLimite = 5 * time.Second

// UserAgent identifica o app.
const UserAgent = "Timesheet (+https://github.com/elias-chacon/timesheet)"

var (
	// ErrChaveInvalida: 401, ou 403 no Testar conexão (RN37).
	ErrChaveInvalida = errors.New("chave da feriadosapi inválida")
	// ErrForaDoPlano: 403 numa busca de município do interior no plano grátis (RF24).
	ErrForaDoPlano = errors.New("fora do plano da feriadosapi")
	// ErrSemResposta: tempo limite, rede, 5xx ou resposta ilegível.
	ErrSemResposta = errors.New("feriadosapi sem resposta")
)

// ErrLimite é o 429: tentar de novo só depois de Ate (Retry-After).
type ErrLimite struct{ Ate time.Time }

func (e ErrLimite) Error() string { return "limite da feriadosapi atingido" }

// Cliente consulta a API; http e base podem ser trocados nos testes.
type Cliente struct {
	http  *http.Client
	base  string
	agora func() time.Time
}

// Novo cria o cliente de produção.
func Novo() *Cliente {
	return &Cliente{http: &http.Client{Timeout: TempoLimite}, base: Base, agora: time.Now}
}

// NovoCom usa outro http.Client, base e relógio (testes com httptest).
func NovoCom(c *http.Client, base string, agora func() time.Time) *Cliente {
	return &Cliente{http: c, base: base, agora: agora}
}

// Testar confere a chave com GET /estados, leve e grátis (RN37).
func (c *Cliente) Testar(ctx context.Context, chave string) error {
	var r struct {
		Estados []json.RawMessage `json:"estados"`
	}
	err := c.get(ctx, chave, "/estados", nil, &r)
	if errors.Is(err, ErrForaDoPlano) {
		return ErrChaveInvalida
	}
	return err
}

type resposta struct {
	Feriados []struct {
		ID         string `json:"id"`
		Data       string `json:"data"`
		Nome       string `json:"nome"`
		Tipo       string `json:"tipo"`
		UF         string `json:"uf"`
		CodigoIBGE int    `json:"codigo_ibge"`
	} `json:"feriados"`
	Meta struct {
		TotalPages int `json:"total_pages"`
	} `json:"meta"`
}

// maxPaginas protege contra uma API que nunca termina de paginar.
const maxPaginas = 20

// Feriados busca os estaduais (uf:XX) ou municipais (ibge:N) do ano, com os
// pontos facultativos, todas as páginas; descarta os nacionais (RN39).
func (c *Cliente) Feriados(ctx context.Context, chave string, escopo domain.Escopo, ano int) ([]domain.FeriadoReferencia, error) {
	var caminho string
	switch {
	case !escopo.Valido():
		return nil, fmt.Errorf("escopo inválido: %q", escopo)
	case escopo.UF() != "":
		caminho = "/feriados/estado/" + escopo.UF()
	default:
		caminho = "/feriados/cidade/" + strconv.Itoa(escopo.IBGE())
	}
	var lista []domain.FeriadoReferencia
	for pagina := 1; pagina <= maxPaginas; pagina++ {
		q := url.Values{"ano": {strconv.Itoa(ano)}, "facultativos": {"true"}}
		if pagina > 1 {
			q.Set("page", strconv.Itoa(pagina))
		}
		var r resposta
		if err := c.get(ctx, chave, caminho, q, &r); err != nil {
			return nil, err
		}
		for _, it := range r.Feriados {
			ref, ok, err := domain.ReferenciaDe(domain.ItemAPI{ID: it.ID, Data: it.Data, Nome: it.Nome, Tipo: it.Tipo,
				UF: it.UF, CodigoIBGE: it.CodigoIBGE})
			if err != nil {
				return nil, fmt.Errorf("%w (%v)", ErrSemResposta, err)
			}
			if ok && ref.Data.Year() == ano {
				lista = append(lista, ref)
			}
		}
		if pagina >= r.Meta.TotalPages {
			return lista, nil
		}
	}
	return lista, nil
}

func (c *Cliente) get(ctx context.Context, chave, caminho string, q url.Values, destino any) error {
	if chave == "" {
		return ErrChaveInvalida
	}
	endereco := c.base + caminho
	if len(q) > 0 {
		endereco += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endereco, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", chave)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w (%s)", ErrSemResposta, motivoDeRede(ctx, err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return ErrChaveInvalida
	case resp.StatusCode == http.StatusForbidden:
		return ErrForaDoPlano
	case resp.StatusCode == http.StatusTooManyRequests:
		return ErrLimite{Ate: c.retryAfter(resp.Header.Get("Retry-After"))}
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w (HTTP %d)", ErrSemResposta, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(destino); err != nil {
		return fmt.Errorf("%w (resposta ilegível)", ErrSemResposta)
	}
	return nil
}

// retryAfter lê segundos ou data HTTP; sem cabeçalho, espera uma hora (limite por hora).
func (c *Cliente) retryAfter(v string) time.Time {
	agora := c.agora()
	if s, err := strconv.Atoi(v); err == nil && s >= 0 {
		return agora.Add(time.Duration(s) * time.Second)
	}
	if t, err := http.ParseTime(v); err == nil {
		return t
	}
	return agora.Add(time.Hour)
}

func motivoDeRede(ctx context.Context, err error) string {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return "tempo limite"
	}
	var ue *url.Error
	if errors.As(err, &ue) && ue.Timeout() {
		return "tempo limite"
	}
	return "rede"
}
