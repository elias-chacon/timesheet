package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/feriadosapi"
)

type fonteDoBuild struct {
	chamadas []domain.Escopo
	erroEm   map[domain.Escopo]error
}

func (f *fonteDoBuild) Feriados(_ context.Context, _ string, e domain.Escopo, ano int) ([]domain.FeriadoReferencia, error) {
	f.chamadas = append(f.chamadas, e)
	if err := f.erroEm[e]; err != nil {
		return nil, err
	}
	data := time.Date(ano, 3, 1, 0, 0, 0, 0, time.UTC)
	if uf := e.UF(); uf != "" {
		return []domain.FeriadoReferencia{{IDAPI: "e-" + uf, Data: data, Nome: "Data magna d'" + uf,
			Abrangencia: domain.AbrangenciaEstadual, UF: uf}}, nil
	}
	return []domain.FeriadoReferencia{
		{IDAPI: "m-" + string(e), Data: data, Nome: "Aniversário", Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: e.IBGE()},
		{IDAPI: "e-PR", Data: data, Nome: "Repetido do estado", Abrangencia: domain.AbrangenciaEstadual, UF: "PR"},
	}, nil
}

var agoraBuild = time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC)

func TestGerarAnoCompletoEDepoisNada(t *testing.T) {
	dir := t.TempDir()
	f := &fonteDoBuild{}
	var saida bytes.Buffer
	if err := gerarAno(context.Background(), dir, f, "k", 2027, agoraBuild, &saida); err != nil {
		t.Fatal(err)
	}
	if len(f.chamadas) != 54 {
		t.Fatalf("chamadas = %d", len(f.chamadas))
	}
	conteudo, err := os.ReadFile(filepath.Join(dir, "2027.sql"))
	if err != nil {
		t.Fatal(err)
	}
	texto := string(conteudo)
	for _, esperado := range []string{
		"INSERT OR IGNORE INTO feriado_referencia (id_api, data, nome, abrangencia, facultativo, uf, ibge) VALUES ('e-AC', '2027-03-01', 'Data magna d''AC', 'estadual', 0, 'AC', NULL);",
		"VALUES ('m-ibge:4106902', '2027-03-01', 'Aniversário', 'municipal', 0, 'PR', 4106902);",
		"INSERT OR IGNORE INTO feriado_carga (ano, escopo, origem, em) VALUES (2027, 'ibge:1721000', 'build', '2027-01-05T12:00:00Z');",
	} {
		if !strings.Contains(texto, esperado) {
			t.Fatalf("falta %q", esperado)
		}
	}
	if strings.Count(texto, "'e-PR'") != 1 || strings.Contains(texto, prefixoFaltou) || strings.Count(texto, "INTO feriado_carga") != 54 {
		t.Fatal("repetido, faltou ou carga errados")
	}
	f.chamadas = nil
	saida.Reset()
	if err := gerarAno(context.Background(), dir, f, "k", 2027, agoraBuild, &saida); err != nil || len(f.chamadas) != 0 ||
		!strings.Contains(saida.String(), "nada a consultar") {
		t.Fatalf("segunda vez = %v, %d chamadas, %s", err, len(f.chamadas), saida.String())
	}
}

func TestGerarAnoComLimiteContinuaNoProximoBuild(t *testing.T) {
	dir := t.TempDir()
	parada := domain.EscopoMunicipio(capitais["AC"]) // primeira capital, depois das 27 UFs
	f := &fonteDoBuild{erroEm: map[domain.Escopo]error{parada: feriadosapi.ErrLimite{Ate: agoraBuild.Add(time.Hour)},
		domain.EscopoUF("AL"): feriadosapi.ErrForaDoPlano}}
	var saida bytes.Buffer
	if err := gerarAno(context.Background(), dir, f, "k", 2027, agoraBuild, &saida); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(saida.String(), "limite da API atingido; faltaram 27 escopos") || !strings.Contains(saida.String(), "uf:AL fora do plano") {
		t.Fatalf("saída = %s", saida.String())
	}
	faltou, proximo, err := pendentesDoAno(dir, 2027)
	if err != nil || len(faltou) != 27 || faltou[0] != parada || proximo != "2027-2.sql" {
		t.Fatalf("pendentes = %v %s %v", faltou, proximo, err)
	}
	// Próximo build: só os que faltaram, num arquivo complementar.
	f = &fonteDoBuild{}
	if err := gerarAno(context.Background(), dir, f, "k", 2027, agoraBuild, &saida); err != nil || len(f.chamadas) != 27 {
		t.Fatalf("complementar = %v, %d", err, len(f.chamadas))
	}
	if faltou, proximo, _ := pendentesDoAno(dir, 2027); len(faltou) != 0 || proximo != "2027-3.sql" {
		t.Fatalf("depois = %v %s", faltou, proximo)
	}
	// Outro ano não se confunde.
	if faltou, proximo, _ := pendentesDoAno(dir, 2028); len(faltou) != 54 || proximo != "2028.sql" {
		t.Fatalf("2028 = %d %s", len(faltou), proximo)
	}
}

