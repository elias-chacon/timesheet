package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
	"github.com/elias-chacon/timesheet/internal/xlsx"
)

// VariavelArquivoImportacaoE2E faz o "Importar xlsx" usar esse arquivo sem
// abrir o diálogo do sistema, que o Playwright não alcança (DT-14). Só para o e2e.
const VariavelArquivoImportacaoE2E = "TIMESHEET_E2E_IMPORT_FILE"

// motivoPeriodoRepetido: aba com o mesmo período de uma aba anterior do arquivo.
const motivoPeriodoRepetido = "período repetido no arquivo: vale a primeira aba"

// maxBytesImportacao limita o xlsx lido (a planilha de 11 abas tem ~100 KB).
const maxBytesImportacao = 20 << 20

var (
	// ErrSemAnalise indica Importar sem um arquivo analisado antes.
	ErrSemAnalise = errors.New("escolha o arquivo de novo: a análise da importação não está mais disponível")
	// ErrArquivoGrande indica xlsx acima de maxBytesImportacao.
	ErrArquivoGrande = fmt.Errorf("arquivo maior que %d MB", maxBytesImportacao>>20)
)

// AbrirArquivo pergunta qual arquivo ler; "" = cancelado.
type AbrirArquivo func() (string, error)

// EscolhaDeImportacao devolve o diálogo; no e2e (variável com o arquivo), usa direto o arquivo.
func EscolhaDeImportacao(getenv func(string) string, dialogo AbrirArquivo) AbrirArquivo {
	if arquivo := getenv(VariavelArquivoImportacaoE2E); arquivo != "" {
		return func() (string, error) { return arquivo, nil }
	}
	return dialogo
}

// AbaAnalisada resume uma aba do arquivo para a tela de confirmação.
type AbaAnalisada struct {
	Titulo      string `json:"titulo"`
	Linhas      int    `json:"linhas"`      // linhas da aba que entram
	Descartadas int    `json:"descartadas"` // linhas fora do período ou sem data (RN09)
	Completados int    `json:"completados"` // dias do período sem linha na aba, incluídos vazios
	Ignorada    string `json:"ignorada"`    // por que a aba fica de fora; vazio = importável

	// Período que já está no banco: comparação dia a dia com o app (RN26).
	Existe    bool          `json:"existe"`
	Iguais    int           `json:"iguais"`    // dias iguais: nada muda
	SoNoApp   int           `json:"soNoApp"`   // preenchidos só no app: ficam
	DoXlsx    int           `json:"doXlsx"`    // vazios no app: recebem a aba sem perguntar
	Conflitos []ConflitoDia `json:"conflitos"` // preenchidos nos dois e diferentes: o usuário escolhe
}

// ConflitoDia mostra as linhas preenchidas de um dia no app e na aba (RN26).
type ConflitoDia struct {
	Data string        `json:"data"` // aaaa-mm-dd
	App  []LinhaResumo `json:"app"`
	Xlsx []LinhaResumo `json:"xlsx"`
}

// LinhaResumo: campos digitados de uma linha, para comparar na tela.
type LinhaResumo struct {
	Ajuste         string `json:"ajuste"`
	ProjetoSistema string `json:"projetoSistema"`
	Ticket         string `json:"ticket"`
	ElementoPEP    string `json:"elementoPep"`
	Atividade      string `json:"atividade"`
	Tarefa         string `json:"tarefa"`
}

// EscolhaImportacao: dias em conflito de uma aba em que o usuário quer a aba (RN26).
type EscolhaImportacao struct {
	Aba        string   `json:"aba"`
	DiasDoXlsx []string `json:"diasDoXlsx"` // aaaa-mm-dd; os demais conflitos ficam com o app
}

// AnaliseImportacao é o que o arquivo traz, antes de gravar (RF12, RN09).
type AnaliseImportacao struct {
	Cancelado     bool                `json:"cancelado"`
	Arquivo       string              `json:"arquivo"`
	Abas          []AbaAnalisada      `json:"abas"`
	Ocorrencias   []domain.Ocorrencia `json:"ocorrencias"`
	ProjetosNovos []string            `json:"projetosNovos"` // entram na lista de Projetos/Sistemas
	PadraoDe      string              `json:"padraoDe"`      // aba que preenche o padrão vazio; "" = padrão fica
}

// ResultadoImportacao diz o que foi gravado.
type ResultadoImportacao struct {
	Importadas        int      `json:"importadas"` // planilhas novas
	Mescladas         int      `json:"mescladas"`  // períodos existentes com dias trocados pela aba (RN26)
	DiasDoXlsx        int      `json:"diasDoXlsx"` // total de dias trocados nesses períodos
	Mantidas          int      `json:"mantidas"`   // já existiam e nada mudou
	ProjetosIncluidos []string `json:"projetosIncluidos"`
	PadraoDe          string   `json:"padraoDe"`
	PlanilhaID        int64    `json:"planilhaId"` // a mais recente importada, para a tela mostrar
	Aviso             string   `json:"aviso"`      // o que não pôde ser aplicado (lista, padrão)
}

