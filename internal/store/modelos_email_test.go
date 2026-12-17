package store

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elias-chacon/timesheet/internal/domain"
)

// Banco novo: modelo Padrão amarrado ao cliente; salvar troca imagens e
// clientes; cliente de outro modelo muda; excluir deixa os clientes sem modelo
// (RF35, RN46, RN47).
func TestModelosEmail(t *testing.T) {
	s, _ := abrir(t)
	lista, err := s.ModelosEmail(ctx)
	if err != nil || len(lista) != 1 || lista[0].Nome != "Padrão" || !reflect.DeepEqual(lista[0].Clientes, []int64{s.Cliente()}) ||
		!strings.Contains(lista[0].Corpo, "{nome-arquivo}") || lista[0].Assunto != "Timesheet {inicio} a {fim}" {
		t.Fatalf("banco novo = %+v, %v", lista, err)
	}
	beta, err := s.CriarCliente(ctx, "Beta", 0) // em branco: entra no modelo do selecionado
	if err != nil {
		t.Fatal(err)
	}
	if m, ok, err := s.ModeloDoCliente(ctx, beta); err != nil || !ok || m.Nome != "Padrão" {
		t.Fatalf("modelo do Beta = %+v, %v, %v", m, ok, err)
	}

	img := domain.ImagemEmail{Cid: "img1", Conteudo: []byte("png"), Mime: "image/png"}
	novo := domain.ModeloEmail{Nome: "Cliente B", Assunto: "TS {fim}", Corpo: `<p>oi</p><img src="cid:img1">`,
		Imagens: []domain.ImagemEmail{img}, Clientes: []int64{beta}}
	id, err := s.SalvarModeloEmail(ctx, novo)
	if err != nil {
		t.Fatal(err)
	}
	m, ok, _ := s.ModeloDoCliente(ctx, beta)
	if !ok || m.ID != id || len(m.Imagens) != 1 || string(m.Imagens[0].Conteudo) != "png" {
		t.Fatalf("Beta mudou para o novo = %+v", m)
	}
	lista, _ = s.ModelosEmail(ctx)
	if len(lista) != 2 || lista[0].Nome != "Cliente B" || !reflect.DeepEqual(lista[1].Clientes, []int64{s.Cliente()}) {
		t.Fatalf("lista = %+v", lista)
	}
	// Cliente copiado leva o modelo do cliente de origem.
	gama, _ := s.CriarCliente(ctx, "Gama", beta)
	if m, _, _ := s.ModeloDoCliente(ctx, gama); m.ID != id {
		t.Fatalf("Gama = %+v", m)
	}

	// Atualizar: sem imagem e só com o cliente 1 (que sai do Padrão); Beta e Gama ficam sem modelo.
	novo.ID, novo.Imagens, novo.Clientes, novo.Corpo = id, nil, []int64{s.Cliente()}, "<p>sem imagem</p>"
	if _, err := s.SalvarModeloEmail(ctx, novo); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.ModeloDoCliente(ctx, beta); ok {
		t.Fatal("Beta deveria ficar sem modelo")
	}
	if m, _, _ := s.ModeloDoCliente(ctx, s.Cliente()); m.ID != id || len(m.Imagens) != 0 {
		t.Fatalf("cliente 1 = %+v", m)
	}

	// Nome repetido sem diferenciar maiúsculas; cliente inexistente; id inexistente.
	if _, err := s.SalvarModeloEmail(ctx, domain.ModeloEmail{Nome: "padrão", Assunto: "a", Corpo: "c"}); !errors.Is(err, ErrDuplicado) {
		t.Fatalf("nome repetido = %v", err)
	}
	if _, err := s.SalvarModeloEmail(ctx, domain.ModeloEmail{Nome: "X", Assunto: "a", Corpo: "c", Clientes: []int64{999}}); !errors.Is(err, ErrInvalido) {
		t.Fatalf("cliente inexistente = %v", err)
	}
	if _, err := s.SalvarModeloEmail(ctx, domain.ModeloEmail{ID: 999, Nome: "Y", Assunto: "a", Corpo: "c"}); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("id inexistente = %v", err)
	}
	if err := s.ExcluirModeloEmail(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.ModeloDoCliente(ctx, s.Cliente()); ok {
		t.Fatal("excluir deixa o cliente sem modelo")
	}
	if err := s.ExcluirModeloEmail(ctx, id); !errors.Is(err, ErrNaoEncontrado) {
		t.Fatalf("excluir de novo = %v", err)
	}
	// Excluir o cliente apaga o vínculo.
	if err := s.ExcluirCliente(ctx, beta); err != nil {
		t.Fatal(err)
	}
}

// A 0012 cria o Padrão amarrado a todos os clientes que já existem (RN46).
func TestMigracaoModeloEmail(t *testing.T) {
	caminho := filepath.Join(t.TempDir(), "timesheet.db")
	antigo := bancoAte(t, caminho, "0011_envio")
	exec(t, antigo, `INSERT INTO cliente (id, nome) VALUES (2, 'B'), (3, 'C')`)
	antigo.Close()
	s, err := Abrir(ctx, caminho)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Fechar()
	if got := dump(t, s.db, `SELECT cliente_id, modelo_id FROM cliente_modelo ORDER BY cliente_id`); !reflect.DeepEqual(got, []string{"1 1", "2 1", "3 1"}) {
		t.Errorf("vínculos = %v", got)
	}
}