func TestGerarAnoSemChaveOuSemNada(t *testing.T) {
	dir := t.TempDir()
	f := &fonteDoBuild{erroEm: map[domain.Escopo]error{domain.EscopoUF("AC"): feriadosapi.ErrChaveInvalida}}
	var saida bytes.Buffer
	if err := gerarAno(context.Background(), dir, f, "", 2027, agoraBuild, &saida); err != nil || len(f.chamadas) != 0 ||
		!strings.Contains(saida.String(), "sem FERIADOSAPI_TOKEN") {
		t.Fatalf("sem chave = %v %s", err, saida.String())
	}
	if err := gerarAno(context.Background(), dir, f, "ruim", 2027, agoraBuild, &saida); err == nil ||
		!strings.Contains(err.Error(), "chave da API inválida") {
		t.Fatalf("nada veio = %v", err)
	}
	if entradas, _ := os.ReadDir(dir); len(entradas) != 0 {
		t.Fatal("gravou arquivo sem nada")
	}
	f.erroEm = map[domain.Escopo]error{domain.EscopoUF("AC"): feriadosapi.ErrSemResposta}
	if err := gerarAno(context.Background(), dir, f, "k", 2027, agoraBuild, &saida); err == nil ||
		!strings.Contains(err.Error(), "API sem resposta") {
		t.Fatalf("rede = %v", err)
	}
}

func TestChaveDoBuildEConferir(t *testing.T) {
	dir := t.TempDir()
	env := filepath.Join(dir, ".env")
	if err := os.WriteFile(env, []byte("OUTRA=1\nFERIADOSAPI_TOKEN=\"segredo-123\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	vazio := func(string) string { return "" }
	if c := chaveDoBuild(vazio, env); c != "segredo-123" {
		t.Fatalf(".env = %q", c)
	}
	if c := chaveDoBuild(func(string) string { return " do-ci " }, env); c != "do-ci" {
		t.Fatalf("ambiente = %q", c)
	}
	if c := chaveDoBuild(vazio, filepath.Join(dir, "nao-existe")); c != "" {
		t.Fatalf("sem .env = %q", c)
	}
	limpo := filepath.Join(dir, "limpo")
	_ = os.MkdirAll(filepath.Join(limpo, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(limpo, "sub", "a.sql"), []byte("INSERT ..."), 0o644)
	var saida bytes.Buffer
	if conferirArquivos("segredo-123", []string{limpo}, &saida) != 0 || strings.Contains(saida.String(), "segredo") {
		t.Fatalf("limpo = %s", saida.String())
	}
	_ = os.WriteFile(filepath.Join(limpo, "sub", "b.bin"), []byte("xxsegredo-123xx"), 0o644)
	saida.Reset()
	if conferirArquivos("segredo-123", []string{limpo}, &saida) != 1 || !strings.Contains(saida.String(), "b.bin") ||
		strings.Contains(saida.String(), "segredo-123") {
		t.Fatalf("vazou = %s", saida.String())
	}
	if conferirArquivos("", []string{limpo}, &saida) != 0 || conferirArquivos("x", []string{filepath.Join(dir, "nada")}, &saida) != 1 {
		t.Fatal("sem chave ou caminho inexistente")
	}
}
