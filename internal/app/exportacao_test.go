package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

type escolhaFalsa struct {
	nome, dir string
	resposta  string
	erro      error
}

func (e *escolhaFalsa) escolher(nome, dir string) (string, error) {
	e.nome, e.dir = nome, dir
	return e.resposta, e.erro
}

func novaExportacao(t *testing.T) (*ExportacaoService, *PlanilhaService, *escolhaFalsa, *[]string, int64) {
	t.Helper()
	planilhas, banco := novoServico(t)
	ctx := context.Background()
	padrao := NewPadraoService(banco, agoraTeste)
	c, _ := padrao.Padrao(ctx)
	nomearColaborador(t, banco, "Fulano de Tal")
	c.Projeto, c.Perfil, c.Logo, c.LogoFundo = "XYZ", "Dev", pngReal(), "#F58220"
	c.ProjetosSistemas = []string{"ABC"}
	if _, err := padrao.SalvarPadrao(ctx, c); err != nil {
		t.Fatal(err)
	}
	nova, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	linha := painelDe(t, planilhas, nova.ID).Linhas[0]
	linha.Ticket, linha.ProjetoSistema = "PROJ-1", "ABC"
	if _, err := planilhas.SalvarLinha(ctx, linha); err != nil {
		t.Fatal(err)
	}
	escolha := &escolhaFalsa{}
	mostrados := &[]string{}
	s := NewExportacaoService(banco, escolha.escolher, func(c string) error {
		*mostrados = append(*mostrados, c)
		return nil
	}, func() (string, error) { return "PC-01", nil }, agoraTeste)
	s.documentos = func() string { return `C:\Docs` }
	return s, planilhas, escolha, mostrados, nova.ID
}

