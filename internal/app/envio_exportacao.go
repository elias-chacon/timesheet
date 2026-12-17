package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/elias-chacon/timesheet/internal/domain"
	"github.com/elias-chacon/timesheet/internal/email"
	"github.com/elias-chacon/timesheet/internal/store"
)

// EnviarSMTP entrega a mensagem pelo SMTP (email.Enviar; dublê no e2e).
type EnviarSMTP func(context.Context, email.Servidor, email.Mensagem) error

// AbrirNoPrograma abre o arquivo no programa padrão do sistema (o .eml no
// cliente de e-mail, RN50; dublê no e2e).
type AbrirNoPrograma func(caminho string) error

// EnvioDoEmail é o que a exportação precisa para enviar (RF36): a senha do
// SMTP no cofre, o envio e quem abre o .eml.
type EnvioDoEmail struct {
	Cofre  CofreChave
	Enviar EnviarSMTP
	Abrir  AbrirNoPrograma
}

// estadoEnvio guarda a pasta temporária dos .eml, apagada ao fechar (RNF16).
type estadoEnvio struct {
	EnvioDoEmail
	mu    sync.Mutex
	pasta string
}

// ComEnvio liga o envio por e-mail à exportação (função, não método, para
// não virar binding do Wails).
func ComEnvio(s *ExportacaoService, e EnvioDoEmail) *ExportacaoService {
	s.envio = &estadoEnvio{EnvioDoEmail: e}
	return s
}

// ServiceShutdown apaga os .eml temporários (RNF16).
func (s *ExportacaoService) ServiceShutdown() error {
	if s.envio == nil {
		return nil
	}
	s.envio.mu.Lock()
	defer s.envio.mu.Unlock()
	if s.envio.pasta == "" {
		return nil
	}
	err := os.RemoveAll(s.envio.pasta)
	s.envio.pasta = ""
	return err
}

// DestinatarioEnvio é uma opção do combo "Enviar para" (RF36).
type DestinatarioEnvio struct {
	ID        int64  `json:"id"`
	Nome      string `json:"nome"`
	Email     string `json:"email"`
	Principal bool   `json:"principal"`
}

// OpcaoEnvio é a seção "Enviar por e-mail" do modal Exportar (RF36): só em
// período encerrado (RN48); Motivo diz por que o checkbox está desabilitado.
type OpcaoEnvio struct {
	Encerrado     bool                `json:"encerrado"`
	Modo          string              `json:"modo"` // smtp ou cliente
	Destinatarios []DestinatarioEnvio `json:"destinatarios"`
	Motivo        string              `json:"motivo"`
}

// ResultadoEnvio diz o que aconteceu com o e-mail depois do xlsx (RF37).
type ResultadoEnvio struct {
	Para    string `json:"para"`    // e-mail do destinatário; vazio = não pediu envio
	Enviado bool   `json:"enviado"` // SMTP entregou (planilha marcada como enviada)
	Aberto  bool   `json:"aberto"`  // .eml aberto no cliente de e-mail (falta Marcar como enviada)
	Erro    string `json:"erro"`    // motivo da falha; o xlsx continua exportado
}

// Motivos do checkbox desabilitado (RF36).
const (
	motivoSemEmail        = "Informe seu e-mail na aba Colaborador"
	motivoSemSMTP         = "Configure o servidor SMTP na aba Colaborador"
	motivoSemSenha        = "Salve a senha do SMTP na aba Colaborador"
	motivoSemDestinatario = "Este cliente não tem destinatário"
	motivoSemModelo       = "Este cliente não tem modelo de e-mail"
	motivoSemEnvio        = "Envio por e-mail indisponível"
)

// encerrado diz se o período acabou antes de hoje (RN48).
func (s *ExportacaoService) encerrado(p domain.Planilha) bool {
	return domain.Dia(p.Fim).Before(domain.Dia(s.agora()))
}

// opcaoEnvio monta a seção do modal para a planilha p do cliente de st.
func (s *ExportacaoService) opcaoEnvio(ctx context.Context, st *store.Store, p domain.Planilha) (OpcaoEnvio, error) {
	o := OpcaoEnvio{Encerrado: s.encerrado(p), Destinatarios: []DestinatarioEnvio{}}
	if !o.Encerrado {
		return o, nil
	}
	config, err := st.Envio(ctx)
	if err != nil {
		return o, err
	}
	o.Modo = config.Modo
	destinatarios, err := st.DestinatariosDoCliente(ctx)
	if err != nil {
		return o, err
	}
	for _, d := range destinatarios {
		o.Destinatarios = append(o.Destinatarios, DestinatarioEnvio{ID: d.ID, Nome: d.Nome, Email: d.Email,
			Principal: d.Clientes[0].Principal})
	}
	o.Motivo, err = s.motivoSemEnvio(ctx, st, config, len(destinatarios) > 0)
	return o, err
}

