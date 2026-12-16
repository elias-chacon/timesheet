package store

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

var curitiba = domain.Municipio{IBGE: 4106902, Nome: "Curitiba", UF: "PR"}

func TestListaDoIBGE(t *testing.T) {
	s, _ := abrir(t)
	estados, err := s.Estados(ctx)
	if err != nil || len(estados) != 27 || estados[0] != (domain.Estado{UF: "AC", Nome: "Acre"}) {
		t.Fatalf("estados = %d %v, %v", len(estados), estados[:1], err)
	}
	if m, err := s.Municipio(ctx, 4106902); err != nil || m != curitiba {
		t.Fatalf("Curitiba = %+v, %v", m, err)
	}
	if _, err := s.Municipio(ctx, 1); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("município inexistente = %v", err)
	}
	// Sem acento, sem maiúsculas; os que começam com o texto primeiro.
	lista, err := s.Municipios(ctx, "SP", "SAO JOSE", 5)
	if err != nil || len(lista) == 0 || lista[0].UF != "SP" || !slices.ContainsFunc(lista, func(m domain.Municipio) bool {
		return m.Nome == "São José dos Campos"
	}) {
		t.Fatalf("busca = %+v, %v", lista, err)
	}
	if lista, _ := s.Municipios(ctx, "PR", "tiba", 50); !slices.ContainsFunc(lista, func(m domain.Municipio) bool {
		return m.IBGE == curitiba.IBGE
	}) || lista[0].IBGE == 0 {
		t.Fatalf("busca no meio do nome = %+v", lista)
	}
	if lista, _ := s.Municipios(ctx, "PR", "100%_", 5); len(lista) != 0 {
		t.Fatalf("curinga do LIKE escapado = %+v", lista)
	}
	if m, err := s.MunicipioPorNome(ctx, "pr", "CURITIBA"); err != nil || m != curitiba {
		t.Fatalf("por nome = %+v, %v", m, err)
	}
	if _, err := s.MunicipioPorNome(ctx, "SP", "Curitiba"); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("UF errada = %v", err)
	}
	for _, nome := range []string{"Parana", "PR", " paraná "} {
		if e, err := s.EstadoPorNome(ctx, nome); err != nil || e.UF != "PR" {
			t.Errorf("%q = %+v, %v", nome, e, err)
		}
	}
	if _, err := s.EstadoPorNome(ctx, "Atlântida"); !errors.Is(err, ErrNaoEncontrado) {
		t.Errorf("estado inexistente = %v", err)
	}
}

// Migração de dados registrada no banco e ausente no binário não bloqueia (RN38).
func TestMigracaoDeDadosDesconhecidaNaoBloqueia(t *testing.T) {
	s, caminho := abrir(t)
	exec(t, s.db, `INSERT INTO schema_migracao (versao, aplicada_em) VALUES ('dados/2099', 'x')`)
	s.Fechar()
	s2, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	s2.Fechar()
}

func TestLocalizacaoEFeriadosDoCliente(t *testing.T) {
	s, _ := abrir(t)
	if m, err := s.LocalizacaoColaborador(ctx); err != nil || m.IBGE != 0 {
		t.Fatalf("sem localização = %+v, %v", m, err)
	}
	cfg, err := s.FeriadosDoCliente(ctx, 1)
	if err != nil || cfg.Fonte != domain.FonteColaborador || cfg.IncluirFacultativos {
		t.Fatalf("padrão = %+v, %v", cfg, err)
	}
	if _, err := s.FeriadosDoCliente(ctx, 99); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("cliente inexistente = %v", err)
	}
	saoPaulo := domain.Municipio{IBGE: 3550308, Nome: "São Paulo", UF: "SP"}
	err = s.TrocarLocalizacao(ctx, TrocaLocalizacao{Colaborador: curitiba.IBGE, Cliente: 1,
		Config: domain.FeriadosDoCliente{Fonte: domain.FonteCliente, Municipio: saoPaulo, IncluirFacultativos: true}})
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := s.LocalizacaoColaborador(ctx); m != curitiba {
		t.Fatalf("colaborador = %+v", m)
	}
	if cfg, _ := s.FeriadosDoCliente(ctx, 1); cfg.Fonte != domain.FonteCliente || cfg.Municipio != saoPaulo || !cfg.IncluirFacultativos {
		t.Fatalf("cliente = %+v", cfg)
	}
	// Cliente novo copia a configuração (RN41).
	id, err := s.CriarCliente(ctx, "XYZ", 1)
	if err != nil {
		t.Fatal(err)
	}
	if cfg, _ := s.FeriadosDoCliente(ctx, id); cfg.Municipio != saoPaulo {
		t.Fatalf("cópia = %+v", cfg)
	}
	// Município fora da lista: a chave estrangeira recusa e nada muda.
	if err := s.TrocarLocalizacao(ctx, TrocaLocalizacao{Colaborador: 1}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("município inexistente = %v", err)
	}
	if err := s.TrocarLocalizacao(ctx, TrocaLocalizacao{Cliente: 99, Config: cfg}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("cliente inexistente = %v", err)
	}
}

func localPR(motivo, data string) domain.Feriado {
	return domain.Feriado{Data: dia(data), Motivo: motivo, Abrangencia: domain.AbrangenciaMunicipal,
		Origem: domain.OrigemManual}.NaLocalizacao(curitiba)
}

