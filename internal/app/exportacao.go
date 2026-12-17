package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/store"
	"github.com/elias-chacon/timesheet/internal/xlsx"
)

// VariavelDirExportacaoE2E grava a exportação nessa pasta sem abrir o diálogo
// "Salvar como", que o Playwright não alcança (DT-14). Só para o e2e.
const VariavelDirExportacaoE2E = "TIMESHEET_E2E_EXPORT_DIR"

// ErrArquivoEmUso indica que o xlsx de destino está aberto em outro programa.
var ErrArquivoEmUso = errors.New("o arquivo está aberto em outro programa (feche no Excel e exporte de novo)")

// EscolherArquivo pergunta onde gravar, sugerindo nome e pasta; "" = cancelado.
type EscolherArquivo func(nome, dir string) (string, error)

// MostrarArquivo abre o gerenciador de arquivos com o arquivo selecionado.
type MostrarArquivo func(caminho string) error

// ResultadoExportacao diz onde a planilha foi gravada.
type ResultadoExportacao struct {
	Cancelado bool           `json:"cancelado"`
	Caminho   string         `json:"caminho"`
	Arquivo   string         `json:"arquivo"` // só o nome, para o aviso
	Envio     ResultadoEnvio `json:"envio"`
}

// ExportacaoService grava o xlsx do período (RF09, RN08).
type ExportacaoService struct {
	banco      *Banco
	escolher   EscolherArquivo
	mostrar    MostrarArquivo
	computador func() (string, error)
	documentos func() string
	agora      func() time.Time
	envio      *estadoEnvio // nil = sem envio por e-mail (ComEnvio)
}

// NewExportacaoService cria o serviço; produção passa o diálogo do Wails,
// o gerenciador de arquivos, os.Hostname e time.Now.
func NewExportacaoService(banco *Banco, escolher EscolherArquivo, mostrar MostrarArquivo, computador func() (string, error), agora func() time.Time) *ExportacaoService {
	return &ExportacaoService{banco: banco, escolher: escolher, mostrar: mostrar, computador: computador, documentos: pastaDocumentos, agora: agora}
}

// EscolhaDeArquivo devolve o diálogo; no e2e (variável com pasta), grava direto nela.
func EscolhaDeArquivo(getenv func(string) string, dialogo EscolherArquivo) EscolherArquivo {
	dir := getenv(VariavelDirExportacaoE2E)
	if dir == "" {
		return dialogo
	}
	return func(nome, _ string) (string, error) { return filepath.Join(dir, nome), nil }
}

// OpcaoExportacao é o modal "Exportar xlsx" (RF27): a escolha gravada do
// cliente, as abas que vão se ela estiver marcada (a aberta primeiro) e a
// seção Enviar por e-mail (RF36).
type OpcaoExportacao struct {
	ExportarAno bool       `json:"exportarAno"`
	Abas        []string   `json:"abas"`
	Envio       OpcaoEnvio `json:"envio"`
}

