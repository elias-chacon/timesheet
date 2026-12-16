package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

// Situação da chave da feriadosapi (RN37).
const (
	situacaoConectado      = "conectado"
	situacaoChaveInvalida  = "chave-invalida"
	situacaoLimite         = "limite"
	situacaoSemResposta    = "sem-resposta"
	situacaoNaoConfigurado = "nao-configurado"
	situacaoNaoUsada       = "nao-usada" // chave salva, ainda sem chamada
)

// SituacaoChave é o selo da chave na aba Feriados (RN37).
type SituacaoChave struct {
	Estado    string `json:"estado"`
	Em        string `json:"em"`        // RFC3339 da última tentativa
	UltimaBoa string `json:"ultimaBoa"` // RFC3339 da última busca bem-sucedida
	Ate       string `json:"ate"`       // RFC3339: limite, tentar depois
	Detalhe   string `json:"detalhe"`   // motivo técnico curto, sem segredo
}

// ChaveFeriados é o bloco da chave na aba Feriados (RF28): a chave nunca volta.
type ChaveFeriados struct {
	ChaveSalva bool          `json:"chaveSalva"`
	Situacao   SituacaoChave `json:"situacao"`
}

// ResultadoBusca é o aviso do Buscar na API (RF24).
type ResultadoBusca struct {
	Entraram   int               `json:"entraram"` // feriados novos no cliente
	Avisos     []string          `json:"avisos"`
	Preenchido ResultadoFeriados `json:"preenchido"`
}

// ChaveFeriadosService liga a chave da feriadosapi e a busca (RF24, RF28, RN35, RN37).
type ChaveFeriadosService struct {
	banco    *Banco
	carga    *CargaFeriados
	agora    func() time.Time
	abrirURL func(string) error
	salvar   sync.Mutex
}

// NewChaveFeriadosService cria o serviço sobre a carga compartilhada.
func NewChaveFeriadosService(banco *Banco, carga *CargaFeriados, agora func() time.Time, abrirURL func(string) error) *ChaveFeriadosService {
	return &ChaveFeriadosService{banco: banco, carga: carga, agora: agora, abrirURL: abrirURL}
}

// ServiceStartup carrega em segundo plano o que falta dos anos em aberto (RN35).
func (s *ChaveFeriadosService) ServiceStartup(context.Context, application.ServiceOptions) error {
	s.carga.EmSegundoPlano()
	return nil
}

// ServiceShutdown espera a carga em andamento (no máximo o tempo limite por chamada).
func (s *ChaveFeriadosService) ServiceShutdown() error {
	s.carga.Esperar()
	return nil
}

// ChaveFeriados diz se há chave salva e a situação (RN37).
func (s *ChaveFeriadosService) ChaveFeriados(ctx context.Context) (ChaveFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ChaveFeriados{}, err
	}
	chave, err := s.carga.cofre.Ler()
	if err != nil {
		return ChaveFeriados{}, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	boa, err := st.UltimaBuscaNaAPI(ctx)
	if err != nil {
		return ChaveFeriados{}, err
	}
	r := ChaveFeriados{ChaveSalva: chave != "", Situacao: SituacaoChave{UltimaBoa: rfc3339(boa)}}
	if chave == "" {
		r.Situacao.Estado = situacaoNaoConfigurado
		return r, nil
	}
	t := s.carga.tentativa()
	r.Situacao.Estado, r.Situacao.Em, r.Situacao.Detalhe, r.Situacao.Ate = t.estado, rfc3339(t.em), t.detalhe, rfc3339(t.ate)
	if t.estado == situacaoLimite && !s.agora().Before(t.ate) {
		r.Situacao.Estado = "" // limite já passou
	}
	if r.Situacao.Estado == "" {
		r.Situacao.Estado = situacaoNaoUsada
		if !boa.IsZero() {
			r.Situacao.Estado, r.Situacao.Em = situacaoConectado, rfc3339(boa)
		}
	}
	return r, nil
}

// SalvarChave grava a chave nova no cofre (vazia = manter a salva) e busca em
// segundo plano o que falta (RF28, RN35).
func (s *ChaveFeriadosService) SalvarChave(ctx context.Context, chave string) (ChaveFeriados, error) {
	s.salvar.Lock()
	defer s.salvar.Unlock()
	if chave = strings.TrimSpace(chave); chave != "" {
		if err := s.carga.cofre.Gravar(chave); err != nil {
			return ChaveFeriados{}, fmt.Errorf("não foi possível gravar a chave no cofre de senhas: %w", err)
		}
		s.carga.esquecerFalhas()
		s.carga.marcar(tentativaAPI{})
		s.carga.EmSegundoPlano()
	}
	return s.ChaveFeriados(ctx)
}