// ImportacaoService importa um xlsx existente para o banco (RF12, RN09, RN26):
// AnalisarImportacao lê e mostra o que entra; Importar grava o que o usuário confirmou.
type ImportacaoService struct {
	banco *Banco
	abrir AbrirArquivo
	agora func() time.Time

	mu       sync.Mutex
	pendente *pendencia
}

// pendencia é a última análise, guardada até o usuário confirmar.
type pendencia struct {
	arquivo string
	abas    []domain.AbaPreparada
}

// NewImportacaoService cria o serviço; produção passa o diálogo "Abrir" do Wails.
func NewImportacaoService(banco *Banco, abrir AbrirArquivo, agora func() time.Time) *ImportacaoService {
	return &ImportacaoService{banco: banco, abrir: abrir, agora: agora}
}

// AnalisarImportacao pergunta o arquivo, lê as abas e aplica a RN09 sem gravar.
func (s *ImportacaoService) AnalisarImportacao(ctx context.Context) (AnaliseImportacao, error) {
	caminho, err := s.abrir()
	if err != nil {
		return AnaliseImportacao{}, err
	}
	if caminho == "" {
		return AnaliseImportacao{Cancelado: true}, nil
	}
	st, err := s.banco.store()
	if err != nil {
		return AnaliseImportacao{}, err
	}
	abasLidas, err := lerXlsx(caminho)
	if err != nil {
		return AnaliseImportacao{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return AnaliseImportacao{}, err
	}
	existentes, err := periodosExistentes(ctx, st)
	if err != nil {
		return AnaliseImportacao{}, err
	}
	projetos, err := st.ProjetosSistemas(ctx)
	if err != nil {
		return AnaliseImportacao{}, err
	}

	r := AnaliseImportacao{Arquivo: filepath.Base(caminho), Abas: []AbaAnalisada{}, Ocorrencias: []domain.Ocorrencia{}}
	var preparadas []domain.AbaPreparada
	noArquivo := map[time.Time]bool{}
	for _, lida := range abasLidas {
		a := domain.PrepararAba(lida, padrao.JornadaMin, s.agora())
		// Duas abas do mesmo período: na transação a segunda apagaria a primeira
		// sem aviso; fica a primeira (a mais acima no arquivo) e a outra é listada.
		if a.Ignorada == "" && noArquivo[a.Planilha.Inicio] {
			a.Ignorada = motivoPeriodoRepetido
		}
		noArquivo[a.Planilha.Inicio] = true
		preparadas = append(preparadas, a)
		r.Ocorrencias = append(r.Ocorrencias, a.Ocorrencias...)
		resumo := AbaAnalisada{Titulo: a.Nome, Ignorada: a.Ignorada, Conflitos: []ConflitoDia{}}
		if a.Ignorada == "" {
			resumo.Linhas = len(a.Lancamentos) - a.Completados
			resumo.Completados = a.Completados
			if id, existe := existentes[a.Planilha.Inicio]; existe {
				m, err := mesclaDoBanco(ctx, st, id, a)
				if err != nil {
					return AnaliseImportacao{}, err
				}
				resumo.Existe, resumo.Iguais, resumo.SoNoApp, resumo.DoXlsx = true, m.Iguais, m.SoNoApp, len(m.DoXlsx)
				for _, c := range m.Conflitos {
					resumo.Conflitos = append(resumo.Conflitos, ConflitoDia{Data: domain.ChaveDoDia(c.Data), App: resumir(c.App), Xlsx: resumir(c.Xlsx)})
				}
			}
		}
		for _, o := range a.Ocorrencias {
			if o.Descartada {
				resumo.Descartadas++
			}
		}
		r.Abas = append(r.Abas, resumo)
	}
	_, r.ProjetosNovos = domain.JuntarProjetos(projetos, projetosDas(preparadas)...)
	if r.ProjetosNovos == nil {
		r.ProjetosNovos = []string{}
	}
	if recente := maisRecente(preparadas); recente != nil && domain.PadraoVazio(padrao) {
		r.PadraoDe = recente.Nome
	}

	s.mu.Lock()
	s.pendente = &pendencia{arquivo: r.Arquivo, abas: preparadas}
	s.mu.Unlock()
	return r, nil
}

// Importar grava as abas da última análise numa transação (RF12). Período novo
// entra inteiro; em período existente entram os dias vazios no app e os
// conflitos escolhidos em escolhas, comparados de novo com o banco agora (RN26).
// A lista de Projetos/Sistemas ganha os nomes novos e, com o padrão ainda
// vazio, o cabeçalho da aba mais recente vira o padrão.
func (s *ImportacaoService) Importar(ctx context.Context, escolhas []EscolhaImportacao) (ResultadoImportacao, error) {
	s.mu.Lock()
	pend := s.pendente
	s.mu.Unlock()
	if pend == nil {
		return ResultadoImportacao{}, ErrSemAnalise
	}
	st, err := s.banco.store()
	if err != nil {
		return ResultadoImportacao{}, err
	}
	existentes, err := periodosExistentes(ctx, st)
	if err != nil {
		return ResultadoImportacao{}, err
	}

	var r ResultadoImportacao
	var gravar []domain.AbaPreparada
	var imp store.Importacao
	for _, a := range pend.abas {
		if a.Ignorada != "" {
			continue
		}
		id, existe := existentes[a.Planilha.Inicio]
		if !existe {
			gravar = append(gravar, a)
			imp.Planilhas = append(imp.Planilhas, store.PlanilhaImportada{Planilha: a.Planilha, Lancamentos: a.Lancamentos, Logo: logoValida(a.Logo)})
			continue
		}
		dias, err := diasEscolhidos(ctx, st, id, a, escolhas)
		if err != nil {
			return ResultadoImportacao{}, err
		}
		if len(dias) == 0 {
			r.Mantidas++
			continue
		}
		r.Mescladas++
		r.DiasDoXlsx += len(dias)
		gravar = append(gravar, a)
		imp.Dias = append(imp.Dias, dias...)
	}
	r.Importadas = len(imp.Planilhas)
	if len(gravar) == 0 {
		return r, nil
	}

	var avisos []string
	if imp.Projetos, r.ProjetosIncluidos, err = listaComNovos(ctx, st, gravar); err != nil {
		avisos = append(avisos, "lista de Projetos/Sistemas não atualizada: "+err.Error())
	}
	if imp.Padrao, err = padraoDaMaisRecente(ctx, st, gravar); err != nil {
		avisos = append(avisos, "padrão da planilha não preenchido: "+err.Error())
	} else if imp.Padrao != nil {
		r.PadraoDe = maisRecente(gravar).Nome
	}

	if err := st.Importar(ctx, imp); err != nil {
		return ResultadoImportacao{}, err
	}
	s.mu.Lock()
	s.pendente = nil
	s.mu.Unlock()

	if r.PlanilhaID, err = idDaMaisRecente(ctx, st, gravar); err != nil {
		return ResultadoImportacao{}, err
	}
	// Período atual ou futuro importado recebe feriados e férias como os
	// criados; os passados ficam como vieram (RN42).
	if g, err := s.banco.global(); err != nil {
		return ResultadoImportacao{}, err
	} else if _, err := (preenchedor{banco: s.banco, agora: s.agora}).aplicar(ctx, g); err != nil {
		avisos = append(avisos, "feriados e férias não aplicados: "+err.Error())
	}
	r.ProjetosIncluidos = append([]string{}, r.ProjetosIncluidos...)
	r.Aviso = strings.Join(avisos, "; ")
	return r, nil
}

// listaComNovos junta à lista de Projetos/Sistemas os nomes das abas gravadas.
// Sem nomes novos devolve nil (store mantém a lista). Erro de validação volta
// como erro para virar aviso: a importação das planilhas segue.
func listaComNovos(ctx context.Context, st *store.Store, gravar []domain.AbaPreparada) ([]string, []string, error) {
	atual, err := st.ProjetosSistemas(ctx)
	if err != nil {
		return nil, nil, err
	}
	lista, novos := domain.JuntarProjetos(atual, projetosDas(gravar)...)
	if len(novos) == 0 {
		return nil, nil, nil
	}
	pronta, err := domain.PrepararProjetosSistemas(lista)
	if err != nil {
		return nil, nil, err
	}
	return pronta, novos, nil
}

// padraoDaMaisRecente preenche o padrão ainda vazio com cabeçalho, coluna
// inicial e logo da aba mais recente gravada; padrão já configurado → nil (fica).
func padraoDaMaisRecente(ctx context.Context, st *store.Store, gravar []domain.AbaPreparada) (*domain.Padrao, error) {
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return nil, err
	}
	recente := maisRecente(gravar)
	if recente == nil || !domain.PadraoVazio(padrao) {
		return nil, nil
	}
	padrao.Cabecalho = recente.Planilha.Cabecalho
	padrao.ColunaInicial = recente.Planilha.ColunaInicial
	if logo := logoValida(recente.Logo); logo != nil {
		padrao.Logo = logo
	}
	pronto, err := domain.PrepararPadrao(padrao)
	if err != nil {
		return nil, err
	}
	return &pronto, nil
}