// motivoSemEnvio devolve o que falta para enviar, ou "" se nada falta.
func (s *ExportacaoService) motivoSemEnvio(ctx context.Context, st *store.Store, config domain.ConfigEnvio, temDestinatario bool) (string, error) {
	if s.envio == nil {
		return motivoSemEnvio, nil
	}
	colaborador, err := st.Colaborador(ctx)
	if err != nil {
		return "", err
	}
	if colaborador.Email == "" {
		return motivoSemEmail, nil
	}
	if config.Modo == domain.EnvioSMTP {
		if config.Servidor == "" {
			return motivoSemSMTP, nil
		}
		senha, err := s.envio.Cofre.Ler()
		if err != nil {
			return "", fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
		}
		if senha == "" {
			return motivoSemSenha, nil
		}
	}
	if !temDestinatario {
		return motivoSemDestinatario, nil
	}
	if _, ok, err := st.ModeloDoCliente(ctx, st.Cliente()); err != nil || !ok {
		return motivoSemModelo, err
	}
	return "", nil
}

// enviarEmail envia ou abre o e-mail da planilha exportada (RF36, RF37):
// erro de envio vai no resultado, porque o xlsx já foi gravado.
func (s *ExportacaoService) enviarEmail(ctx context.Context, st *store.Store, p domain.Planilha, destinatarioID int64,
	arquivo string, xlsx []byte) ResultadoEnvio {
	msg, modo, err := s.mensagem(ctx, st, p, destinatarioID, arquivo, xlsx)
	r := ResultadoEnvio{Para: msg.Para.Email}
	if err != nil {
		r.Erro = err.Error()
		return r
	}
	if modo == domain.EnvioCliente {
		if err := s.abrirRascunho(msg, arquivo); err != nil {
			r.Erro = "não foi possível abrir o e-mail: " + err.Error()
			return r
		}
		r.Aberto = true
		return r
	}
	servidor, err := s.servidorSMTP(ctx, st)
	if err == nil {
		err = s.envio.Enviar(ctx, servidor, msg)
	}
	if err != nil {
		r.Erro = mensagemSMTP(err)
		return r
	}
	if err := st.MarcarEnviada(ctx, p.ID, msg.Para.Email, s.agora()); err != nil {
		r.Erro = "enviado, mas não foi possível marcar a planilha: " + err.Error()
	}
	r.Enviado = true
	return r
}

// mensagem monta o e-mail: modelo do cliente preenchido, imagens embutidas
// e o xlsx anexo (RN45, RN47), do colaborador para o destinatário escolhido.
func (s *ExportacaoService) mensagem(ctx context.Context, st *store.Store, p domain.Planilha, destinatarioID int64,
	arquivo string, xlsx []byte) (email.Mensagem, string, error) {
	opcao, err := s.opcaoEnvio(ctx, st, p)
	if err != nil {
		return email.Mensagem{}, "", err
	}
	if !opcao.Encerrado {
		return email.Mensagem{}, "", errors.New("só período encerrado pode ser enviado")
	}
	var dest *DestinatarioEnvio
	for i := range opcao.Destinatarios {
		if opcao.Destinatarios[i].ID == destinatarioID {
			dest = &opcao.Destinatarios[i]
		}
	}
	if dest == nil {
		return email.Mensagem{}, "", errors.New("destinatário não é deste cliente")
	}
	msg := email.Mensagem{Para: email.Pessoa{Nome: dest.Nome, Email: dest.Email}, Data: s.agora()}
	if opcao.Motivo != "" {
		return msg, "", errors.New(opcao.Motivo)
	}
	modelo, _, err := st.ModeloDoCliente(ctx, st.Cliente())
	if err != nil {
		return msg, "", err
	}
	padrao, err := st.Padrao(ctx)
	if err != nil {
		return msg, "", err
	}
	d, err := s.dadosDoEmail(ctx, st, padrao, p)
	if err != nil {
		return msg, "", err
	}
	d.Arquivo, d.Destinatario = arquivo, dest.Nome
	if msg.Assunto, err = domain.PreencherEmail(modelo.Assunto, d, false); err != nil {
		return msg, "", fmt.Errorf("assunto do modelo %s: %w", modelo.Nome, err)
	}
	corpo, err := domain.PreencherEmail(modelo.Corpo, d, true)
	if err != nil {
		return msg, "", fmt.Errorf("corpo do modelo %s: %w", modelo.Nome, err)
	}
	msg.HTML = documentoHTML(corpo)
	colaborador, err := st.Colaborador(ctx)
	if err != nil {
		return msg, "", err
	}
	msg.De = email.Pessoa{Nome: colaborador.Nome, Email: colaborador.Email}
	for _, img := range modelo.Imagens {
		msg.Imagens = append(msg.Imagens, email.Inline{Cid: img.Cid, Mime: img.Mime, Conteudo: img.Conteudo})
	}
	msg.Anexo = email.Anexo{Nome: arquivo, Conteudo: xlsx}
	return msg, opcao.Modo, nil
}

