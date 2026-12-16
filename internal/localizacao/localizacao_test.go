package localizacao

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func servidor(t *testing.T, corpo string, status int) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") != UserAgent {
			t.Errorf("User-Agent = %q", r.Header.Get("User-Agent"))
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(corpo))
	}))
	t.Cleanup(s.Close)
	return s
}

func posicao(c Coordenada, err error) func(context.Context) (Coordenada, error) {
	return func(context.Context) (Coordenada, error) { return c, err }
}

func TestDetectarPeloSistema(t *testing.T) {
	var consulta string
	nominatim := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		consulta = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"address":{"city":"Curitiba","state":"Paraná","ISO3166-2-lvl4":"BR-PR","country_code":"br"}}`))
	}))
	defer nominatim.Close()
	ip := servidor(t, `{}`, 500)
	d := Detector{Sistema: posicao(Coordenada{-25.43, -49.27}, nil), Nominatim: nominatim.URL, ServicosIP: []string{ip.URL}}
	l, err := d.Detectar(context.Background())
	if err != nil || l != (Lugar{Cidade: "Curitiba", UF: "PR", Estado: "Paraná", Fonte: FonteSistema}) {
		t.Fatalf("lugar = %+v, %v", l, err)
	}
	if !strings.Contains(consulta, "lat=-25.43000") || !strings.Contains(consulta, "format=jsonv2") {
		t.Errorf("consulta = %s", consulta)
	}
}

func TestDetectarCaiParaOIP(t *testing.T) {
	ip1 := servidor(t, `{"error":true}`, 429)
	ip2 := servidor(t, `{"success":true,"city":"São Paulo","region":"São Paulo","region_code":"SP","country_code":"BR"}`, 200)
	casos := map[string]Detector{
		"sistema indisponível": {Sistema: posicao(Coordenada{}, ErrIndisponivel)},
		"sem sistema":          {},
		"fora do Brasil": {Sistema: posicao(Coordenada{1, 2}, nil),
			Nominatim: servidor(t, `{"address":{"city":"Lisboa","country_code":"pt"}}`, 200).URL},
		"nominatim fora":  {Sistema: posicao(Coordenada{1, 2}, nil), Nominatim: servidor(t, ``, 503).URL},
		"nominatim vazio": {Sistema: posicao(Coordenada{1, 2}, nil), Nominatim: servidor(t, `{"address":{"country_code":"br"}}`, 200).URL},
	}
	for nome, d := range casos {
		t.Run(nome, func(t *testing.T) {
			d.ServicosIP = []string{ip1.URL, ip2.URL}
			l, err := d.Detectar(context.Background())
			if err != nil || l != (Lugar{Cidade: "São Paulo", UF: "SP", Estado: "São Paulo", Fonte: FonteIP}) {
				t.Fatalf("lugar = %+v, %v", l, err)
			}
		})
	}
}

func TestDetectarIPSemSiglaOuFalha(t *testing.T) {
	semSigla := servidor(t, `{"city":"Curitiba","region":"Paraná","region_code":"18","country_code":"BR"}`, 200)
	d := Detector{ServicosIP: []string{semSigla.URL}}
	if l, err := d.Detectar(context.Background()); err != nil || l.UF != "" || l.Estado != "Paraná" {
		t.Fatalf("sem sigla = %+v, %v", l, err)
	}
	falhou := servidor(t, `{"success":false}`, 200)
	exterior := servidor(t, `{"city":"Miami","country_code":"US"}`, 200)
	d = Detector{ServicosIP: []string{falhou.URL, exterior.URL, "http://127.0.0.1:1/"}}
	if _, err := d.Detectar(context.Background()); !errors.Is(err, ErrIndisponivel) {
		t.Fatalf("tudo falhou = %v", err)
	}
}

func TestNovoUsaServicosComHTTPS(t *testing.T) {
	d := Novo()
	for _, u := range append([]string{d.Nominatim}, d.ServicosIP...) {
		if !strings.HasPrefix(u, "https://") {
			t.Errorf("%s sem HTTPS (P38)", u)
		}
	}
	if d.Sistema == nil {
		t.Error("sem a posição do sistema")
	}
}