func lerXlsx(caminho string) ([]domain.AbaImportada, error) {
	arquivo, err := os.Open(caminho)
	if err != nil {
		return nil, err
	}
	defer arquivo.Close()
	conteudo, err := io.ReadAll(io.LimitReader(arquivo, maxBytesImportacao+1))
	if err != nil {
		return nil, err
	}
	if len(conteudo) > maxBytesImportacao {
		return nil, ErrArquivoGrande
	}
	return xlsx.Ler(bytes.NewReader(conteudo))
}

// periodosExistentes: início do período → id da planilha no banco.
func periodosExistentes(ctx context.Context, st *store.Store) (map[time.Time]int64, error) {
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return nil, err
	}
	existe := map[time.Time]int64{}
	for _, p := range planilhas {
		existe[p.Inicio] = p.ID
	}
	return existe, nil
}

// mesclaDoBanco compara a aba com as linhas que a planilha tem agora (RN26).
func mesclaDoBanco(ctx context.Context, st *store.Store, planilhaID int64, a domain.AbaPreparada) (domain.Mescla, error) {
	doApp, err := st.Lancamentos(ctx, planilhaID)
	if err != nil {
		return domain.Mescla{}, err
	}
	return domain.MesclarDias(doApp, a.Lancamentos), nil
}