func TestFeriadoLocalPorAssociacao(t *testing.T) {
	s, _ := abrir(t)
	xyz, _ := s.CriarCliente(ctx, "XYZ", 1)
	id, err := s.SalvarFeriadoLocal(ctx, localPR("Nossa Senhora da Luz", "2026-09-08"), []int64{1, xyz}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []int64{1, xyz} {
		if l, _ := s.FeriadosLocaisDoCliente(ctx, c); len(l) != 1 || l[0].ID != id || l[0].IBGE != curitiba.IBGE {
			t.Fatalf("cliente %d = %+v", c, l)
		}
	}
	if assoc, _ := s.AssociacoesLocais(ctx); !slices.Equal(assoc[1], []int64{id}) || !slices.Equal(assoc[xyz], []int64{id}) {
		t.Fatalf("associações = %v", assoc)
	}
	// Editar tirando o XYZ: marcado excluído nele, o feriado fica no 1.
	f := localPR("Nossa Senhora da Luz dos Pinhais", "2026-09-08")
	f.ID = id
	if _, err := s.SalvarFeriadoLocal(ctx, f, []int64{1}, []int64{xyz}); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.FeriadosLocaisDoCliente(ctx, xyz); len(l) != 0 {
		t.Fatalf("XYZ ainda tem = %+v", l)
	}
	if ex, _ := s.ExcluidosNoCliente(ctx, xyz); !ex[id] {
		t.Fatalf("exclusão no XYZ não marcada: %v", ex)
	}
	if todos, _ := s.FeriadosLocais(ctx); len(todos) != 1 || todos[0].Motivo != "Nossa Senhora da Luz dos Pinhais" {
		t.Fatalf("locais = %+v", todos)
	}
	// Estadual não pode ficar com município: o CHECK do banco recusa.
	ruim := f
	ruim.Abrangencia = domain.AbrangenciaEstadual
	if _, err := s.SalvarFeriadoLocal(ctx, ruim, []int64{1}, nil); !errors.Is(err, ErrInvalido) {
		t.Fatalf("estadual com município = %v", err)
	}
	// Excluir no último cliente apaga o manual; trocar a localização tira associações.
	if err := s.ExcluirFeriadoLocalDoCliente(ctx, id, xyz, nil); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir onde já saiu = %v", err)
	}
	if err := s.ExcluirFeriadoLocalDoCliente(ctx, id, 1, nil); err != nil {
		t.Fatal(err)
	}
	if todos, _ := s.FeriadosLocais(ctx); len(todos) != 0 {
		t.Fatalf("manual sem cliente continua: %+v", todos)
	}
	id2, _ := s.SalvarFeriadoLocal(ctx, localPR("Outro", "2026-10-10"), []int64{1}, nil)
	if err := s.TrocarLocalizacao(ctx, TrocaLocalizacao{Remover: map[int64][]int64{1: {id2}},
		Associar: map[int64][]int64{xyz: {id2}}}); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.AssociacoesLocais(ctx); len(a[1]) != 0 || !slices.Equal(a[xyz], []int64{id2}) {
		t.Fatalf("depois da troca = %v", a)
	}
}

func TestPlanilhasEmAberto(t *testing.T) {
	s, _ := abrir(t)
	p, err := s.CriarPlanilha(ctx, planilha("2026-12-16", "2027-01-15"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), nil); err != nil {
		t.Fatal(err)
	}
	m, err := s.PlanilhasEmAberto(ctx, dia("2026-12-16"))
	if err != nil || len(m) != 1 || m[p] != 1 {
		t.Fatalf("em aberto = %v, %v", m, err)
	}
}

// 0007 recria feriado: linhas e marcas dos lançamentos ficam (RN29).
func TestMigracaoLocalizacaoPreservaFeriados(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "timesheet.db")
	db := bancoAte(t, caminho, "0006_feriados")
	antigo := &Store{db: db, cliente: 1}
	linhas := []domain.Lancamento{{Data: dia("2026-11-02"), Ordem: 1}, {Data: dia("2026-11-03"), Ordem: 1}}
	if _, err := antigo.CriarPlanilha(ctx, planilha("2026-10-16", "2026-11-15"), linhas); err != nil {
		t.Fatal(err)
	}
	exec(t, db,
		`INSERT INTO feriado (id, data, motivo, abrangencia, origem) VALUES (7, '2026-11-02', 'Finados', 'nacional', 'calculado')`,
		`UPDATE lancamento SET atividade = 'Feriado', preenchido_feriado_id = 7 WHERE data = '2026-11-02'`)
	marcas := dump(t, db, `SELECT id, preenchido_feriado_id FROM lancamento WHERE preenchido_feriado_id IS NOT NULL`)
	db.Close()
	s, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	if depois := dump(t, s.db, `SELECT id, preenchido_feriado_id FROM lancamento WHERE preenchido_feriado_id IS NOT NULL`); !slices.Equal(marcas, depois) || len(marcas) == 0 {
		t.Fatalf("marcas %v → %v", marcas, depois)
	}
	if f, err := s.Feriado(ctx, 7); err != nil || f.Motivo != "Finados" {
		t.Fatalf("feriado = %+v, %v", f, err)
	}
	// A FK de lancamento segue o nome: apagar o feriado zera a marca.
	exec(t, s.db, `DELETE FROM feriado WHERE id = 7`)
	if n := dump(t, s.db, `SELECT count(*) FROM lancamento WHERE preenchido_feriado_id IS NOT NULL`); n[0] != "0" {
		t.Fatalf("marcas depois de apagar = %v", n)
	}
}
