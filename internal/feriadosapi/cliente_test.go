package feriadosapi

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

const chaveTeste = "chave-de-teste-123"

var agoraTeste = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func servidor(t *testing.T, h http.HandlerFunc) *Cliente {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != chaveTeste {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":"Missing API Key"}`))
			return
		}
		if strings.Contains(r.URL.RawQuery, chaveTeste) {
			t.Error("chave na URL")
		}
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return NovoCom(s.Client(), s.URL, func() time.Time { return agoraTeste })
}

func TestFeriadosDaCidadeComPaginas(t *testing.T) {
	c := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/feriados/cidade/4106902" || r.URL.Query().Get("ano") != "2026" ||
			r.URL.Query().Get("facultativos") != "true" {
			t.Errorf("pedido %s", r.URL)
		}
		switch r.URL.Query().Get("page") {
		case "":
			fmt.Fprint(w, `{"feriados":[
				{"id":"n1","data":"01/01/2026","nome":"Ano Novo","tipo":"NACIONAL","uf":null,"codigo_ibge":null},
				{"id":"f1","data":"16/02/2026","nome":"Segunda de Carnaval","tipo":"FACULTATIVO","uf":null,"codigo_ibge":null},
				{"id":"m1","data":"08/09/2026","nome":"Nossa Senhora da Luz dos Pinhais","tipo":"MUNICIPAL","uf":"PR","codigo_ibge":4106902}
			],"meta":{"total_pages":2}}`)
		case "2":
			fmt.Fprint(w, `{"feriados":[
				{"id":"e1","data":"2026-07-09","nome":"Revolução","tipo":"ESTADUAL","uf":"SP","codigo_ibge":null},
				{"id":"fm","data":"30/10/2026","nome":"Servidor","tipo":"FACULTATIVO","uf":"PR","codigo_ibge":4106902},
				{"id":"fe","data":"19/12/2026","nome":"Emancipação","tipo":"FACULTATIVO","uf":"PR","codigo_ibge":null},
				{"id":"x","data":"01/01/2027","nome":"Outro ano","tipo":"MUNICIPAL","uf":"PR","codigo_ibge":4106902}
			],"meta":{"total_pages":2}}`)
		default:
			t.Errorf("página %s", r.URL.Query().Get("page"))
		}
	})
	lista, err := c.Feriados(context.Background(), chaveTeste, domain.EscopoMunicipio(4106902), 2026)
	if err != nil {
		t.Fatal(err)
	}
	var resumo []string
	for _, f := range lista {
		resumo = append(resumo, fmt.Sprintf("%s %s %s %v %s %d", f.IDAPI, f.Data.Format("02/01"), f.Abrangencia, f.Facultativo, f.UF, f.IBGE))
	}
	esperado := []string{
		"m1 08/09 municipal false PR 4106902",
		"e1 09/07 estadual false SP 0",
		"fm 30/10 municipal true PR 4106902",
		"fe 19/12 estadual true PR 0",
	}
	if strings.Join(resumo, "|") != strings.Join(esperado, "|") {
		t.Fatalf("lista:\n%s", strings.Join(resumo, "\n"))
	}
}

func TestErrosDaAPI(t *testing.T) {
	ctx := context.Background()
	c := servidor(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feriados/cidade/4113700":
			w.WriteHeader(http.StatusForbidden)
		case "/feriados/estado/SP":
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(http.StatusTooManyRequests)
		case "/feriados/estado/RJ":
			w.WriteHeader(http.StatusBadGateway)
		case "/feriados/estado/MG":
			fmt.Fprint(w, `{"feriados":[{"id":"z","data":"31/02/2026","nome":"X","tipo":"ESTADUAL","uf":"MG"}]}`)
		case "/feriados/estado/BA":
			fmt.Fprint(w, `não é json`)
		case "/estados":
			fmt.Fprint(w, `{"estados":[{"uf":"AC"}]}`)
		}
	})
	if _, err := c.Feriados(ctx, chaveTeste, domain.EscopoMunicipio(4113700), 2026); !errors.Is(err, ErrForaDoPlano) {
		t.Errorf("interior = %v", err)
	}
	var limite ErrLimite
	if _, err := c.Feriados(ctx, chaveTeste, domain.EscopoUF("SP"), 2026); !errors.As(err, &limite) ||
		!limite.Ate.Equal(agoraTeste.Add(2*time.Minute)) {
		t.Errorf("429 = %v", err)
	}
	for _, uf := range []string{"RJ", "MG", "BA"} {
		if _, err := c.Feriados(ctx, chaveTeste, domain.EscopoUF(uf), 2026); !errors.Is(err, ErrSemResposta) {
			t.Errorf("%s = %v", uf, err)
		}
	}
	if _, err := c.Feriados(ctx, "outra", domain.EscopoUF("PR"), 2026); !errors.Is(err, ErrChaveInvalida) {
		t.Errorf("401 = %v", err)
	}
	if _, err := c.Feriados(ctx, chaveTeste, domain.Escopo("uf:pr"), 2026); err == nil {
		t.Error("escopo inválido aceito")
	}
	if err := c.Testar(ctx, chaveTeste); err != nil {
		t.Errorf("Testar = %v", err)
	}
	if err := c.Testar(ctx, ""); !errors.Is(err, ErrChaveInvalida) {
		t.Errorf("sem chave = %v", err)
	}
	if err := c.Testar(ctx, "errada"); err == nil || strings.Contains(err.Error(), "errada") {
		t.Errorf("chave errada = %v", err)
	}
}

func TestTestarCom403EChaveInvalida(t *testing.T) {
	c := servidor(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	if err := c.Testar(context.Background(), chaveTeste); !errors.Is(err, ErrChaveInvalida) {
		t.Fatalf("403 no Testar = %v", err)
	}
}

func TestRetryAfterEmDataEAusente(t *testing.T) {
	c := NovoCom(nil, "", func() time.Time { return agoraTeste })
	data := agoraTeste.Add(30 * time.Minute)
	if got := c.retryAfter(data.Format(http.TimeFormat)); !got.Equal(data) {
		t.Errorf("data = %v", got)
	}
	if got := c.retryAfter(""); !got.Equal(agoraTeste.Add(time.Hour)) {
		t.Errorf("ausente = %v", got)
	}
}

func TestTempoLimite(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer s.Close()
	c := NovoCom(&http.Client{Timeout: 50 * time.Millisecond}, s.URL, time.Now)
	err := c.Testar(context.Background(), chaveTeste)
	if !errors.Is(err, ErrSemResposta) || !strings.Contains(err.Error(), "tempo limite") {
		t.Fatalf("tempo limite = %v", err)
	}
	if Novo().base != Base {
		t.Fatal("base de produção")
	}
}
