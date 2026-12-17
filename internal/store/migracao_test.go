package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

// bancoAte cria em caminho um banco só com as migrações até versao (inclusive),
// como o de um usuário de uma versão anterior do app.
func bancoAte(t *testing.T, caminho, versao string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", caminho+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if _, err := db.Exec(`CREATE TABLE schema_migracao (versao TEXT PRIMARY KEY, aplicada_em TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	nomes, _ := migracoes.ReadDir("migracoes")
	for _, n := range nomes {
		v := strings.TrimSuffix(n.Name(), ".sql")
		if v > versao {
			break
		}
		script, _ := migracoes.ReadFile("migracoes/" + n.Name())
		if err := s.aplicar(ctx, v, string(script)); err != nil {
			t.Fatalf("%s: %v", v, err)
		}
	}
	return db
}

func exec(t *testing.T, db *sql.DB, sqls ...string) {
	t.Helper()
	for _, q := range sqls {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// dump devolve as linhas da consulta como texto, para comparar antes e depois.
func dump(t *testing.T, db *sql.DB, consulta string) []string {
	t.Helper()
	linhas, err := db.Query(consulta)
	if err != nil {
		t.Fatalf("%s: %v", consulta, err)
	}
	defer linhas.Close()
	cols, _ := linhas.Columns()
	var saida []string
	for linhas.Next() {
		valores := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range valores {
			ptrs[i] = &valores[i]
		}
		if err := linhas.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		saida = append(saida, fmt.Sprint(valores...))
	}
	return saida
}

// dadosDeUmCliente simula um banco real da versão 1.23: logo, padrão,
// 3 planilhas (uma importada), dias com várias linhas, listas, Jira e cache.
func dadosDeUmCliente(t *testing.T, db *sql.DB) {
	t.Helper()
	exec(t, db,
		`INSERT INTO logo (id, conteudo, mime, hash) VALUES (5, x'89504E47', 'image/png', 'h5')`,
		`UPDATE padrao SET logo_id = 5, titulo = 'Timesheet', colaborador = 'Fulano', projeto = 'ABC/XYZ', perfil = 'Dev',
			coluna_inicial = 'C', rotulos = '{"colaborador":"Nome"}', jornada_min = 420, dir_exportacao = 'C:\x',
			logo_fundo = '#0B1641' WHERE id = 1`,
		`UPDATE preferencia SET lembrete_modo = 'horario', lembrete_horario = '09:30', jira_ativo = 1,
			jira_url = 'https://empresa.atlassian.net', jira_email = 'a@b.com', jira_jql = 'project = ABC' WHERE id = 1`,
		`INSERT INTO projeto_sistema (id, nome, ordem) VALUES (1, 'ABC', 1), (2, 'XYZ', 2)`,
		`INSERT INTO destinatario (id, nome, email, principal) VALUES (1, 'Gestor', 'gestor@exemplo.test', 1),
			(2, 'Outro', 'outro@exemplo.test', 0)`,
		`INSERT INTO jira_tarefa_cache VALUES ('ABC-1', 'Algo', 'Em andamento', 'indeterminate', 'Tarefa',
			'2026-12-01T10:00:00Z', '2026-12-02T10:00:00Z')`,
	)
	for i, p := range []struct{ inicio, fim, origem string }{
		{"2026-09-16", "2026-10-15", "importada"}, {"2026-10-16", "2026-11-15", "app"}, {"2026-11-16", "2026-12-15", "app"},
	} {
		id := i + 10
		exec(t, db, fmt.Sprintf(`INSERT INTO planilha (id, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto,
			cab_perfil, coluna_inicial, logo_id, origem, criada_em, logo_fundo) VALUES (%d, '%s', '%s', 't%d', 'Timesheet',
			'Fulano', 'ABC', 'Dev', 'B', 5, '%s', '2026-12-01T10:00:00Z', '#FFFFFF')`, id, p.inicio, p.fim, id, p.origem))
		exec(t, db, fmt.Sprintf(`WITH RECURSIVE d(x) AS (SELECT date('%s') UNION ALL SELECT date(x, '+1 day') FROM d WHERE x < '%s')
			INSERT INTO lancamento (planilha_id, data, ordem, ticket, projeto_sistema, atividade, tarefa, ajuste)
			SELECT %d, x, 1, 'ABC-' || strftime('%%d', x), 'ABC', 'Atividade ' || x, 'Tarefa', '' FROM d`, p.inicio, p.fim, id))
		exec(t, db, fmt.Sprintf(`INSERT INTO lancamento (planilha_id, data, ordem, ticket, ajuste) VALUES (%d, '%s', 2, 'XYZ-9', '+1h')`, id, p.inicio))
	}
}

func TestMigracaoClientesPreservaDados(t *testing.T) {
	dir := t.TempDir()
	caminho := filepath.Join(dir, "timesheet.db")
	antigo := bancoAte(t, caminho, "0002_logo_fundo")
	dadosDeUmCliente(t, antigo)
	consultas := map[string]string{
		"lancamento": `SELECT id, planilha_id, data, ordem, ajuste, projeto_sistema, ticket, elemento_pep, atividade, tarefa
			FROM lancamento ORDER BY id`,
		"planilha": `SELECT id, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto, cab_perfil, coluna_inicial,
			logo_id, origem, criada_em, logo_fundo FROM planilha ORDER BY id`,
		"padrao": `SELECT logo_id, titulo, projeto, perfil, coluna_inicial, rotulos, jornada_min,
			dir_exportacao, logo_fundo FROM padrao`,
		"projeto_sistema": `SELECT id, nome, ordem FROM projeto_sistema ORDER BY id`,
		"cache":           `SELECT chave, resumo, situacao, categoria, tipo, atualizado_em, consultado_em FROM jira_tarefa_cache`,
		"logo":            `SELECT * FROM logo`,
		"lembrete":        `SELECT lembrete_modo, lembrete_horario FROM preferencia`,
	}
	antes := map[string][]string{}
	for nome, q := range consultas {
		antes[nome] = dump(t, antigo, q)
	}
	// Destinatário perdeu principal e cliente_id para o vínculo (0009, DT-24).
	destinatariosAntes := dump(t, antigo, `SELECT id, nome, email, principal FROM destinatario ORDER BY id`)
	if len(antes["lancamento"]) != 30+30+31+3 {
		t.Fatalf("montagem: %d lançamentos", len(antes["lancamento"]))
	}
	antigo.Close()

	s, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()

	for nome, q := range consultas {
		if depois := dump(t, s.db, q); !reflect.DeepEqual(antes[nome], depois) {
			t.Errorf("%s mudou:\nantes  %v\ndepois %v", nome, antes[nome], depois)
		}
	}
	if depois := dump(t, s.db, `SELECT d.id, d.nome, d.email, dc.principal FROM destinatario d
		JOIN destinatario_cliente dc ON dc.destinatario_id = d.id ORDER BY d.id`); !reflect.DeepEqual(destinatariosAntes, depois) {
		t.Errorf("destinatario mudou:\nantes  %v\ndepois %v", destinatariosAntes, depois)
	}
	if got := dump(t, s.db, `SELECT DISTINCT cliente_id FROM planilha UNION ALL SELECT DISTINCT cliente_id FROM destinatario_cliente
		UNION ALL SELECT DISTINCT cliente_id FROM projeto_sistema UNION ALL SELECT cliente_id FROM padrao
		UNION ALL SELECT DISTINCT cliente_id FROM jira_tarefa_cache`); !reflect.DeepEqual(got, []string{"1", "1", "1", "1", "1"}) {
		t.Errorf("tudo deveria ser do cliente 1: %v", got)
	}
	// Colaborador saiu do padrão para a tabela do app (0010, RN44).
	if got := dump(t, s.db, `SELECT nome FROM colaborador`); !reflect.DeepEqual(got, []string{"Fulano"}) {
		t.Errorf("colaborador = %v", got)
	}
	if got := dump(t, s.db, `SELECT id, nome FROM cliente`); !reflect.DeepEqual(got, []string{"1Cliente 1"}) {
		t.Errorf("cliente = %v (nome neutro, não o Projeto do padrão)", got)
	}
	if got := dump(t, s.db, `SELECT ativo, url, email, jql FROM jira_config`); !reflect.DeepEqual(got,
		[]string{"1https://empresa.atlassian.neta@b.comproject = ABC"}) {
		t.Errorf("jira = %v", got)
	}
	if got := dump(t, s.db, `SELECT dia_inicio FROM padrao`); !reflect.DeepEqual(got, []string{"16"}) {
		t.Errorf("dia de início = %v", got)
	}
	// O que o app lê pelo cliente 1 é o que havia antes.
	c := s.DoCliente(1)
	if ps, _ := c.Planilhas(ctx); len(ps) != 3 {
		t.Errorf("planilhas do cliente 1 = %d", len(ps))
	}
	if p, err := c.Padrao(ctx); err != nil || p.Projeto != "ABC/XYZ" || p.Logo == nil || p.DiaInicio != 16 {
		t.Errorf("padrão = %+v, %v", p, err)
	}
	for _, q := range []string{`PRAGMA foreign_key_check`} {
		if got := dump(t, s.db, q); len(got) != 0 {
			t.Errorf("%s: %v", q, got)
		}
	}
	if got := dump(t, s.db, `PRAGMA integrity_check`); !reflect.DeepEqual(got, []string{"ok"}) {
		t.Errorf("integrity_check: %v", got)
	}
	if got := dump(t, s.db, `PRAGMA foreign_keys`); !reflect.DeepEqual(got, []string{"1"}) {
		t.Errorf("chaves estrangeiras voltaram desligadas: %v", got)
	}
	// Excluir uma planilha ainda apaga os lançamentos dela (a cascata segue valendo).
	exec(t, s.db, `DELETE FROM planilha WHERE id = 10`)
	if got := dump(t, s.db, `SELECT count(*) FROM lancamento WHERE planilha_id = 10`); got[0] != "0" {
		t.Errorf("cascata da planilha: %v", got)
	}

	// Cópia de antes da migração, com o banco como estava (RN29).
	copia := filepath.Join(dir, "timesheet-antes-0003_clientes.db")
	db, err := sql.Open("sqlite", copia+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if got := dump(t, db, consultas["lancamento"]); !reflect.DeepEqual(got, antes["lancamento"]) {
		t.Errorf("cópia sem os lançamentos de antes: %d linhas", len(got))
	}
	if got := dump(t, db, `SELECT versao FROM schema_migracao ORDER BY versao`); !reflect.DeepEqual(got,
		[]string{"0001_inicial", "0002_logo_fundo"}) {
		t.Errorf("cópia com migrações %v", got)
	}
}

func TestMigracaoSemCopiaEmBancoNovo(t *testing.T) {
	_, caminho := abrir(t)
	copias, _ := filepath.Glob(filepath.Join(filepath.Dir(caminho), "timesheet-antes-*"))
	if len(copias) != 0 {
		t.Fatalf("banco novo não precisa de cópia: %v", copias)
	}
}

// Recriar uma tabela pai com as chaves estrangeiras ligadas apagaria os
// lançamentos em cascata; o executor desfaz em vez de perder dados (RN29).
func TestMigracaoQuePerderiaLancamentosEDesfeita(t *testing.T) {
	s, _ := abrir(t)
	exec(t, s.db, `INSERT INTO planilha (id, cliente_id, inicio, fim, titulo, cab_titulo, cab_colaborador, cab_projeto,
		cab_perfil, coluna_inicial, origem, criada_em) VALUES (1, 1, '2026-10-16', '2026-11-15', 't', 't', 'c', 'p', 'f',
		'B', 'app', '2026-12-01T10:00:00Z')`,
		`INSERT INTO lancamento (planilha_id, data, ordem) VALUES (1, '2026-10-16', 1), (1, '2026-10-17', 1)`)
	// Recria com o mesmo esquema (CREATE TABLE AS perderia a chave primária).
	var esquema string
	if err := s.db.QueryRow(`SELECT sql FROM sqlite_master WHERE name = 'planilha'`).Scan(&esquema); err != nil {
		t.Fatal(err)
	}
	esquema = regexp.MustCompile(`^CREATE TABLE "?planilha"?`).ReplaceAllString(esquema, "CREATE TABLE planilha_nova")
	recriar := esquema + `; INSERT INTO planilha_nova SELECT * FROM planilha; DROP TABLE planilha;
		ALTER TABLE planilha_nova RENAME TO planilha;`

	err := s.aplicar(ctx, "9001_sem_marca", recriar)
	if !errors.Is(err, ErrMigracaoPerderiaDados) {
		t.Fatalf("sem a marca: %v", err)
	}
	if got := dump(t, s.db, `SELECT count(*) FROM lancamento`); got[0] != "2" {
		t.Fatalf("lançamentos depois de desfazer: %v", got)
	}
	if got := dump(t, s.db, `SELECT count(*) FROM schema_migracao WHERE versao = '9001_sem_marca'`); got[0] != "0" {
		t.Fatal("migração desfeita ficou registrada")
	}

	if err := s.aplicar(ctx, "9002_com_marca", marcaSemChaves+"\n"+recriar); err != nil {
		t.Fatalf("com a marca: %v", err)
	}
	if got := dump(t, s.db, `SELECT count(*) FROM lancamento`); got[0] != "2" {
		t.Fatalf("lançamentos com a marca: %v", got)
	}
	if got := dump(t, s.db, `PRAGMA foreign_keys`); got[0] != "1" {
		t.Fatal("chaves estrangeiras não voltaram")
	}
}

func TestMigracaoComChaveQuebradaEDesfeita(t *testing.T) {
	s, _ := abrir(t)
	err := s.aplicar(ctx, "9003_orfa", marcaSemChaves+"\n"+
		`INSERT INTO lancamento (planilha_id, data, ordem) VALUES (777, '2026-10-16', 1);`)
	if !errors.Is(err, ErrInvalido) || !strings.Contains(err.Error(), "lancamento") {
		t.Fatalf("lançamento órfão: %v", err)
	}
	if got := dump(t, s.db, `SELECT count(*) FROM lancamento`); got[0] != "0" {
		t.Fatal("órfão ficou no banco")
	}
}

func TestBancoMaisNovoNaoAbre(t *testing.T) {
	s, caminho := abrir(t)
	exec(t, s.db, `INSERT INTO schema_migracao VALUES ('9999_futura', '2027-01-01T00:00:00Z')`)
	s.Fechar()
	antes, _ := os.ReadFile(caminho)
	if _, err := Abrir(ctx, caminho); !errors.Is(err, ErrBancoMaisNovo) {
		t.Fatalf("banco mais novo: %v", err)
	}
	if depois, _ := os.ReadFile(caminho); string(antes) != string(depois) {
		t.Fatal("banco mais novo foi alterado")
	}
}

// A 0009 junta o mesmo e-mail de clientes diferentes numa pessoa só, com o
// id e o nome do registro mais antigo; cada linha vira vínculo com o seu
// principal; destinatário de cliente só continua amarrado a ele (DT-24).
func TestMigracaoDestinatarioCliente(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "timesheet.db")
	antigo := bancoAte(t, caminho, "0008_feriado_referencia")
	exec(t, antigo,
		`INSERT INTO cliente (id, nome) VALUES (2, 'Beta')`,
		`INSERT INTO destinatario (id, cliente_id, nome, email, principal) VALUES
			(3, 1, 'Gestor', 'gestor@exemplo.test', 1),
			(5, 2, 'Gestor B', 'GESTOR@exemplo.test', 0),
			(7, 2, 'Ana', 'ana@exemplo.test', 1)`,
	)
	antigo.Close()

	s, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	if got := dump(t, s.db, `SELECT id, nome, email FROM destinatario ORDER BY id`); !reflect.DeepEqual(got,
		[]string{"3Gestorgestor@exemplo.test", "7Anaana@exemplo.test"}) {
		t.Errorf("destinatario = %v", got)
	}
	if got := dump(t, s.db, `SELECT destinatario_id, cliente_id, principal FROM destinatario_cliente
		ORDER BY destinatario_id, cliente_id`); !reflect.DeepEqual(got, []string{"3 1 1", "3 2 0", "7 2 1"}) {
		t.Errorf("destinatario_cliente = %v", got)
	}
	if got := dump(t, s.db, `SELECT name FROM sqlite_master WHERE name = 'destinatario_vinculo_tmp'`); len(got) != 0 {
		t.Errorf("tabela temporária ficou: %v", got)
	}
	if got := dump(t, s.db, `PRAGMA foreign_key_check`); len(got) != 0 {
		t.Errorf("foreign_key_check: %v", got)
	}
}

// A 0010 leva o nome do colaborador do padrão do cliente selecionado; vazio
// nele, o primeiro preenchido; a coluna sai do padrão (RN44).
func TestMigracaoColaborador(t *testing.T) {
	for _, caso := range []struct {
		nome  string
		ativo int
		nomes [3]string
		quer  string
	}{
		{"do selecionado", 3, [3]string{"Ana", "", "Caio"}, "Caio"},
		{"selecionado vazio", 2, [3]string{"", "", "Caio"}, "Caio"},
		{"todos vazios", 1, [3]string{"", " ", ""}, ""},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			caminho := filepath.Join(t.TempDir(), "timesheet.db")
			antigo := bancoAte(t, caminho, "0009_destinatario_cliente")
			exec(t, antigo,
				`INSERT INTO cliente (id, nome) VALUES (2, 'B'), (3, 'C')`,
				`INSERT INTO padrao (cliente_id, titulo) VALUES (2, 'Timesheet'), (3, 'Timesheet')`,
				fmt.Sprintf(`UPDATE preferencia SET cliente_ativo = %d`, caso.ativo))
			for i, n := range caso.nomes {
				exec(t, antigo, fmt.Sprintf(`UPDATE padrao SET colaborador = '%s' WHERE cliente_id = %d`, n, i+1))
			}
			antigo.Close()
			s, err := Abrir(ctx, caminho)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Fechar()
			if c, _ := s.Colaborador(ctx); c.Nome != caso.quer {
				t.Errorf("nome = %q, quer %q", c.Nome, caso.quer)
			}
			if got := dump(t, s.db, `SELECT name FROM pragma_table_info('padrao') WHERE name = 'colaborador'`); len(got) != 0 {
				t.Errorf("coluna ficou: %v", got)
			}
		})
	}
}
