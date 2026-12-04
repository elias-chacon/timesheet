// Package jira é o único ponto do app que fala com o Jira Cloud (DT-10,
// Diretriz 1.3): só GET, autenticação Basic com e-mail e token de API pessoal,
// TLS validado e tempo limite curto (RN20, RN21).
package jira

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

// TempoLimite da consulta: o Jira nunca trava o app (RN21, RNF04).
const TempoLimite = 5 * time.Second

// Credencial é o que o cliente precisa para consultar.
type Credencial struct {
	URL   string // site normalizado (domain.NormalizarURLJira)
	Email string
	Token string
}

// Cliente consulta o Jira; http pode ser trocado nos testes.
type Cliente struct {
	http *http.Client
}

// Novo cria o cliente com o tempo limite padrão e a validação TLS do Go.
func Novo() *Cliente {
	return &Cliente{http: &http.Client{Timeout: TempoLimite}}
}

// NovoCom usa outro http.Client (testes com httptest.NewTLSServer).
func NovoCom(c *http.Client) *Cliente { return &Cliente{http: c} }

// Conta devolve o nome de exibição do dono do token (Testar conexão, RF18).
func (c *Cliente) Conta(ctx context.Context, cred Credencial) (string, error) {
	var eu struct {
		DisplayName string `json:"displayName"`
	}
	if err := c.get(ctx, cred, "/rest/api/3/myself", nil, &eu); err != nil {
		return "", err
	}
	return eu.DisplayName, nil
}

type respostaBusca struct {
	Issues []struct {
		Key    string `json:"key"`
		Fields struct {
			Summary string `json:"summary"`
			Updated string `json:"updated"`
			Status  struct {
				Name           string `json:"name"`
				StatusCategory struct {
					Key string `json:"key"`
				} `json:"statusCategory"`
			} `json:"status"`
			IssueType struct {
				Name string `json:"name"`
			} `json:"issuetype"`
		} `json:"fields"`
	} `json:"issues"`
	NextPageToken string `json:"nextPageToken"`
	IsLast        bool   `json:"isLast"`
}

// formatoData é o "updated" da API v3 (ex.: 2026-11-30T10:15:00.000-0300).
const formatoData = "2006-01-02T15:04:05.000-0700"

// Tarefas busca as tasks do JQL, até domain.MaxTarefasJira, na ordem da RN17.
func (c *Cliente) Tarefas(ctx context.Context, cred Credencial, jql string) ([]domain.TarefaJira, error) {
	var tarefas []domain.TarefaJira
	pagina := ""
	for len(tarefas) < domain.MaxTarefasJira {
		q := url.Values{
			"jql":        {jql},
			"fields":     {"summary,status,issuetype,updated"},
			"maxResults": {strconv.Itoa(domain.MaxTarefasJira - len(tarefas))},
		}
		if pagina != "" {
			q.Set("nextPageToken", pagina)
		}
		var r respostaBusca
		if err := c.get(ctx, cred, "/rest/api/3/search/jql", q, &r); err != nil {
			return nil, err
		}
		for _, i := range r.Issues {
			atualizado, _ := time.Parse(formatoData, i.Fields.Updated) // sem data, vai para o fim do grupo
			tarefas = append(tarefas, domain.TarefaJira{
				Chave:        i.Key,
				Resumo:       i.Fields.Summary,
				Situacao:     i.Fields.Status.Name,
				Categoria:    domain.CategoriaConhecida(i.Fields.Status.StatusCategory.Key),
				Tipo:         i.Fields.IssueType.Name,
				AtualizadoEm: atualizado.UTC(),
			})
		}
		if r.IsLast || r.NextPageToken == "" || len(r.Issues) == 0 {
			break
		}
		pagina = r.NextPageToken
	}
	if len(tarefas) > domain.MaxTarefasJira {
		tarefas = tarefas[:domain.MaxTarefasJira]
	}
	domain.OrdenarTarefas(tarefas)
	return tarefas, nil
}

// get faz um GET autenticado e lê o JSON; 401, 403/404 e rede viram os erros da RN22.
func (c *Cliente) get(ctx context.Context, cred Credencial, caminho string, q url.Values, destino any) error {
	u, err := url.Parse(cred.URL + caminho)
	if err != nil || u.Scheme != "https" {
		return domain.ErrURLJiraHTTP
	}
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(cred.Email, cred.Token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w (%s)", domain.ErrJiraSemResposta, motivoDeRede(err))
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return domain.ErrJiraTokenInvalido
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusNotFound:
		return domain.ErrJiraSemAcesso
	case resp.StatusCode != http.StatusOK:
		return fmt.Errorf("%w (HTTP %d)", domain.ErrJiraSemResposta, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(destino); err != nil {
		return fmt.Errorf("%w (resposta inválida)", domain.ErrJiraSemResposta)
	}
	return nil
}

// motivoDeRede resume o erro sem repetir a URL (que não tem segredo, mas polui o aviso).
func motivoDeRede(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return "tempo limite"
		}
		return ue.Err.Error()
	}
	return err.Error()
}