// estiloQuill dá às classes do editor (alinhamento, recuo) o efeito delas no
// e-mail, onde o CSS do Quill não existe.
const estiloQuill = `.ql-align-center{text-align:center}.ql-align-right{text-align:right}` +
	`.ql-align-justify{text-align:justify}.ql-indent-1{padding-left:3em}.ql-indent-2{padding-left:6em}`

func documentoHTML(corpo string) string {
	return `<!DOCTYPE html><html><head><meta charset="utf-8"><style>` + estiloQuill +
		`</style></head><body style="font-family:Segoe UI,Arial,sans-serif;font-size:14px">` + corpo + `</body></html>`
}

// servidorSMTP lê a configuração e a senha do cofre (RNF15).
func (s *ExportacaoService) servidorSMTP(ctx context.Context, st *store.Store) (email.Servidor, error) {
	config, err := st.Envio(ctx)
	if err != nil {
		return email.Servidor{}, err
	}
	usuario := config.Usuario
	if usuario == "" {
		c, err := st.Colaborador(ctx)
		if err != nil {
			return email.Servidor{}, err
		}
		usuario = c.Email
	}
	senha, err := s.envio.Cofre.Ler()
	if err != nil {
		return email.Servidor{}, fmt.Errorf("não foi possível ler o cofre de senhas: %w", err)
	}
	return email.Servidor{Host: config.Servidor, Porta: config.Porta, Seguranca: config.Seguranca,
		Usuario: usuario, Senha: senha}, nil
}

// abrirRascunho grava o .eml na pasta temporária do app e abre (RN50).
func (s *ExportacaoService) abrirRascunho(msg email.Mensagem, arquivo string) error {
	pasta, err := s.pastaRascunhos()
	if err != nil {
		return err
	}
	var b bytes.Buffer
	if err := email.GravarRascunho(&b, msg); err != nil {
		return err
	}
	caminho := filepath.Join(pasta, strings.TrimSuffix(arquivo, filepath.Ext(arquivo))+".eml")
	if err := os.WriteFile(caminho, b.Bytes(), 0o600); err != nil {
		return err
	}
	return s.envio.Abrir(caminho)
}

func (s *ExportacaoService) pastaRascunhos() (string, error) {
	s.envio.mu.Lock()
	defer s.envio.mu.Unlock()
	if s.envio.pasta == "" {
		pasta, err := os.MkdirTemp("", "timesheet-email-")
		if err != nil {
			return "", err
		}
		s.envio.pasta = pasta
	}
	return s.envio.pasta, nil
}

// MarcarEnviada é o "Marcar como enviada" depois de abrir o e-mail no
// cliente do computador (P45): só período encerrado (RN48, RN49).
func (s *ExportacaoService) MarcarEnviada(ctx context.Context, planilhaID int64, para string) error {
	st, err := s.banco.store()
	if err != nil {
		return err
	}
	p, err := st.Planilha(ctx, planilhaID)
	if err != nil {
		return err
	}
	if !s.encerrado(p) {
		return errors.New("só período encerrado pode ser marcado como enviado")
	}
	para = strings.TrimSpace(para)
	if para == "" {
		return errors.New("informe para quem foi enviado")
	}
	return st.MarcarEnviada(ctx, planilhaID, para, s.agora())
}

// mensagemSMTP traduz os erros do SMTP para o usuário (RF34, RF37).
func mensagemSMTP(err error) string {
	switch {
	case errors.Is(err, email.ErrAutenticacao):
		return "Usuário ou senha inválidos"
	case errors.Is(err, email.ErrCifra):
		return "O servidor não aceitou conexão cifrada (confira a segurança e a porta)"
	case errors.Is(err, email.ErrSemResposta):
		return "Servidor SMTP sem resposta (confira o nome, a porta e a rede)"
	}
	return strings.TrimPrefix(err.Error(), "falha no SMTP: ")
}

// EnviarSMTPE2E imita o envio no e2e, sem rede (RNF16): as regras de
// TestarSMTPE2E e, aceito, grava a mensagem em "smtp-enviado.eml" na pasta
// da exportação do e2e, para o teste conferir.
func EnviarSMTPE2E(getenv func(string) string) EnviarSMTP {
	return func(ctx context.Context, srv email.Servidor, m email.Mensagem) error {
		if err := TestarSMTPE2E(ctx, srv); err != nil {
			return err
		}
		var b bytes.Buffer
		if err := email.Gravar(&b, m); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(getenv(VariavelDirExportacaoE2E), "smtp-enviado.eml"), b.Bytes(), 0o600)
	}
}

// AbrirNoProgramaE2E não abre programa no e2e: copia o .eml para a pasta da
// exportação do e2e como "aberto.eml", para o teste conferir.
func AbrirNoProgramaE2E(getenv func(string) string) AbrirNoPrograma {
	return func(caminho string) error {
		b, err := os.ReadFile(caminho)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(getenv(VariavelDirExportacaoE2E), "aberto.eml"), b, 0o600)
	}
}