func TestExportarPlanilha(t *testing.T) {
	s, _, escolha, mostrados, id := novaExportacao(t)
	ctx := context.Background()
	pasta := t.TempDir()
	escolha.resposta = filepath.Join(pasta, "minha") // sem extensão: acrescenta .xlsx

	r, err := s.ExportarPlanilha(ctx, id, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if escolha.nome != "timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx" || escolha.dir != `C:\Docs` {
		t.Fatalf("sugestão = %q em %q", escolha.nome, escolha.dir)
	}
	if r.Cancelado || r.Arquivo != "minha.xlsx" || r.Caminho != filepath.Join(pasta, "minha.xlsx") {
		t.Fatalf("resultado = %+v", r)
	}
	f, err := excelize.OpenFile(r.Caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if abas := f.GetSheetList(); len(abas) != 1 || abas[0] != "16-10-2026 a 15-11-2026" {
		t.Fatalf("abas = %v", abas)
	}
	if v, _ := f.GetCellValue(abas(f), "G8"); v != "PROJ-1" {
		t.Fatalf("G8 = %q", v)
	}
	if fotos, _ := f.GetPictures(abas(f), "B3"); len(fotos) != 1 {
		t.Fatal("logo do padrão não foi para o xlsx")
	}
	sobras, _ := filepath.Glob(filepath.Join(pasta, ".timesheet-*"))
	if len(sobras) != 0 {
		t.Fatalf("temporários ficaram: %v", sobras)
	}

	// Segunda exportação sugere a pasta usada (último diretório lembrado).
	escolha.resposta = ""
	if r, err := s.ExportarPlanilha(ctx, id, false, 0); err != nil || !r.Cancelado {
		t.Fatalf("cancelado = %+v, %v", r, err)
	}
	if escolha.dir != pasta {
		t.Fatalf("pasta lembrada = %q", escolha.dir)
	}

	if err := s.MostrarNaPasta(filepath.Join(pasta, "minha.xlsx")); err != nil || len(*mostrados) != 1 {
		t.Fatalf("mostrar = %v, %v", err, *mostrados)
	}
	if err := s.MostrarNaPasta(filepath.Join(pasta, "nao-existe.xlsx")); err == nil || !strings.Contains(err.Error(), "não encontrado") {
		t.Fatalf("mostrar inexistente = %v", err)
	}
}

func abas(f *excelize.File) string { return f.GetSheetList()[0] }

func TestExportarPlanilhaRecusas(t *testing.T) {
	s, planilhas, escolha, _, id := novaExportacao(t)
	ctx := context.Background()

	escolha.erro = errors.New("diálogo falhou")
	if _, err := s.ExportarPlanilha(ctx, id, false, 0); err == nil || err.Error() != "diálogo falhou" {
		t.Fatalf("erro do diálogo = %v", err)
	}
	escolha.erro, escolha.resposta = nil, filepath.Join(t.TempDir(), "pasta-que-nao-existe", "a.xlsx")
	if _, err := s.ExportarPlanilha(ctx, id, false, 0); err == nil {
		t.Fatal("pasta inexistente deveria falhar")
	}
	if _, err := s.ExportarPlanilha(ctx, 9999, false, 0); err == nil {
		t.Fatal("planilha inexistente deveria falhar")
	}
	if _, err := NewExportacaoService(NewBanco(nil), escolha.escolher, nil, os.Hostname, agoraTeste).ExportarPlanilha(ctx, id, false, 0); !errors.Is(err, errBancoFechado) {
		t.Fatalf("banco fechado = %v", err)
	}
	_ = planilhas
}

func TestEscolhaDeArquivo(t *testing.T) {
	dialogo := func(string, string) (string, error) { return "do-dialogo", nil }
	if c, _ := EscolhaDeArquivo(func(string) string { return "" }, dialogo)("a.xlsx", "x"); c != "do-dialogo" {
		t.Fatalf("sem e2e = %q", c)
	}
	if c, _ := EscolhaDeArquivo(func(string) string { return `C:\e2e` }, dialogo)("a.xlsx", "x"); c != filepath.Join(`C:\e2e`, "a.xlsx") {
		t.Fatalf("e2e = %q", c)
	}
	if pastaDocumentos() == "" {
		t.Fatal("pasta Documentos vazia")
	}
}

// pngReal é uma logo 4×2 decodificável (o xlsx mede a imagem).
func pngReal() string {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 4, 2))); err != nil {
		panic(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

// Destino aberto sem compartilhar exclusão (como o Excel faz) vira ErrArquivoEmUso.
func TestGravarArquivoEmUso(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("bloqueio de arquivo aberto é do Windows")
	}
	caminho := filepath.Join(t.TempDir(), "aberto.xlsx")
	if err := os.WriteFile(caminho, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	aberto, err := os.Open(caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer aberto.Close()
	if err := gravarArquivo(caminho, []byte("novo")); !errors.Is(err, ErrArquivoEmUso) {
		t.Fatalf("em uso = %v", err)
	}
}

// Exportação do ano (RF27, RN36): o modal mostra a escolha gravada e as abas;
// exportar grava a escolha, e a bandeja usa a escolha gravada.
func TestExportarAno(t *testing.T) {
	s, planilhas, escolha, _, outubro := novaExportacao(t)
	ctx := context.Background()
	novembro, err := planilhas.NovaPlanilha(ctx)
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.OpcaoExportacao(ctx, novembro.ID)
	if err != nil || o.ExportarAno || strings.Join(o.Abas, "|") != "16-11-2026 a 15-12-2026|16-10-2026 a 15-11-2026" {
		t.Fatalf("opção inicial = %+v, %v", o, err)
	}
	if o, _ := s.OpcaoExportacao(ctx, outubro); len(o.Abas) != 1 {
		t.Fatalf("abas de outubro = %v", o.Abas)
	}

	pasta := t.TempDir()
	escolha.resposta = filepath.Join(pasta, "ano.xlsx")
	r, err := s.ExportarPlanilha(ctx, novembro.ID, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	if escolha.nome != "timesheet-2026-11-16-ate-12-15-fulano-de-tal-PC-01.xlsx" {
		t.Fatalf("nome do período aberto = %q", escolha.nome)
	}
	f, err := excelize.OpenFile(r.Caminho)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.GetSheetList(), "|"); got != "16-11-2026 a 15-12-2026|16-10-2026 a 15-11-2026" {
		t.Fatalf("abas = %s", got)
	}
	if v, _ := f.GetCellValue("16-10-2026 a 15-11-2026", "G8"); v != "PROJ-1" {
		t.Fatalf("lançamento de outubro = %q", v)
	}
	f.Close()
	if o, _ := s.OpcaoExportacao(ctx, novembro.ID); !o.ExportarAno {
		t.Fatal("escolha não ficou gravada")
	}

	// Bandeja: último fechado (novembro) com a escolha gravada.
	s.agora = func() time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC) }
	escolha.resposta = filepath.Join(pasta, "bandeja.xlsx")
	if r, err = s.ExportarUltimoFechado(ctx); err != nil {
		t.Fatal(err)
	}
	f, err = excelize.OpenFile(r.Caminho)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(f.GetSheetList()); n != 2 {
		t.Fatalf("bandeja com escolha gravada = %d abas", n)
	}
	f.Close()

	// Desmarcar grava e volta a uma aba.
	escolha.resposta = filepath.Join(pasta, "uma.xlsx")
	if r, err = s.ExportarPlanilha(ctx, novembro.ID, false, 0); err != nil {
		t.Fatal(err)
	}
	f, err = excelize.OpenFile(r.Caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if n := len(f.GetSheetList()); n != 1 {
		t.Fatalf("desmarcado = %d abas", n)
	}
	if _, err := s.OpcaoExportacao(ctx, 9999); err == nil {
		t.Fatal("planilha inexistente")
	}
	if _, err := NewExportacaoService(NewBanco(nil), nil, nil, nil, agoraTeste).OpcaoExportacao(ctx, 1); !errors.Is(err, errBancoFechado) {
		t.Fatalf("banco fechado = %v", err)
	}
}