// diasEscolhidos: dias do período existente que recebem a aba — os vazios no
// app sempre, os em conflito só se o usuário escolheu a aba (RN26).
func diasEscolhidos(ctx context.Context, st *store.Store, planilhaID int64, a domain.AbaPreparada, escolhas []EscolhaImportacao) ([]store.DiaImportado, error) {
	m, err := mesclaDoBanco(ctx, st, planilhaID, a)
	if err != nil {
		return nil, err
	}
	var querXlsx []string
	for _, e := range escolhas {
		if e.Aba == a.Nome {
			querXlsx = append(querXlsx, e.DiasDoXlsx...)
		}
	}
	var dias []store.DiaImportado
	for _, d := range m.DoXlsx {
		dias = append(dias, store.DiaImportado{PlanilhaID: planilhaID, Lancamentos: d.Xlsx})
	}
	for _, d := range m.Conflitos {
		if slices.Contains(querXlsx, domain.ChaveDoDia(d.Data)) {
			dias = append(dias, store.DiaImportado{PlanilhaID: planilhaID, Lancamentos: d.Xlsx})
		}
	}
	return dias, nil
}

// resumir: só as linhas preenchidas, com os campos que o usuário compara.
func resumir(linhas []domain.Lancamento) []LinhaResumo {
	r := []LinhaResumo{}
	for _, l := range linhas {
		if !domain.LinhaVazia(l) {
			r = append(r, LinhaResumo{Ajuste: l.Ajuste, ProjetoSistema: l.ProjetoSistema, Ticket: l.Ticket, ElementoPEP: l.ElementoPEP, Atividade: l.Atividade, Tarefa: l.Tarefa})
		}
	}
	return r
}

// projetosDas: listas das abas importáveis, na ordem do arquivo.
func projetosDas(abas []domain.AbaPreparada) [][]string {
	var listas [][]string
	for _, a := range abas {
		if a.Ignorada == "" {
			listas = append(listas, a.Projetos)
		}
	}
	return listas
}

// maisRecente: a aba importável de período mais recente; nil se nenhuma.
func maisRecente(abas []domain.AbaPreparada) *domain.AbaPreparada {
	var r *domain.AbaPreparada
	for i := range abas {
		a := &abas[i]
		if a.Ignorada == "" && (r == nil || a.Planilha.Inicio.After(r.Planilha.Inicio)) {
			r = a
		}
	}
	return r
}

func idDaMaisRecente(ctx context.Context, st *store.Store, gravadas []domain.AbaPreparada) (int64, error) {
	recente := maisRecente(gravadas)
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return 0, err
	}
	for _, p := range planilhas {
		if p.Inicio.Equal(recente.Planilha.Inicio) {
			return p.ID, nil
		}
	}
	return 0, store.ErrNaoEncontrado
}

// logoValida: só PNG ou JPG até 2 MB entram (como no Padrão); senão a planilha fica sem logo.
func logoValida(l *domain.Logo) *domain.Logo {
	if l == nil {
		return nil
	}
	mime, err := domain.TipoDaLogo(l.Conteudo)
	if err != nil {
		return nil
	}
	return &domain.Logo{Conteudo: l.Conteudo, Mime: mime}
}