// OpcaoExportacao devolve a escolha gravada e as abas do ano da planilha (RN36).
func (s *ExportacaoService) OpcaoExportacao(ctx context.Context, planilhaID int64) (OpcaoExportacao, error) {
	st, err := s.banco.store()
	if err != nil {
		return OpcaoExportacao{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return OpcaoExportacao{}, err
	}
	abas, err := s.abas(ctx, st, planilhaID, true)
	if err != nil {
		return OpcaoExportacao{}, err
	}
	o := OpcaoExportacao{ExportarAno: padrao.ExportarAno, Abas: make([]string, 0, len(abas))}
	for _, p := range abas {
		o.Abas = append(o.Abas, p.Titulo)
	}
	o.Envio, err = s.opcaoEnvio(ctx, st, abas[0])
	return o, err
}

// abas devolve a planilha e, com ano, as anteriores do mesmo ano (RN36).
func (s *ExportacaoService) abas(ctx context.Context, st *store.Store, planilhaID int64, ano bool) ([]domain.Planilha, error) {
	p, err := st.Planilha(ctx, planilhaID)
	if err != nil {
		return nil, err
	}
	if !ano {
		return []domain.Planilha{p}, nil
	}
	todas, err := st.Planilhas(ctx)
	if err != nil {
		return nil, err
	}
	return domain.AbasDoAno(todas, p), nil
}

// ExportarPlanilha grava a escolha do modal (RF27) e exporta: pergunta onde
// gravar (último diretório lembrado, nome da RN08/RN30 do período aberto) e
// grava o xlsx da planilha ou, com ano, das abas do ano (RN36). Cancelar não é erro.
// Com destinatarioID, envia ou abre o e-mail com o xlsx (RF36); falha do
// e-mail vem em Envio.Erro, com o xlsx já gravado (RF37).
func (s *ExportacaoService) ExportarPlanilha(ctx context.Context, planilhaID int64, ano bool, destinatarioID int64) (ResultadoExportacao, error) {
	st, err := s.banco.store()
	if err != nil {
		return ResultadoExportacao{}, err
	}
	if _, err := st.Planilha(ctx, planilhaID); err != nil {
		return ResultadoExportacao{}, err
	}
	if err := st.SalvarExportarAno(ctx, ano); err != nil {
		return ResultadoExportacao{}, err
	}
	r, conteudo, err := s.exportar(ctx, st, planilhaID, ano)
	if err != nil || r.Cancelado || destinatarioID == 0 {
		return r, err
	}
	p, err := st.Planilha(ctx, planilhaID)
	if err != nil {
		return r, err
	}
	r.Envio = s.enviarEmail(ctx, st, p, destinatarioID, r.Arquivo, conteudo)
	return r, nil
}

// exportar grava o xlsx e devolve também o conteúdo, para o anexo do e-mail.
func (s *ExportacaoService) exportar(ctx context.Context, st *store.Store, planilhaID int64, ano bool) (ResultadoExportacao, []byte, error) {
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return ResultadoExportacao{}, nil, err
	}
	abas, err := s.abas(ctx, st, planilhaID, ano)
	if err != nil {
		return ResultadoExportacao{}, nil, err
	}
	projetos, err := st.ProjetosSistemas(ctx)
	if err != nil {
		return ResultadoExportacao{}, nil, err
	}
	dados := make([]xlsx.Dados, 0, len(abas))
	for _, p := range abas {
		d := xlsx.Dados{Planilha: p, Padrao: padrao, ProjetosSistemas: projetos}
		if d.Lancamentos, err = st.Lancamentos(ctx, p.ID); err != nil {
			return ResultadoExportacao{}, nil, err
		}
		if p.LogoID != 0 {
			logo, err := st.Logo(ctx, p.LogoID)
			if err != nil {
				return ResultadoExportacao{}, nil, err
			}
			d.Logo = &logo
		}
		dados = append(dados, d)
	}
	p := abas[0]
	// Gera antes de perguntar: erro de dados aparece sem o usuário escolher pasta.
	var conteudo bytes.Buffer
	if err := xlsx.Exportar(&conteudo, dados...); err != nil {
		return ResultadoExportacao{}, nil, err
	}

	nome, err := s.nomeDoArquivo(ctx, st.Cliente(), padrao.ModeloArquivo, p)
	if err != nil {
		return ResultadoExportacao{}, nil, err
	}
	dir := padrao.DirExportacao
	if dir == "" {
		dir = s.documentos()
	}
	caminho, err := s.escolher(nome, dir)
	if err != nil {
		return ResultadoExportacao{}, nil, err
	}
	if caminho == "" {
		return ResultadoExportacao{Cancelado: true}, nil, nil
	}
	if !strings.EqualFold(filepath.Ext(caminho), ".xlsx") {
		caminho += ".xlsx"
	}
	if err := gravarArquivo(caminho, conteudo.Bytes()); err != nil {
		return ResultadoExportacao{}, nil, err
	}
	if err := st.SalvarDirExportacao(ctx, filepath.Dir(caminho)); err != nil {
		return ResultadoExportacao{}, nil, err
	}
	return ResultadoExportacao{Caminho: caminho, Arquivo: filepath.Base(caminho)}, conteudo.Bytes(), nil
}

// nomeDoArquivo sugere o nome do xlsx: o modelo do cliente (RN30) ou, sem
// modelo, o nome da RN08.
func (s *ExportacaoService) nomeDoArquivo(ctx context.Context, cliente int64, modelo string, p domain.Planilha) (string, error) {
	nome, err := s.banco.nomeNoArquivo(ctx, cliente, modelo != "")
	if err != nil {
		return "", err
	}
	computador, _ := s.computador() // sem nome do computador, o arquivo só não o leva
	if modelo == "" {
		return domain.NomeDoArquivo(p, nome, computador), nil
	}
	return domain.NomeDoModelo(modelo, domain.DadosDoNome{Planilha: p, Cliente: nome, Computador: computador})
}

// PreviaDoNome mostra em Configurações o nome que o modelo dá (RN30), com a
// planilha mais recente do cliente ou, sem planilha, a do período de hoje com
// o cabeçalho do padrão. Modelo inválido devolve o motivo.
func (s *ExportacaoService) PreviaDoNome(ctx context.Context, modelo string) (string, error) {
	modelo, err := domain.PrepararModeloArquivo(modelo)
	if err != nil {
		return "", err
	}
	st, err := s.banco.store()
	if err != nil {
		return "", err
	}
	p, _, err := s.planilhaDaPrevia(ctx, st)
	if err != nil {
		return "", err
	}
	return s.nomeDoArquivo(ctx, st.Cliente(), modelo, p)
}