// RemoverChave apaga a chave do cofre; a situação volta a Não configurado (RN37).
func (s *ChaveFeriadosService) RemoverChave(ctx context.Context) (ChaveFeriados, error) {
	s.salvar.Lock()
	defer s.salvar.Unlock()
	if err := s.carga.cofre.Apagar(); err != nil {
		return ChaveFeriados{}, fmt.Errorf("não foi possível apagar a chave do cofre de senhas: %w", err)
	}
	s.carga.marcar(tentativaAPI{})
	return s.ChaveFeriados(ctx)
}

// TestarChave confere a chave digitada (ou a salva) com GET /estados, sem
// gravar (RN37).
func (s *ChaveFeriadosService) TestarChave(ctx context.Context, chave string) (string, error) {
	if chave = strings.TrimSpace(chave); chave == "" {
		var err error
		if chave, err = s.carga.cofre.Ler(); err != nil {
			return "", fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
		}
	}
	if chave == "" {
		return "", errors.New("Informe a chave da API")
	}
	ctx, cancelar := context.WithTimeout(ctx, feriadosapi.TempoLimite)
	defer cancelar()
	err := s.carga.fonte.Testar(ctx, chave)
	var limite feriadosapi.ErrLimite
	switch {
	case err == nil:
		s.carga.marcar(tentativaAPI{estado: situacaoConectado, em: s.agora()})
		return "Conectado", nil
	case errors.As(err, &limite):
		s.carga.marcar(tentativaAPI{estado: situacaoLimite, em: s.agora(), ate: limite.Ate})
		return "", fmt.Errorf("Limite atingido, tente às %s", limite.Ate.In(time.Local).Format("15:04"))
	case errors.Is(err, feriadosapi.ErrChaveInvalida):
		s.carga.marcar(tentativaAPI{estado: situacaoChaveInvalida, em: s.agora()})
		return "", errors.New("Chave inválida")
	}
	s.carga.marcar(tentativaAPI{estado: situacaoSemResposta, em: s.agora(), detalhe: detalhe(err)})
	if d := detalhe(err); d != "" {
		return "", fmt.Errorf("API sem resposta (%s)", d)
	}
	return "", errors.New("API sem resposta")
}

// AbrirPaginaChave abre o cadastro da feriadosapi no navegador padrão (RN37).
func (s *ChaveFeriadosService) AbrirPaginaChave() error {
	return s.abrirURL(feriadosapi.PaginaCadastro)
}

// BuscarNaAPI busca os estaduais e municipais da localização efetiva do
// cliente selecionado no ano, mesmo já carregados, e reaplica o preenchimento
// (RF24). Sem chave ou sem localização: erro claro.
func (s *ChaveFeriadosService) BuscarNaAPI(ctx context.Context, ano int) (ResultadoBusca, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoBusca{}, err
	}
	if chave, err := s.carga.cofre.Ler(); err != nil || chave == "" {
		return ResultadoBusca{}, errors.New("Informe a chave da API acima")
	}
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return ResultadoBusca{}, err
	}
	cliente := s.banco.clienteSelecionado()
	_, m, err := localEfetiva(ctx, st, cliente, colab)
	if err != nil {
		return ResultadoBusca{}, err
	}
	if m.IBGE == 0 {
		return ResultadoBusca{}, errors.New("Informe a localização")
	}
	antes, err := st.FeriadosLocaisDoCliente(ctx, cliente)
	if err != nil {
		return ResultadoBusca{}, err
	}
	rc, err := s.carga.buscar(ctx, st, max(ano, s.agora().Year()), domain.EscoposDe(m), true)
	if err != nil {
		return ResultadoBusca{}, err
	}
	p := preenchedor{banco: s.banco, agora: s.agora}
	res, err := p.aplicar(ctx, st)
	if err != nil {
		return ResultadoBusca{}, err
	}
	depois, err := st.FeriadosLocaisDoCliente(ctx, cliente)
	if err != nil {
		return ResultadoBusca{}, err
	}
	novos := 0
	for _, f := range depois {
		if !slices.ContainsFunc(antes, func(a domain.Feriado) bool { return a.ID == f.ID }) {
			novos++
		}
	}
	return ResultadoBusca{Entraram: novos, Avisos: append([]string{}, rc.Avisos...), Preenchido: res}, nil
}
