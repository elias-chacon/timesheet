package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/xlsx/amostra"
)

// arquivoAmostra grava o xlsx de amostra numa pasta temporária.
func arquivoAmostra(t *testing.T) string {
	t.Helper()
	caminho := filepath.Join(t.TempDir(), "timesheet antigo.xlsx")
	f, err := os.Create(caminho)
	if err != nil {
		t.Fatal(err)
	}
	if err := amostra.Gravar(f); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return caminho
}

func novaImportacao(t *testing.T, caminho string) (*ImportacaoService, *PlanilhaService, *Banco) {
	t.Helper()
	planilhas, banco := novoServico(t)
	return NewImportacaoService(banco, func() (string, error) { return caminho, nil }, agoraTeste), planilhas, banco
}

func TestImportarAmostra(t *testing.T) {
	ctx := context.Background()
	s, planilhas, banco := novaImportacao(t, arquivoAmostra(t))
	// Período da aba nova já existe no banco (criado pelo app): pergunta (RN09).
	if _, err := planilhas.NovaPlanilha(ctx); err != nil {
		t.Fatal(err)
	}

	a, err := s.AnalisarImportacao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if a.Cancelado || a.Arquivo != "timesheet antigo.xlsx" || len(a.Abas) != 3 {
		t.Fatalf("análise = %+v", a)
	}
	nova, antiga, resumo := a.Abas[0], a.Abas[1], a.Abas[2]
	if nova.Titulo != amostra.AbaNova || !nova.Existe || nova.Linhas != 32 || nova.Descartadas != 2 || nova.Completados != 0 {
		t.Errorf("aba nova = %+v", nova)
	}
	if antiga.Existe || antiga.Linhas != 28 || antiga.Descartadas != 1 || antiga.Ignorada != "" {
		t.Errorf("aba antiga = %+v", antiga)
	}
	if resumo.Ignorada == "" || resumo.Linhas != 0 {
		t.Errorf("resumo = %+v", resumo)
	}
	if len(a.Ocorrencias) != 3 || a.Ocorrencias[0].Data != "16/11/2026" || a.Ocorrencias[2].Data != "15/03/2025" ||
		a.Ocorrencias[2].Motivo != domain.MotivoForaDoPeriodo {
		t.Errorf("ocorrências = %+v", a.Ocorrencias)
	}
	if !slices.Equal(a.ProjetosNovos, amostra.Projetos) || a.PadraoDe != amostra.AbaNova {
		t.Errorf("projetos/padrão = %v %q", a.ProjetosNovos, a.PadraoDe)
	}

	// Sem substituir: a do app fica; só a antiga entra.
	r, err := s.Importar(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Importadas != 1 || r.Substituidas != 0 || r.Mantidas != 1 || r.PadraoDe != amostra.AbaAntiga || r.Aviso != "" {
		t.Errorf("resultado = %+v", r)
	}
	if len(r.ProjetosIncluidos) != 0 {
		t.Errorf("aba antiga não tem lista: %v", r.ProjetosIncluidos)
	}
	lista, _ := planilhas.Planilhas(ctx)
	if len(lista) != 2 || lista[1].Titulo != amostra.AbaAntiga {
		t.Fatalf("planilhas = %+v", lista)
	}
	if r.PlanilhaID != lista[1].ID {
		t.Errorf("planilhaId = %d", r.PlanilhaID)
	}
	if _, err := s.Importar(ctx, nil); !errors.Is(err, ErrSemAnalise) {
		t.Errorf("sem análise = %v", err)
	}

	// De novo, substituindo a nova: linhas do arquivo, lista e padrão já preenchido ficam.
	if _, err := s.AnalisarImportacao(ctx); err != nil {
		t.Fatal(err)
	}
	r, err = s.Importar(ctx, []string{amostra.AbaNova, amostra.AbaAntiga})
	if err != nil {
		t.Fatal(err)
	}
	if r.Importadas != 2 || r.Substituidas != 2 || r.Mantidas != 0 || r.PadraoDe != "" || !slices.Equal(r.ProjetosIncluidos, amostra.Projetos) {
		t.Errorf("substituindo = %+v", r)
	}
	lista, _ = planilhas.Planilhas(ctx)
	if r.PlanilhaID != lista[0].ID {
		t.Errorf("mais recente = %+v (id %d)", lista[0], r.PlanilhaID)
	}
	painel := painelDe(t, planilhas, lista[0].ID)
	if painel.Cabecalho.Colaborador != amostra.Colaborador || painel.Logo == "" {
		t.Errorf("cabeçalho da aba = %+v, logo %v", painel.Cabecalho, painel.Logo != "")
	}
	if len(painel.Linhas) != 32 || painel.Linhas[4].Ticket != "123456" || painel.Linhas[4].Ajuste != "+1h" {
		t.Errorf("linhas = %d, 20/10 = %+v", len(painel.Linhas), painel.Linhas[4])
	}
	st, _ := banco.store()
	padrao, _ := st.Padrao(ctx)
	if padrao.Colaborador != amostra.Colaborador || padrao.Logo != nil {
		t.Errorf("padrão (da aba antiga, sem logo) = %+v", padrao)
	}
	if nomes, _ := st.ProjetosSistemas(ctx); !slices.Equal(nomes, amostra.Projetos) {
		t.Errorf("lista = %v", nomes)
	}
}

func TestImportacaoCanceladaEErros(t *testing.T) {
	ctx := context.Background()
	s, _, _ := novaImportacao(t, "")
	if a, err := s.AnalisarImportacao(ctx); err != nil || !a.Cancelado {
		t.Errorf("cancelado = %+v, %v", a, err)
	}

	ruim := filepath.Join(t.TempDir(), "texto.xlsx")
	_ = os.WriteFile(ruim, []byte("não é xlsx"), 0o600)
	s, _, _ = novaImportacao(t, ruim)
	if _, err := s.AnalisarImportacao(ctx); err == nil || !strings.Contains(err.Error(), "não é uma planilha xlsx") {
		t.Errorf("não xlsx = %v", err)
	}
	s, _, _ = novaImportacao(t, filepath.Join(t.TempDir(), "sumiu.xlsx"))
	if _, err := s.AnalisarImportacao(ctx); err == nil {
		t.Error("arquivo inexistente")
	}
	grande := filepath.Join(t.TempDir(), "grande.xlsx")
	_ = os.WriteFile(grande, make([]byte, maxBytesImportacao+1), 0o600)
	s, _, _ = novaImportacao(t, grande)
	if _, err := s.AnalisarImportacao(ctx); !errors.Is(err, ErrArquivoGrande) {
		t.Errorf("grande = %v", err)
	}

	falha := NewImportacaoService(NewBanco(nil), func() (string, error) { return "", errors.New("diálogo") }, agoraTeste)
	if _, err := falha.AnalisarImportacao(ctx); err == nil {
		t.Error("erro do diálogo")
	}
	fechado := NewImportacaoService(NewBanco(nil), func() (string, error) { return "x.xlsx", nil }, agoraTeste)
	if _, err := fechado.AnalisarImportacao(ctx); !errors.Is(err, errBancoFechado) {
		t.Errorf("banco fechado = %v", err)
	}
	fechado.pendente = &pendencia{}
	if _, err := fechado.Importar(ctx, nil); !errors.Is(err, errBancoFechado) {
		t.Errorf("importar com banco fechado = %v", err)
	}
}

func TestImportarSoAbasIgnoradasOuMantidas(t *testing.T) {
	ctx := context.Background()
	s, _, _ := novaImportacao(t, arquivoAmostra(t))
	s.pendente = &pendencia{abas: []domain.AbaPreparada{{Nome: "Resumo", Ignorada: "sem tabela"}}}
	if r, err := s.Importar(ctx, nil); err != nil || r.Importadas != 0 || r.PlanilhaID != 0 {
		t.Errorf("nada a importar = %+v, %v", r, err)
	}
}

func TestAvisosDaImportacao(t *testing.T) {
	ctx := context.Background()
	s, planilhas, _ := novaImportacao(t, arquivoAmostra(t))
	a := domain.PrepararAba(domain.AbaImportada{
		Nome:     "16-10-2026 a 15-11-2026",
		Projetos: []string{strings.Repeat("P", 60)},
		Logo:     &domain.Logo{Conteudo: []byte("não é imagem")},
	}, 480, agoraTeste())
	s.pendente = &pendencia{abas: []domain.AbaPreparada{a}}
	r, err := s.Importar(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.Importadas != 1 || !strings.Contains(r.Aviso, "lista de Projetos/Sistemas não atualizada") ||
		!strings.Contains(r.Aviso, "padrão da planilha não preenchido") || r.PadraoDe != "" {
		t.Errorf("avisos = %+v", r)
	}
	lista, _ := planilhas.Planilhas(ctx)
	if len(lista) != 1 || painelDe(t, planilhas, lista[0].ID).Logo != "" {
		t.Errorf("logo inválida fica de fora: %+v", lista)
	}
}

func TestEscolhaDeImportacao(t *testing.T) {
	dialogo := func() (string, error) { return "do diálogo", nil }
	if c, _ := EscolhaDeImportacao(func(string) string { return "" }, dialogo)(); c != "do diálogo" {
		t.Errorf("sem variável = %q", c)
	}
	e2e := func(v string) string {
		if v == VariavelArquivoImportacaoE2E {
			return "C:/e2e/importar.xlsx"
		}
		return ""
	}
	if c, _ := EscolhaDeImportacao(e2e, dialogo)(); c != "C:/e2e/importar.xlsx" {
		t.Errorf("e2e = %q", c)
	}
}

func TestAbaDePeriodoRepetidoFicaDeFora(t *testing.T) {
	ctx := context.Background()
	// Duas abas do mesmo período (nome com espaço a mais): a segunda apagaria a
	// primeira na transação; fica de fora com o motivo e só a primeira entra.
	f, err := amostra.Nova()
	if err != nil {
		t.Fatal(err)
	}
	copia, err := f.NewSheet(amostra.AbaNova + " ")
	if err != nil {
		t.Fatal(err)
	}
	original, err := f.GetSheetIndex(amostra.AbaNova)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.CopySheet(original, copia); err != nil {
		t.Fatal(err)
	}
	caminho := filepath.Join(t.TempDir(), "repetida.xlsx")
	if err := f.SaveAs(caminho); err != nil {
		t.Fatal(err)
	}
	s, planilhas, _ := novaImportacao(t, caminho)

	a, err := s.AnalisarImportacao(ctx)
	if err != nil {
		t.Fatal(err)
	}
	repetida := a.Abas[len(a.Abas)-1]
	if repetida.Ignorada != motivoPeriodoRepetido || repetida.Linhas != 0 {
		t.Fatalf("aba repetida = %+v", repetida)
	}
	r, err := s.Importar(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	lista, err := planilhas.Planilhas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Importadas != 2 || len(lista) != 2 {
		t.Errorf("importadas = %d, planilhas = %d; esperava 2 e 2", r.Importadas, len(lista))
	}
}
