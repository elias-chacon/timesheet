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
	Existe      bool   `json:"existe"`      // período já está no banco: pergunta se substitui (RN09)
	Ignorada    string `json:"ignorada"`    // por que a aba fica de fora; vazio = importável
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
	Importadas        int      `json:"importadas"`
	Substituidas      int      `json:"substituidas"`
	Mantidas          int      `json:"mantidas"` // já existiam e não foram substituídas
	ProjetosIncluidos []string `json:"projetosIncluidos"`
	PadraoDe          string   `json:"padraoDe"`
	PlanilhaID        int64    `json:"planilhaId"` // a mais recente importada, para a tela mostrar
	Aviso             string   `json:"aviso"`      // o que não pôde ser aplicado (lista, padrão)
}

// ImportacaoService importa um xlsx existente para o banco (RF12, RN09):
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
		resumo := AbaAnalisada{Titulo: a.Nome, Ignorada: a.Ignorada}
		if a.Ignorada == "" {
			resumo.Linhas = len(a.Lancamentos) - a.Completados
			resumo.Completados = a.Completados
			resumo.Existe = existentes[a.Planilha.Inicio]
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

// Importar grava as abas da última análise numa transação (RF12). Período já
// existente só é substituído se estiver em substituir (RN09); os demais ficam.
// A lista de Projetos/Sistemas ganha os nomes novos e, com o padrão ainda
// vazio, o cabeçalho da aba mais recente vira o padrão.
func (s *ImportacaoService) Importar(ctx context.Context, substituir []string) (ResultadoImportacao, error) {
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
		if existentes[a.Planilha.Inicio] {
			if !slices.Contains(substituir, a.Nome) {
				r.Mantidas++
				continue
			}
			r.Substituidas++
		}
		gravar = append(gravar, a)
		imp.Planilhas = append(imp.Planilhas, store.PlanilhaImportada{Planilha: a.Planilha, Lancamentos: a.Lancamentos, Logo: logoValida(a.Logo)})
	}
	r.Importadas = len(imp.Planilhas)
	if r.Importadas == 0 {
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

func periodosExistentes(ctx context.Context, st *store.Store) (map[time.Time]bool, error) {
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return nil, err
	}
	existe := map[time.Time]bool{}
	for _, p := range planilhas {
		existe[p.Inicio] = true
	}
	return existe, nil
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
