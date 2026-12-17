package email

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	netmail "net/mail"
	"regexp"
	"strings"
	"time"

	mail "github.com/wneessen/go-mail"
)

// MimeXLSX é o tipo do anexo da planilha exportada.
const MimeXLSX = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// Pessoa é um endereço com nome ("Ana <ana@exemplo.test>").
type Pessoa struct {
	Nome  string
	Email string
}

func (p Pessoa) String() string {
	return (&netmail.Address{Name: p.Nome, Address: p.Email}).String()
}

// Inline é uma imagem do corpo, citada no HTML por "cid:<Cid>" (RN47).
type Inline struct {
	Cid      string
	Mime     string
	Conteudo []byte
}

// Anexo é o xlsx exportado.
type Anexo struct {
	Nome     string
	Conteudo []byte
}

// Mensagem é o e-mail do timesheet (RF36): montada uma vez, vai por SMTP ou
// vira .eml para o cliente de e-mail do computador (RN50).
type Mensagem struct {
	De      Pessoa
	Para    Pessoa
	Assunto string
	HTML    string
	Imagens []Inline
	Anexo   Anexo
	Data    time.Time
}

// ErrMensagem é mensagem incompleta (sem remetente, destinatário ou assunto).
var ErrMensagem = errors.New("mensagem de e-mail incompleta")

var (
	reTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	reQuebra = regexp.MustCompile(`(?i)</p>|<br\s*/?>|</li>|</h[1-6]>`)
	reBranco = regexp.MustCompile(`\n{3,}`)
)

// textoSimples é a alternativa em texto do corpo HTML, para clientes sem HTML.
func textoSimples(h string) string {
	t := reQuebra.ReplaceAllString(h, "$0\n")
	t = reTag.ReplaceAllString(t, "")
	t = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">", "&#34;", `"`, "&#39;", "'", "&quot;", `"`, "&nbsp;", " ").Replace(t)
	linhas := strings.Split(t, "\n")
	for i, l := range linhas {
		linhas[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(reBranco.ReplaceAllString(strings.Join(linhas, "\n"), "\n\n"))
}

// montar cria o MIME: HTML + texto, imagens embutidas e o xlsx anexo.
func (m Mensagem) montar() (*mail.Msg, error) {
	if m.De.Email == "" || m.Para.Email == "" || strings.TrimSpace(m.Assunto) == "" {
		return nil, ErrMensagem
	}
	msg := mail.NewMsg(mail.WithNoDefaultUserAgent())
	if err := msg.FromFormat(m.De.Nome, m.De.Email); err != nil {
		return nil, fmt.Errorf("remetente: %w", err)
	}
	if err := msg.To(m.Para.String()); err != nil {
		return nil, fmt.Errorf("destinatário: %w", err)
	}
	msg.Subject(m.Assunto)
	if m.Data.IsZero() {
		msg.SetDate()
	} else {
		msg.SetDateWithValue(m.Data)
	}
	msg.SetMessageID()
	msg.SetBodyString(mail.TypeTextPlain, textoSimples(m.HTML))
	msg.AddAlternativeString(mail.TypeTextHTML, m.HTML)
	for _, img := range m.Imagens {
		ext := ".png"
		if img.Mime == "image/jpeg" {
			ext = ".jpg"
		}
		if err := msg.EmbedReader(img.Cid+ext, bytes.NewReader(img.Conteudo),
			mail.WithFileContentID("<"+img.Cid+">"),
			mail.WithFileContentType(mail.ContentType(img.Mime))); err != nil {
			return nil, fmt.Errorf("imagem %s: %w", img.Cid, err)
		}
	}
	if m.Anexo.Nome != "" {
		if err := msg.AttachReader(m.Anexo.Nome, bytes.NewReader(m.Anexo.Conteudo),
			mail.WithFileContentType(MimeXLSX)); err != nil {
			return nil, fmt.Errorf("anexo: %w", err)
		}
	}
	return msg, nil
}

// GravarRascunho escreve a mensagem como .eml não enviado (X-Unsent: 1), que
// o cliente de e-mail do computador abre pronto para enviar (RN50).
func GravarRascunho(w io.Writer, m Mensagem) error {
	return escrever(w, m, true)
}

// Gravar escreve a mensagem como o SMTP a entrega (o dublê do e2e guarda assim).
func Gravar(w io.Writer, m Mensagem) error {
	return escrever(w, m, false)
}

func escrever(w io.Writer, m Mensagem, rascunho bool) error {
	msg, err := m.montar()
	if err != nil {
		return err
	}
	if rascunho {
		msg.SetGenHeader("X-Unsent", "1")
	}
	_, err = msg.WriteTo(w)
	return err
}

// Enviar entrega a mensagem pelo SMTP do colaborador (RF36), com os erros
// curtos de Testar e "recusado" para o servidor que não aceita a mensagem.
func Enviar(ctx context.Context, s Servidor, m Mensagem) error {
	msg, err := m.montar()
	if err != nil {
		return err
	}
	c, err := s.cliente()
	if err != nil {
		return fmt.Errorf("configuração do SMTP: %w", err)
	}
	ctx, cancelar := context.WithTimeout(ctx, TempoLimite)
	defer cancelar()
	if err := c.DialAndSendWithContext(ctx, msg); err != nil {
		return classificar(err)
	}
	return nil
}
