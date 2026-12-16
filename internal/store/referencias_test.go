package store

import (
	"testing"
	"time"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// 2030: longe das migrações de dados reais do build (RN34).
func refsDe2030() []domain.FeriadoReferencia {
	return []domain.FeriadoReferencia{
		{IDAPI: "pr-1", Data: dia("2030-12-19"), Nome: "Emancipação do Paraná", Abrangencia: domain.AbrangenciaEstadual, UF: "PR"},
		{IDAPI: "cwb-1", Data: dia("2030-09-08"), Nome: "Nossa Senhora da Luz", Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: 4106902},
		{IDAPI: "cwb-f", Data: dia("2030-10-28"), Nome: "Servidor Público", Abrangencia: domain.AbrangenciaMunicipal, UF: "PR", IBGE: 4106902, Facultativo: true},
		{IDAPI: "sp-1", Data: dia("2030-07-09"), Nome: "Revolução", Abrangencia: domain.AbrangenciaEstadual, UF: "SP"},
	}
}

func TestReferenciasCargaEMaterializacao(t *testing.T) {
	s, _ := abrir(t)
	agora := time.Date(2030, 1, 2, 10, 0, 0, 0, time.UTC)
	if em, err := s.UltimaBuscaNaAPI(ctx); err != nil || !em.IsZero() {
		t.Fatalf("sem busca = %v, %v", em, err)
	}
	escopos := []domain.Escopo{domain.EscopoUF("PR"), domain.EscopoMunicipio(4106902)}
	if err := s.GravarReferencias(ctx, 2030, escopos, refsDe2030(), CargaApp, agora); err != nil {
		t.Fatal(err)
	}
	// De novo não duplica.
	if err := s.GravarReferencias(ctx, 2030, escopos, refsDe2030(), CargaApp, agora); err != nil {
		t.Fatal(err)
	}
	carregados, err := s.EscoposCarregados(ctx, 2030)
	if err != nil || len(carregados) != 2 || !carregados["uf:PR"] || carregados["uf:SP"] {
		t.Fatalf("carregados = %v, %v", carregados, err)
	}
	if em, _ := s.UltimaBuscaNaAPI(ctx); !em.Equal(agora) {
		t.Fatalf("última busca = %v", em)
	}

	// Um manual já na data e lugar não ganha cópia da API.
	manual := domain.Feriado{Data: dia("2030-12-19"), Motivo: "Emancipação (meu)", Abrangencia: domain.AbrangenciaEstadual,
		Origem: domain.OrigemManual, UF: "PR"}
	idManual, err := s.SalvarFeriadoLocal(ctx, manual, []int64{1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cliente2, err := s.CriarCliente(ctx, "XYZ", 1)
	if err != nil {
		t.Fatal(err)
	}
	mudou, err := s.MaterializarReferencias(ctx, curitiba, []int64{1, cliente2}, dia("2030-01-01"))
	if err != nil || !mudou {
		t.Fatalf("materializar = %v, %v", mudou, err)
	}
	locais, _ := s.FeriadosLocais(ctx)
	var refs []domain.Feriado
	for _, f := range locais {
		if f.Origem == domain.OrigemReferencia {
			refs = append(refs, f)
		}
	}
	if len(refs) != 2 || refs[0].IDAPI != "cwb-1" || refs[1].IDAPI != "cwb-f" || !refs[1].Facultativo {
		t.Fatalf("referências copiadas = %+v", refs)
	}
	for _, c := range []int64{1, cliente2} {
		if l, _ := s.FeriadosLocaisDoCliente(ctx, c); len(l) < 2 {
			t.Fatalf("cliente %d com %d locais", c, len(l))
		}
	}
	// Excluído num cliente não volta; materializar de novo não muda nada.
	if err := s.ExcluirFeriadoLocalDoCliente(ctx, refs[0].ID, cliente2, nil); err != nil {
		t.Fatal(err)
	}
	if mudou, err := s.MaterializarReferencias(ctx, curitiba, []int64{1, cliente2}, dia("2030-01-01")); err != nil || mudou {
		t.Fatalf("segunda vez = %v, %v", mudou, err)
	}
	if ex, _ := s.ExcluidosNoCliente(ctx, cliente2); !ex[refs[0].ID] {
		t.Fatal("associação excluída religada")
	}
	// Editado vira manual e guarda o id_api; sem cliente ativo não é apagado (não volta duplicado).
	editado := refs[1]
	editado.Motivo, editado.Origem = "Servidor (editado)", domain.OrigemManual
	if _, err := s.SalvarFeriadoLocal(ctx, editado, []int64{1}, nil); err != nil {
		t.Fatal(err)
	}
	for _, c := range []int64{1, cliente2} {
		if err := s.ExcluirFeriadoLocalDoCliente(ctx, editado.ID, c, nil); err != nil {
			t.Fatal(err)
		}
	}
	if f, err := s.Feriado(ctx, editado.ID); err != nil || f.IDAPI != "cwb-f" || f.Motivo != "Servidor (editado)" {
		t.Fatalf("editado = %+v, %v", f, err)
	}
	if _, err := s.MaterializarReferencias(ctx, curitiba, nil, dia("2030-01-01")); err != nil {
		t.Fatal(err)
	}
	if l, _ := s.FeriadosLocais(ctx); len(l) != len(locais) {
		t.Fatalf("cópia nova do editado: %d → %d", len(locais), len(l))
	}
	// Antes de desde não copia; sem localização não faz nada.
	if mudou, _ := s.MaterializarReferencias(ctx, domain.Municipio{IBGE: 3550308, UF: "SP"}, nil, dia("2030-08-01")); mudou {
		t.Fatal("copiou estadual de SP antes de desde")
	}
	if mudou, err := s.MaterializarReferencias(ctx, domain.Municipio{}, []int64{1}, dia("2030-01-01")); mudou || err != nil {
		t.Fatalf("sem localização = %v, %v", mudou, err)
	}
	if f, _ := s.Feriado(ctx, idManual); f.Origem != domain.OrigemManual {
		t.Fatal("manual sobreposto")
	}
}