// planilhaDaPrevia é a planilha mais recente do cliente ou, sem planilha, a
// do período de hoje com o cabeçalho do padrão (prévias de RN30 e RN45).
func (s *ExportacaoService) planilhaDaPrevia(ctx context.Context, st *store.Store) (domain.Planilha, domain.Padrao, error) {
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return domain.Planilha{}, domain.Padrao{}, err
	}
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return domain.Planilha{}, domain.Padrao{}, err
	}
	if len(planilhas) > 0 {
		p, err := st.Planilha(ctx, planilhas[0].ID)
		return p, padrao, err
	}
	periodo := domain.PeriodoNoDia(s.agora(), padrao.DiaInicio)
	return domain.Planilha{Inicio: periodo.Inicio, Fim: periodo.Fim, Cabecalho: padrao.Cabecalho}, padrao, nil
}

// PreviaEmail é o e-mail que o modelo dá (RF35, RN45), com o colaborador, o
// cliente selecionado e a planilha da prévia do nome. Campo inválido devolve
// o motivo; o corpo vem limpo, com as imagens como vieram (data:).
type PreviaEmail struct {
	Assunto string `json:"assunto"`
	Corpo   string `json:"corpo"`
}

// PreviaEmail preenche assunto e corpo do modelo em edição (RF35).
func (s *ExportacaoService) PreviaEmail(ctx context.Context, assunto, corpo string) (PreviaEmail, error) {
	st, err := s.banco.store()
	if err != nil {
		return PreviaEmail{}, err
	}
	p, padrao, err := s.planilhaDaPrevia(ctx, st)
	if err != nil {
		return PreviaEmail{}, err
	}
	d, err := s.dadosDoEmail(ctx, st, padrao, p)
	if err != nil {
		return PreviaEmail{}, err
	}
	// Prévia com o principal do cliente (ou o primeiro); sem ninguém, o rótulo.
	d.Destinatario = "Destinatário"
	if lista, err := st.DestinatariosDoCliente(ctx); err != nil {
		return PreviaEmail{}, err
	} else if len(lista) > 0 {
		d.Destinatario = lista[0].Nome
	}
	a, err := domain.PreencherEmail(strings.Join(strings.Fields(assunto), " "), d, false)
	if err != nil {
		return PreviaEmail{}, fmt.Errorf("assunto: %w", err)
	}
	c, err := domain.PreencherEmail(domain.LimparHTMLEmail(corpo), d, true)
	if err != nil {
		return PreviaEmail{}, fmt.Errorf("corpo: %w", err)
	}
	return PreviaEmail{Assunto: a, Corpo: c}, nil
}

// dadosDoEmail junta os valores dos campos do e-mail da planilha p (RN45).
func (s *ExportacaoService) dadosDoEmail(ctx context.Context, st *store.Store, padrao domain.Padrao, p domain.Planilha) (domain.DadosDoEmail, error) {
	colaborador, err := st.Colaborador(ctx)
	if err != nil {
		return domain.DadosDoEmail{}, err
	}
	arquivo, err := s.nomeDoArquivo(ctx, st.Cliente(), padrao.ModeloArquivo, p)
	if err != nil {
		return domain.DadosDoEmail{}, err
	}
	cliente, err := s.banco.nomeNoArquivo(ctx, st.Cliente(), true)
	if err != nil {
		return domain.DadosDoEmail{}, err
	}
	return domain.DadosDoEmail{Colaborador: colaborador.Nome, Arquivo: arquivo, Cliente: cliente, Inicio: p.Inicio, Fim: p.Fim}, nil
}

// ExportarUltimoFechado é o "Exportar xlsx" da bandeja (RF16, P18): exporta
// o período de fim mais recente antes de hoje, com a escolha gravada (RN36).
func (s *ExportacaoService) ExportarUltimoFechado(ctx context.Context) (ResultadoExportacao, error) {
	st, err := s.banco.store()
	if err != nil {
		return ResultadoExportacao{}, err
	}
	planilhas, err := st.Planilhas(ctx)
	if err != nil {
		return ResultadoExportacao{}, err
	}
	p, err := domain.UltimoPeriodoFechado(planilhas, s.agora())
	if err != nil {
		return ResultadoExportacao{}, err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return ResultadoExportacao{}, err
	}
	r, _, err := s.exportar(ctx, st, p.ID, padrao.ExportarAno) // a bandeja nunca envia (RN48)
	return r, err
}

// MostrarNaPasta abre o gerenciador de arquivos com o xlsx exportado selecionado.
func (s *ExportacaoService) MostrarNaPasta(caminho string) error {
	if _, err := os.Stat(caminho); err != nil {
		return fmt.Errorf("arquivo não encontrado: %s", caminho)
	}
	return s.mostrar(caminho)
}

// gravarArquivo grava num temporário da mesma pasta e troca no fim, para não
// deixar xlsx pela metade; destino aberto no Excel vira ErrArquivoEmUso.
func gravarArquivo(caminho string, conteudo []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(caminho), ".timesheet-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(conteudo); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), caminho); err != nil {
		if errors.Is(err, os.ErrPermission) || strings.Contains(strings.ToLower(err.Error()), "used by another process") {
			return ErrArquivoEmUso
		}
		return err
	}
	return nil
}

func pastaDocumentos() string {
	casa, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(casa, "Documents")
}
