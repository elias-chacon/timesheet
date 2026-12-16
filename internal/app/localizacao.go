package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/localizacao"
	"github.com/elias-chacon/timesheet/internal/store"
)

// maxMunicipios é o tamanho da lista do autocompletar (RF22).
const maxMunicipios = 20

// Alvos da localização (RF22, RF31).
const (
	alvoColaborador = "colaborador"
	alvoCliente     = "cliente"
)

// MunicipioTela é um município da lista do IBGE; IBGE 0 = nenhum.
type MunicipioTela struct {
	IBGE int    `json:"ibge"`
	Nome string `json:"nome"`
	UF   string `json:"uf"`
}

func municipioTela(m domain.Municipio) MunicipioTela {
	return MunicipioTela{IBGE: m.IBGE, Nome: m.Nome, UF: m.UF}
}

// EstadoTela é uma UF do seletor (RF22).
type EstadoTela struct {
	UF   string `json:"uf"`
	Nome string `json:"nome"`
}

// DeteccaoTela é o resultado do botão Detectar localização (RN40): só
// pré-preenche o formulário; nada é gravado.
type DeteccaoTela struct {
	Municipio MunicipioTela `json:"municipio"` // IBGE 0 = não achou na lista
	UF        string        `json:"uf"`        // UF detectada, mesmo sem o município
	Fonte     string        `json:"fonte"`     // sistema, ip ou vazio
	Mensagem  string        `json:"mensagem"`
}

// PedidoLocalizacao é o que o formulário quer gravar: a localização do
// colaborador (RF22) ou os feriados do cliente selecionado (RF31).
type PedidoLocalizacao struct {
	Alvo                string `json:"alvo"`  // colaborador ou cliente
	IBGE                int    `json:"ibge"`  // município do colaborador, ou do cliente com fonte "cliente"
	Fonte               string `json:"fonte"` // só alvo cliente: colaborador ou cliente
	IncluirFacultativos bool   `json:"incluirFacultativos"`
}

// FeriadoDiferenca é uma linha da janela de diferenças (RF30).
type FeriadoDiferenca struct {
	ID          int64  `json:"id"`
	Data        string `json:"data"` // no ano mostrado
	Motivo      string `json:"motivo"`
	Abrangencia string `json:"abrangencia"`
	Origem      string `json:"origem"`
	Local       string `json:"local"` // "PR" ou "Curitiba/PR"
}

// DiferencasLocalizacao é a janela "Feriados de <antiga> → <nova>" (RF30).
type DiferencasLocalizacao struct {
	Abre        bool               `json:"abre"` // false: salvar direto (primeira localização ou nada muda)
	De          string             `json:"de"`
	Para        string             `json:"para"`
	Ano         int                `json:"ano"`
	AnoAtual    int                `json:"anoAtual"`
	Saem        []FeriadoDiferenca `json:"saem"`
	Entram      []FeriadoDiferenca `json:"entram"`
	Ficam       []FeriadoDiferenca `json:"ficam"`
	Clientes    []string           `json:"clientes"` // afetados
	Limpos      int                `json:"limpos"`
	Preenchidos int                `json:"preenchidos"`
	Avisos      []string           `json:"avisos"` // busca na API (RF30): sem chave, fora do plano…
}

// ErrSemLocalizacao indica feriado local sem localização efetiva (RN31).
var ErrSemLocalizacao = errors.New("informe a localização para feriados estaduais e municipais")

// LocalizacaoService é a localização do colaborador e a dos feriados de cada
// cliente (RF22, RF30, RF31, RN31, RN40, RN41).
type LocalizacaoService struct {
	banco    *Banco
	agora    func() time.Time
	p        preenchedor
	detectar func(ctx context.Context) (localizacao.Lugar, error)
	carga    *CargaFeriados // nil = só o que já está no banco
}

// UsarCarga liga a busca na feriadosapi ao prever e salvar a troca (RF30, RN35).
func (s *LocalizacaoService) UsarCarga(c *CargaFeriados) { s.carga = c }

