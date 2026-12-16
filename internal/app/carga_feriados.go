package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
	"github.com/elias-chacon/timesheet/internal/store"
)

// EventoFeriados avisa a tela que a carga em segundo plano mudou as planilhas
// (dado: ResultadoFeriados em JSON).
const EventoFeriados = "timesheet:feriados"

// CofreChave guarda a chave da feriadosapi, do app (RN37): uma só, no cofre do sistema.
type CofreChave interface {
	Ler() (string, error) // "" = sem chave
	Gravar(chave string) error
	Apagar() error
}

// FonteFeriados consulta a feriadosapi (internal/feriadosapi; dublê no e2e).
type FonteFeriados interface {
	Testar(ctx context.Context, chave string) error
	Feriados(ctx context.Context, chave string, escopo domain.Escopo, ano int) ([]domain.FeriadoReferencia, error)
}

// tentativaAPI é a última chamada à API nesta sessão (RN37).
type tentativaAPI struct {
	estado  string
	em      time.Time
	detalhe string
	ate     time.Time // limite: tentar de novo depois
}

// CargaFeriados busca na feriadosapi, com a chave do usuário, os estaduais e
// municipais que faltam (RN35): só anos atual e futuros (RN42), só escopos
// das localizações em uso, nunca o que já está carregado (build ou app). Falha
// vira aviso e no máximo 1 tentativa por dia e escopo; 429 para tudo até o
// Retry-After. Nunca trava a tela: 5 s por chamada.
type CargaFeriados struct {
	banco  *Banco
	cofre  CofreChave
	fonte  FonteFeriados
	agora  func() time.Time
	emitir func(evento, dado string)

	mu        sync.Mutex
	falhas    map[string]string // "ano/escopo" → dia da falha
	ultima    tentativaAPI
	busca     sync.Mutex // uma carga por vez
	emSegundo sync.WaitGroup
}

// NewCargaFeriados cria a carga; emitir avisa a tela (Event.Emit do Wails).
func NewCargaFeriados(banco *Banco, cofre CofreChave, fonte FonteFeriados, agora func() time.Time,
	emitir func(evento, dado string)) *CargaFeriados {
	return &CargaFeriados{banco: banco, cofre: cofre, fonte: fonte, agora: agora, emitir: emitir, falhas: map[string]string{}}
}

// ResultadoCarga diz quantos feriados vieram e o que ficou faltando.
type ResultadoCarga struct {
	Buscados int
	Avisos   []string
}

func (r *ResultadoCarga) avisar(texto string) {
	if !slices.Contains(r.Avisos, texto) {
		r.Avisos = append(r.Avisos, texto)
	}
}

