// Package localizacao detecta a cidade do computador (RN40): primeiro pela
// localização do sistema (coordenadas convertidas em cidade pelo Nominatim do
// OpenStreetMap), depois pelo IP num serviço gratuito, sem chave, com HTTPS
// (P38). Coordenadas e IP não são gravados nem registrados no log.
package localizacao

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Fontes da detecção, mostradas no formulário (RN40).
const (
	FonteSistema = "sistema"
	FonteIP      = "ip"
)

// ErrIndisponivel indica que o passo não deu resultado (serviço desligado,
// permissão negada, sistema sem suporte, sem resposta).
var ErrIndisponivel = errors.New("localização indisponível")

// Lugar é a cidade detectada, antes de casar com a lista do IBGE.
type Lugar struct {
	Cidade string
	UF     string // sigla, se a fonte deu
	Estado string // nome do estado, se a fonte não deu a sigla
	Fonte  string
}

// Coordenada é a posição do sistema; nunca sai deste pacote para log ou banco.
type Coordenada struct {
	Lat, Lon float64
}

// Limites da RN40: 10 s para o sistema, 15 s no total.
const (
	LimiteSistema = 10 * time.Second
	LimiteTotal   = 15 * time.Second
	limiteHTTP    = 5 * time.Second
)

// UserAgent identifica o app, como a política de uso do Nominatim pede.
const UserAgent = "Timesheet (+https://github.com/elias-chacon/timesheet)"

// Detector junta os passos; os campos permitem trocar sistema e URLs nos testes.
type Detector struct {
	Sistema    func(ctx context.Context) (Coordenada, error)
	HTTP       *http.Client
	Nominatim  string   // base do reverse geocoding
	ServicosIP []string // tentados em ordem
}

// Novo devolve o detector com a localização deste sistema e os serviços reais.
func Novo() Detector {
	return Detector{
		Sistema:    PosicaoDoSistema,
		HTTP:       &http.Client{Timeout: limiteHTTP},
		Nominatim:  "https://nominatim.openstreetmap.org/reverse",
		ServicosIP: []string{"https://ipapi.co/json/", "https://ipwho.is/"},
	}
}

// Detectar tenta o sistema e, se falhar, o IP (RN40).
func (d Detector) Detectar(ctx context.Context) (Lugar, error) {
	ctx, cancel := context.WithTimeout(ctx, LimiteTotal)
	defer cancel()
	if l, err := d.peloSistema(ctx); err == nil {
		return l, nil
	}
	return d.peloIP(ctx)
}

func (d Detector) peloSistema(ctx context.Context) (Lugar, error) {
	if d.Sistema == nil {
		return Lugar{}, ErrIndisponivel
	}
	ctxSis, cancel := context.WithTimeout(ctx, LimiteSistema)
	c, err := d.Sistema(ctxSis)
	cancel()
	if err != nil {
		return Lugar{}, err
	}
	q := url.Values{
		"format": {"jsonv2"}, "lat": {strconv.FormatFloat(c.Lat, 'f', 5, 64)},
		"lon": {strconv.FormatFloat(c.Lon, 'f', 5, 64)}, "zoom": {"10"}, "addressdetails": {"1"},
	}
	var r struct {
		Address struct {
			City         string `json:"city"`
			Town         string `json:"town"`
			Village      string `json:"village"`
			Municipality string `json:"municipality"`
			State        string `json:"state"`
			ISO          string `json:"ISO3166-2-lvl4"`
			CountryCode  string `json:"country_code"`
		} `json:"address"`
	}
	if err := d.obter(ctx, d.Nominatim+"?"+q.Encode(), &r); err != nil {
		return Lugar{}, err
	}
	a := r.Address
	if !strings.EqualFold(a.CountryCode, "br") {
		return Lugar{}, fmt.Errorf("%w: fora do Brasil", ErrIndisponivel)
	}
	cidade := primeiro(a.City, a.Town, a.Village, a.Municipality)
	if cidade == "" {
		return Lugar{}, ErrIndisponivel
	}
	return Lugar{Cidade: cidade, UF: strings.TrimPrefix(strings.ToUpper(a.ISO), "BR-"), Estado: a.State,
		Fonte: FonteSistema}, nil
}

func (d Detector) peloIP(ctx context.Context) (Lugar, error) {
	for _, servico := range d.ServicosIP {
		var r struct {
			Success     *bool  `json:"success"`
			City        string `json:"city"`
			Region      string `json:"region"`
			RegionCode  string `json:"region_code"`
			CountryCode string `json:"country_code"`
		}
		if err := d.obter(ctx, servico, &r); err != nil {
			continue
		}
		if (r.Success != nil && !*r.Success) || !strings.EqualFold(r.CountryCode, "BR") || r.City == "" {
			continue
		}
		uf := ""
		if siglaUF(r.RegionCode) {
			uf = strings.ToUpper(r.RegionCode)
		}
		return Lugar{Cidade: r.City, UF: uf, Estado: r.Region, Fonte: FonteIP}, nil
	}
	return Lugar{}, ErrIndisponivel
}

func (d Detector) obter(ctx context.Context, endereco string, destino any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endereco, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept-Language", "pt-BR")
	cliente := d.HTTP
	if cliente == nil {
		cliente = &http.Client{Timeout: limiteHTTP}
	}
	resp, err := cliente.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s sem resposta", ErrIndisponivel, req.URL.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s HTTP %d", ErrIndisponivel, req.URL.Host, resp.StatusCode)
	}
	return json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(destino)
}

func primeiro(valores ...string) string {
	for _, v := range valores {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

// siglaUF diz se o código parece sigla de UF (duas letras); alguns serviços
// devolvem números no lugar.
func siglaUF(s string) bool {
	return len(s) == 2 && strings.IndexFunc(s, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
	}) < 0
}