// prepararDestino busca na API (sem chave ou com falha, só avisa) e copia para
// feriado os de referência da nova localização, para a janela mostrar o que
// entra (RF30, RN38). Devolve os avisos da busca.
func (s *LocalizacaoService) prepararDestino(ctx context.Context, st *store.Store, ped PedidoLocalizacao, ano int) ([]string, error) {
	var m domain.Municipio
	if ped.Alvo == alvoCliente && domain.FonteFeriadosLocais(ped.Fonte) != domain.FonteCliente {
		var err error
		if m, err = st.LocalizacaoColaborador(ctx); err != nil {
			return nil, err
		}
	} else if achado, err := st.Municipio(ctx, ped.IBGE); err == nil {
		m = achado
	}
	if m.IBGE == 0 {
		return []string{}, nil // planejar recusa ou não há o que buscar
	}
	avisos := []string{}
	if s.carga != nil {
		rc, err := s.carga.buscar(ctx, st, ano, domain.EscoposDe(m), false)
		if err != nil {
			return nil, err
		}
		avisos = append(avisos, rc.Avisos...)
	}
	desde := time.Date(s.agora().Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := st.MaterializarReferencias(ctx, m, nil, desde); err != nil {
		return nil, err
	}
	return avisos, nil
}

// NewLocalizacaoService cria o serviço; detectar é a detecção da RN40
// (localizacao.Novo().Detectar no app).
func NewLocalizacaoService(banco *Banco, agora func() time.Time, detectar func(context.Context) (localizacao.Lugar, error)) *LocalizacaoService {
	return &LocalizacaoService{banco: banco, agora: agora, p: preenchedor{banco: banco, agora: agora}, detectar: detectar}
}

// Municipios busca na UF os municípios pelo nome, sem acento (RF22).
func (s *LocalizacaoService) Municipios(ctx context.Context, uf, busca string) ([]MunicipioTela, error) {
	st, err := s.banco.global()
	if err != nil {
		return nil, err
	}
	lista, err := st.Municipios(ctx, uf, busca, maxMunicipios)
	if err != nil {
		return nil, err
	}
	tela := make([]MunicipioTela, 0, len(lista))
	for _, m := range lista {
		tela = append(tela, municipioTela(m))
	}
	return tela, nil
}

// DetectarLocalizacao tenta a localização do sistema e depois o IP (RN40) e
// casa a cidade com a lista do IBGE. Não grava nada.
func (s *LocalizacaoService) DetectarLocalizacao(ctx context.Context) (DeteccaoTela, error) {
	st, err := s.banco.global()
	if err != nil {
		return DeteccaoTela{}, err
	}
	lugar, err := s.detectar(ctx)
	if err != nil {
		return DeteccaoTela{Mensagem: "Não foi possível detectar; escolha a cidade na lista."}, nil
	}
	uf := lugar.UF
	if uf == "" {
		if e, err := st.EstadoPorNome(ctx, lugar.Estado); err == nil {
			uf = e.UF
		}
	}
	m, err := st.MunicipioPorNome(ctx, uf, lugar.Cidade)
	if errors.Is(err, store.ErrNaoEncontrado) {
		return DeteccaoTela{UF: uf, Fonte: lugar.Fonte,
			Mensagem: fmt.Sprintf("Não achei %s/%s na lista; escolha à mão.", lugar.Cidade, uf)}, nil
	}
	if err != nil {
		return DeteccaoTela{}, err
	}
	msg := "Detectado pela localização do sistema. Confira a cidade detectada."
	if lugar.Fonte == localizacao.FonteIP {
		msg = "Detectado pelo IP (aproximado). Confira a cidade detectada."
	}
	return DeteccaoTela{Municipio: municipioTela(m), UF: m.UF, Fonte: lugar.Fonte, Mensagem: msg}, nil
}

// troca é o plano de uma mudança de localização: o que a janela mostra e o
// que a confirmação grava (RF30).
type troca struct {
	gravar   store.TrocaLocalizacao
	de, para domain.Municipio
	abre     bool
	clientes []string
	saem     map[int64]domain.Feriado // por ID, dos clientes afetados
	entram   map[int64]domain.Feriado
	ficam    map[int64]domain.Feriado
	// novos são os feriados de cada cliente recalculado com a troca, sem os
	// manuais que saem (o "Manter" é aplicado depois).
	novos          map[int64][]domain.Feriado
	saemPorCliente map[int64][]int64
}

// planejar calcula a troca pedida (RN41): clientes cuja localização efetiva
// muda, as associações que saem, entram e ficam.
func (s *LocalizacaoService) planejar(ctx context.Context, st *store.Store, ped PedidoLocalizacao) (troca, error) {
	colab, err := st.LocalizacaoColaborador(ctx)
	if err != nil {
		return troca{}, err
	}
	novoColab := colab
	sel := s.banco.clienteSelecionado()
	t := troca{saem: map[int64]domain.Feriado{}, entram: map[int64]domain.Feriado{}, ficam: map[int64]domain.Feriado{},
		novos: map[int64][]domain.Feriado{}, saemPorCliente: map[int64][]int64{}}
	var cfgSel domain.FeriadosDoCliente
	switch ped.Alvo {
	case alvoColaborador:
		if novoColab, err = st.Municipio(ctx, ped.IBGE); err != nil {
			return troca{}, domain.ErrLocalizacaoInvalida
		}
		t.gravar.Colaborador = novoColab.IBGE
		t.de, t.para = colab, novoColab
	case alvoCliente:
		cfgSel = domain.FeriadosDoCliente{Fonte: domain.FonteFeriadosLocais(ped.Fonte), IncluirFacultativos: ped.IncluirFacultativos}
		if cfgSel.Fonte == domain.FonteCliente {
			if cfgSel.Municipio, err = st.Municipio(ctx, ped.IBGE); err != nil {
				return troca{}, domain.ErrLocalizacaoInvalida
			}
		}
		if err := cfgSel.Validar(); err != nil {
			return troca{}, err
		}
		t.gravar.Cliente, t.gravar.Config = sel, cfgSel
	default:
		return troca{}, domain.ErrLocalizacaoInvalida
	}
	clientes, err := st.Clientes(ctx)
	if err != nil {
		return troca{}, err
	}
	nacionais, err := st.FeriadosNacionais(ctx)
	if err != nil {
		return troca{}, err
	}
	locais, err := st.FeriadosLocais(ctx)
	if err != nil {
		return troca{}, err
	}
	t.gravar.Remover, t.gravar.Associar = map[int64][]int64{}, map[int64][]int64{}
	for _, c := range clientes {
		cfgAntes, err := st.FeriadosDoCliente(ctx, c.ID)
		if err != nil {
			return troca{}, err
		}
		cfgDepois := cfgAntes
		if ped.Alvo == alvoCliente && c.ID == sel {
			cfgDepois = cfgSel
			t.de, t.para = cfgAntes.Efetiva(colab), cfgSel.Efetiva(colab)
		}
		antes, depois := cfgAntes.Efetiva(colab), cfgDepois.Efetiva(novoColab)
		mudaFacultativo := cfgAntes.IncluirFacultativos != cfgDepois.IncluirFacultativos
		if antes.IBGE == depois.IBGE && !mudaFacultativo {
			continue
		}
		ativos, err := st.FeriadosLocaisDoCliente(ctx, c.ID)
		if err != nil {
			return troca{}, err
		}
		var mantidos []domain.Feriado
		if antes.IBGE != depois.IBGE {
			t.clientes = append(t.clientes, c.Nome)
			if antes.IBGE != 0 {
				t.abre = true
			}
			excluidos, err := st.ExcluidosNoCliente(ctx, c.ID)
			if err != nil {
				return troca{}, err
			}
			for _, f := range ativos {
				if f.Da(depois) {
					t.ficam[f.ID] = f
					mantidos = append(mantidos, f)
					continue
				}
				t.saem[f.ID] = f
				t.saemPorCliente[c.ID] = append(t.saemPorCliente[c.ID], f.ID)
			}
			for _, f := range locais {
				if f.Origem == domain.OrigemReferencia && !f.Excluido && f.Da(depois) && !excluidos[f.ID] &&
					!slices.ContainsFunc(ativos, func(a domain.Feriado) bool { return a.ID == f.ID }) {
					t.entram[f.ID] = f
					t.gravar.Associar[c.ID] = append(t.gravar.Associar[c.ID], f.ID)
					mantidos = append(mantidos, f)
				}
			}
		} else {
			mantidos = ativos
		}
		lista := append(slices.Clone(nacionais), mantidos...)
		t.novos[c.ID] = slices.DeleteFunc(lista, func(f domain.Feriado) bool {
			return f.Excluido || (f.Facultativo && !cfgDepois.IncluirFacultativos)
		})
	}
	return t, nil
}

// comManter fecha a troca com os manuais marcados "Manter" (RF30): eles
// ficam associados e continuam preenchendo; os de referência saem sempre.
func (t troca) comManter(manter []int64) (store.TrocaLocalizacao, map[int64][]domain.Feriado) {
	novos := map[int64][]domain.Feriado{}
	for c, lista := range t.novos {
		novos[c] = slices.Clone(lista)
	}
	g := t.gravar
	for c, ids := range t.saemPorCliente {
		for _, id := range ids {
			f := t.saem[id]
			if f.Origem == domain.OrigemManual && slices.Contains(manter, id) {
				if novos[c] != nil {
					novos[c] = append(novos[c], f)
				}
				continue
			}
			g.Remover[c] = append(g.Remover[c], id)
		}
	}
	return g, novos
}

// mudancas calcula o preenchimento com a troca (RN33, RN42).
func (s *LocalizacaoService) mudancas(ctx context.Context, st *store.Store, novos map[int64][]domain.Feriado) ([]domain.Lancamento, domain.ResultadoPreenchimento, error) {
	return s.p.calcular(ctx, st, func(v vigencia) vigencia {
		for c, lista := range novos {
			v.feriados[c] = lista
		}
		return v
	})
}

// PreverLocalizacao monta a janela de diferenças do pedido no ano (do
// corrente em diante, RN42), sem gravar (RF30).
func (s *LocalizacaoService) PreverLocalizacao(ctx context.Context, ped PedidoLocalizacao, ano int) (DiferencasLocalizacao, error) {
	st, err := s.banco.global()
	if err != nil {
		return DiferencasLocalizacao{}, err
	}
	atual := s.agora().Year()
	ano = max(ano, atual)
	avisos, err := s.prepararDestino(ctx, st, ped, ano)
	if err != nil {
		return DiferencasLocalizacao{}, err
	}
	t, err := s.planejar(ctx, st, ped)
	if err != nil {
		return DiferencasLocalizacao{}, err
	}
	_, novos := t.comManter(nil)
	_, r, err := s.mudancas(ctx, st, novos)
	if err != nil {
		return DiferencasLocalizacao{}, err
	}
	nomes := novosNomes(st)
	d := DiferencasLocalizacao{
		Abre: t.abre, De: t.de.Rotulo(), Para: t.para.Rotulo(), Ano: ano, AnoAtual: atual,
		Saem:     diferencasNoAno(ctx, nomes, t.saem, ano),
		Entram:   diferencasNoAno(ctx, nomes, t.entram, ano),
		Ficam:    diferencasNoAno(ctx, nomes, t.ficam, ano),
		Clientes: t.clientes, Limpos: r.Limpos, Preenchidos: r.Preenchidos, Avisos: avisos,
	}
	if d.Clientes == nil {
		d.Clientes = []string{}
	}
	return d, nil
}

// SalvarLocalizacao grava o pedido e aplica a diferença com os manuais
// marcados em manter (RF30), numa transação com o preenchimento (RN33).
func (s *LocalizacaoService) SalvarLocalizacao(ctx context.Context, ped PedidoLocalizacao, manter []int64) (ResultadoFeriados, error) {
	st, err := s.banco.global()
	if err != nil {
		return ResultadoFeriados{}, err
	}
	desde := time.Date(s.agora().Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	if destino, err := st.Municipio(ctx, ped.IBGE); err == nil {
		if _, err := st.MaterializarReferencias(ctx, destino, nil, desde); err != nil {
			return ResultadoFeriados{}, err
		}
	}
	t, err := s.planejar(ctx, st, ped)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	gravar, novos := t.comManter(manter)
	mudancas, r, err := s.mudancas(ctx, st, novos)
	if err != nil {
		return ResultadoFeriados{}, err
	}
	gravar.Mudancas = mudancas
	if err := st.TrocarLocalizacao(ctx, gravar); err != nil {
		return ResultadoFeriados{}, err
	}
	if s.carga != nil {
		s.carga.EmSegundoPlano() // os outros anos em aberto (RN35)
	}
	return resultadoTela(r), nil
}

func diferencasNoAno(ctx context.Context, nomes *nomesLocais, feriados map[int64]domain.Feriado, ano int) []FeriadoDiferenca {
	lista := []FeriadoDiferenca{}
	for _, f := range feriados {
		if data, ok := noAno(f, ano); ok {
			lista = append(lista, FeriadoDiferenca{ID: f.ID, Data: data.Format(domain.FormatoData), Motivo: f.Motivo,
				Abrangencia: string(f.Abrangencia), Origem: string(f.Origem), Local: nomes.de(ctx, f)})
		}
	}
	slices.SortFunc(lista, func(a, b FeriadoDiferenca) int {
		if c := compararTexto(a.Data, b.Data); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	return lista
}

// nomesLocais mostra onde vale o feriado local: a UF (estadual) ou
// "Cidade/UF" (municipal), com os nomes da lista do IBGE em cache.
type nomesLocais struct {
	st    *store.Store
	cache map[int]string
}

func novosNomes(st *store.Store) *nomesLocais { return &nomesLocais{st: st, cache: map[int]string{}} }

func (n *nomesLocais) de(ctx context.Context, f domain.Feriado) string {
	if f.Abrangencia != domain.AbrangenciaMunicipal {
		return f.UF
	}
	if nome, ok := n.cache[f.IBGE]; ok {
		return nome
	}
	nome := fmt.Sprintf("%d/%s", f.IBGE, f.UF)
	if m, err := n.st.Municipio(ctx, f.IBGE); err == nil {
		nome = m.Rotulo()
	}
	n.cache[f.IBGE] = nome
	return nome
}
