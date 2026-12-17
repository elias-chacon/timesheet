// Package domain reúne as entidades do Timesheet (Especificação §5). As regras de
// negócio (período, horas, lembrete) ficam neste pacote, sem E/S (DT-07).
package domain

import "time"

// FormatoData é como as datas (sem hora) são gravadas e trocadas: AAAA-MM-DD.
const FormatoData = time.DateOnly

// Origem indica como a planilha entrou no banco.
type Origem string

const (
	// OrigemApp é a planilha criada pelo aplicativo (RF02).
	OrigemApp Origem = "app"
	// OrigemImportada veio de um xlsx existente (RF12).
	OrigemImportada Origem = "importada"
)

// Cabecalho são os dados das linhas 3 a 6 da planilha (Padrão da Planilha).
type Cabecalho struct {
	Titulo      string
	Colaborador string
	Projeto     string
	Perfil      string
}

// Logo é a imagem do cabeçalho, guardada uma vez por conteúdo (hash).
type Logo struct {
	ID       int64
	Conteudo []byte
	Mime     string
}

// Padrao é a configuração usada ao criar planilhas (RF11); cada planilha guarda
// uma cópia do cabeçalho, da coluna inicial e da logo (RN05).
type Padrao struct {
	Cabecalho
	ColunaInicial string
	// Rotulos sobrescreve os rótulos padrão (ex.: "colaborador" → "Colaborador").
	Rotulos       map[string]string
	JornadaMin    int
	DirExportacao string
	Logo          *Logo
	LogoFundo     string // cor de fundo da célula da logo, #RRGGBB; vazio = sem cor
	DiaInicio     int    // dia de início do período, 1–28 (RN28); 0 = DiaInicioPadrao
	ModeloArquivo string // modelo do nome do xlsx exportado (RN30); vazio = RN08
	ExportarAno   bool   // exportar também as abas anteriores do ano (RN36)
}

// Planilha é o timesheet de um período (16 → 15 ou o dia do cliente, RN28).
type Planilha struct {
	ID            int64
	Inicio        time.Time
	Fim           time.Time
	Titulo        string
	Cabecalho     Cabecalho
	ColunaInicial string
	LogoID        int64  // 0 = sem logo
	LogoFundo     string // cópia de Padrao.LogoFundo (RN05)
	Origem        Origem
	CriadaEm      time.Time
	EnviadaEm     time.Time // zero = nunca enviada (RN49)
	EnviadaPara   string    // e-mail do último envio
}

// Lancamento é uma linha da planilha; um dia pode ter várias (Ordem).
type Lancamento struct {
	ID             int64
	PlanilhaID     int64
	Data           time.Time
	Ordem          int
	Ajuste         string
	ProjetoSistema string
	Ticket         string
	ElementoPEP    string
	Atividade      string
	Tarefa         string
	// Preenchimento automático (RN33): feriado ou férias que preencheram a
	// linha; zeram quando o usuário edita.
	PreenchidoFeriadoID int64
	PreenchidoFeriasID  int64
}

// Destinatario recebe a planilha (envio futuro, RF07–RF08). É uma pessoa só no
// app, amarrada a zero ou mais clientes (DT-24).
type Destinatario struct {
	ID       int64
	Nome     string
	Email    string
	Clientes []VinculoDestinatario
}

// VinculoDestinatario amarra o destinatário a um cliente; Principal é por
// cliente (RN07).
type VinculoDestinatario struct {
	ClienteID int64
	Principal bool
}

// ModoLembrete é o modo do lembrete diário (RF13).
type ModoLembrete string

const (
	LembreteDesligado ModoLembrete = "desligado"
	LembreteLogon     ModoLembrete = "logon"
	LembreteHorario   ModoLembrete = "horario"
)

// Cliente separa padrão, planilhas, listas e Jira (RF21, RN27).
type Cliente struct {
	ID   int64
	Nome string
}

// ConfigJira é a aba Jira de um cliente (RF18, RN27); o token fica no cofre.
type ConfigJira struct {
	Ativo bool
	URL   string
	Email string
	JQL   string
}

// Preferencias são as configurações do app: Notificações e Sistema (RF13,
// RF17) e o último cliente escolhido (RF21).
type Preferencias struct {
	LembreteModo         ModoLembrete
	LembreteHorario      string // HH:MM
	LembreteAdiarMin     int
	UltimoLembreteEm     string // AAAA-MM-DD
	IniciarComSistema    bool
	MostrarBandeja       bool
	MinimizarParaBandeja bool
	ClienteAtivo         int64
	ToastSegundos        int // toast do app (RNF17); 0 = ToastPadraoSeg
}