// buscar carrega os escopos do ano; forcar busca mesmo carregado ou com falha
// hoje (botão Buscar na API, RF24). Erro só do banco.
func (c *CargaFeriados) buscar(ctx context.Context, st *store.Store, ano int, escopos []domain.Escopo, forcar bool) (ResultadoCarga, error) {
	c.busca.Lock()
	defer c.busca.Unlock()
	var r ResultadoCarga
	if ano < c.agora().Year() || len(escopos) == 0 {
		return r, nil // RN42
	}
	carregados, err := st.EscoposCarregados(ctx, ano)
	if err != nil {
		return r, err
	}
	hoje := c.agora().Format(domain.FormatoData)
	var faltam []domain.Escopo
	c.mu.Lock()
	for _, e := range escopos {
		if forcar || (!carregados[e] && c.falhas[chaveFalha(ano, e)] != hoje) {
			faltam = append(faltam, e)
		}
	}
	bloqueado := c.ultima.estado == situacaoLimite && c.agora().Before(c.ultima.ate)
	ate := c.ultima.ate
	c.mu.Unlock()
	if len(faltam) == 0 {
		return r, nil
	}
	nomes := novosNomesDeEscopo(st)
	if bloqueado {
		r.avisar(fmt.Sprintf("Limite da feriadosapi atingido, tente às %s", ate.In(time.Local).Format("15:04")))
		return r, nil
	}
	chave, err := c.cofre.Ler()
	if err != nil {
		return r, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	if chave == "" {
		r.avisar(fmt.Sprintf("Feriados de %d (%s) não carregados: informe a chave da feriadosapi na aba Feriados ou cadastre à mão",
			ano, nomes.lista(ctx, faltam)))
		return r, nil
	}
	for _, e := range faltam {
		ctxChamada, cancelar := context.WithTimeout(ctx, feriadosapi.TempoLimite)
		itens, err := c.fonte.Feriados(ctxChamada, chave, e, ano)
		cancelar()
		if err != nil {
			if parar := c.falhou(ctx, &r, nomes, ano, e, err); parar {
				return r, nil
			}
			continue
		}
		if err := st.GravarReferencias(ctx, ano, []domain.Escopo{e}, itens, store.CargaApp, c.agora()); err != nil {
			return r, err
		}
		r.Buscados += len(itens)
		c.marcar(tentativaAPI{estado: situacaoConectado, em: c.agora()})
	}
	return r, nil
}

// falhou registra a falha e diz se é para parar a carga (chave ou limite).
func (c *CargaFeriados) falhou(ctx context.Context, r *ResultadoCarga, nomes *nomesDeEscopo, ano int, e domain.Escopo, err error) bool {
	var limite feriadosapi.ErrLimite
	switch {
	case errors.As(err, &limite):
		c.marcar(tentativaAPI{estado: situacaoLimite, em: c.agora(), ate: limite.Ate})
		r.avisar(fmt.Sprintf("Limite da feriadosapi atingido, tente às %s", limite.Ate.In(time.Local).Format("15:04")))
		return true
	case errors.Is(err, feriadosapi.ErrChaveInvalida):
		c.marcar(tentativaAPI{estado: situacaoChaveInvalida, em: c.agora()})
		r.avisar("Chave da feriadosapi inválida: confira na aba Feriados")
		return true
	case errors.Is(err, feriadosapi.ErrForaDoPlano):
		// Não é problema da chave: a situação não muda (RN37).
		r.avisar(fmt.Sprintf("Municipais de %s exigem plano pago da API; cadastre à mão", nomes.de(ctx, e)))
	default:
		c.marcar(tentativaAPI{estado: situacaoSemResposta, em: c.agora(), detalhe: detalhe(err)})
		r.avisar(fmt.Sprintf("Feriados de %d (%s) não carregados: API sem resposta", ano, nomes.de(ctx, e)))
	}
	c.mu.Lock()
	c.falhas[chaveFalha(ano, e)] = c.agora().Format(domain.FormatoData)
	c.mu.Unlock()
	return false
}

func chaveFalha(ano int, e domain.Escopo) string { return fmt.Sprintf("%d/%s", ano, e) }

func (c *CargaFeriados) marcar(t tentativaAPI) {
	c.mu.Lock()
	c.ultima = t
	c.mu.Unlock()
}

func (c *CargaFeriados) tentativa() tentativaAPI {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ultima
}

// EmSegundoPlano carrega o que falta dos anos em aberto para as localizações
// em uso e, se veio algo, reaplica o preenchimento e avisa a tela (RN35).
func (c *CargaFeriados) EmSegundoPlano() {
	c.emSegundo.Add(1)
	go func() {
		defer c.emSegundo.Done()
		if err := c.carregarEmUso(context.Background()); err != nil {
			log.Printf("carga de feriados: %v", err)
		}
	}()
}

// Esperar aguarda a carga em segundo plano (fechar o app, testes).
func (c *CargaFeriados) Esperar() { c.emSegundo.Wait() }

func (c *CargaFeriados) carregarEmUso(ctx context.Context) error {
	st, err := c.banco.global()
	if err != nil {
		return err
	}
	p := preenchedor{banco: c.banco, agora: c.agora}
	anos, err := p.anosEmAberto(ctx, st)
	if err != nil {
		return err
	}
	locais, err := locaisEmUso(ctx, st)
	if err != nil {
		return err
	}
	var escopos []domain.Escopo
	for _, l := range locais {
		escopos = append(escopos, domain.EscoposDe(l.municipio)...)
	}
	buscados := 0
	for _, ano := range anos {
		r, err := c.buscar(ctx, st, ano, escopos, false)
		if err != nil {
			return err
		}
		buscados += r.Buscados
	}
	if buscados == 0 {
		return nil
	}
	res, err := p.aplicar(ctx, st)
	if err != nil {
		return err
	}
	if res.Preenchidos+res.Limpos > 0 && c.emitir != nil {
		dado, _ := json.Marshal(res)
		c.emitir(EventoFeriados, string(dado))
	}
	return nil
}

// localEmUso é uma localização efetiva e os clientes que a usam (RN41).
type localEmUso struct {
	municipio domain.Municipio
	clientes  []int64
}

// locaisEmUso junta as localizações efetivas de todos os clientes.
func locaisEmUso(ctx context.Context, st *store.Store) ([]localEmUso, error) {
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return nil, err
	}
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return nil, err
	}
	var lista []localEmUso
	for _, c := range clientes {
		cfg, err := st.FeriadosDoCliente(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		m := cfg.Efetiva(colab)
		if m.IBGE == 0 {
			continue
		}
		i := slices.IndexFunc(lista, func(l localEmUso) bool { return l.municipio.IBGE == m.IBGE })
		if i < 0 {
			lista = append(lista, localEmUso{municipio: m})
			i = len(lista) - 1
		}
		lista[i].clientes = append(lista[i].clientes, c.ID)
	}
	return lista, nil
}

// nomesDeEscopo escreve "PR" ou "Curitiba/PR" para os avisos.
type nomesDeEscopo struct {
	st    *store.Store
	cache map[domain.Escopo]string
}

func novosNomesDeEscopo(st *store.Store) *nomesDeEscopo {
	return &nomesDeEscopo{st: st, cache: map[domain.Escopo]string{}}
}

func (n *nomesDeEscopo) de(ctx context.Context, e domain.Escopo) string {
	if nome, ok := n.cache[e]; ok {
		return nome
	}
	nome := e.UF()
	if nome == "" {
		nome = string(e)
		if m, err := n.st.Municipio(ctx, e.IBGE()); err == nil {
			nome = m.Rotulo()
		}
	}
	n.cache[e] = nome
	return nome
}

func (n *nomesDeEscopo) lista(ctx context.Context, escopos []domain.Escopo) string {
	nomes := make([]string, 0, len(escopos))
	for _, e := range escopos {
		nomes = append(nomes, n.de(ctx, e))
	}
	return strings.Join(nomes, ", ")
}

// esquecerFalhas libera as tentativas do dia (chave nova).
func (c *CargaFeriados) esquecerFalhas() {
	c.mu.Lock()
	c.falhas = map[string]string{}
	c.mu.Unlock()
}
