import { Injectable } from '@angular/core';
import { Events } from '@wailsio/runtime';

import {
  AbaFeriados as AbaFeriadosGo,
  ChaveFeriados,
  ChaveFeriadosService,
  ResultadoBusca as ResultadoBuscaGo,
  DeteccaoTela,
  DiferencasLocalizacao as DiferencasLocalizacaoGo,
  EstadoTela,
  FeriadoDiferenca,
  FeriadoLocalTela as FeriadoLocalTelaGo,
  LocalizacaoService,
  MunicipioTela,
  OpcaoReplicacao,
  PedidoLocalizacao,
  AbaAnalisada as AbaAnalisadaGo,
  AnaliseImportacao as AnaliseImportacaoGo,
  ClienteService,
  Clientes as ClientesGo,
  ConflitoDia as ConflitoDiaGo,
  EscolhaImportacao,
  LinhaResumo,
  ConfigJira,
  ConfigNotificacoes,
  ConfigPadrao as ConfigPadraoGo,
  ConfigSistema,
  Colaborador,
  ColaboradorService,
  DesktopService,
  Envio,
  EnvioService,
  ModeloEmail as ModeloEmailGo,
  ModeloEmailService,
  PreviaEmail,
  DiaDeHoje,
  Destinatario as DestinatarioGo,
  DestinatarioService,
  DiaPainel,
  ExportacaoService,
  FeriadoService,
  FeriadoTela,
  FeriasTela,
  LembreteService,
  Linha,
  OpcaoExportacao as OpcaoExportacaoGo,
  OpcaoEnvio as OpcaoEnvioGo,
  DestinatarioEnvio,
  PadraoService,
  Painel as PainelGo,
  PlanilhaService,
  RotuloPadrao,
  PreviaHoras,
  ResultadoExportacao,
  ResultadoFeriados as ResultadoFeriadosGo,
  ResumoPlanilha,
  SistemaService,
  ImportacaoService,
  JiraService,
  ResultadoImportacao as ResultadoImportacaoGo,
  Sugestoes as SugestoesGo,
  VinculoDestinatario,
} from '../../../bindings/github.com/elias-chacon/timesheet/internal/app';

export type {
  Colaborador,
  Envio,
  PreviaEmail,
  ChaveFeriados,
  SituacaoChave,
  DeteccaoTela,
  FeriadoDiferenca,
  EstadoTela,
  FeriadosClienteTela,
  MunicipioTela,
  OpcaoReplicacao,
  PedidoLocalizacao,
  FeriadoTela,
  FeriasTela,
  Cabecalho,
  Cliente,
  EscolhaImportacao,
  LinhaResumo,
  ConfigJira,
  ConfigNotificacoes,
  SituacaoJira,
  SugestaoTicket,
  ConfigSistema,
  DiaDeHoje,
  ResultadoEnvio,
  ResultadoExportacao,
  DestinatarioEnvio,
  DiaPainel,
  IndicadoresPainel,
  Linha,
  PreviaHoras,
  ResumoPlanilha,
  RotuloPadrao,
  VinculoDestinatario,
} from '../../../bindings/github.com/elias-chacon/timesheet/internal/app';

/** Aba Feriados (RF23, RF25) com listas sempre presentes. */
/** Feriado estadual ou municipal do cliente (RF23) com a lista sempre presente. */
export type FeriadoLocalTela = Omit<FeriadoLocalTelaGo, 'clientes'> & { clientes: string[] };

/** Aba Feriados (RF22, RF23, RF25, RF31) com listas sempre presentes. */
export type AbaFeriados = Omit<
  AbaFeriadosGo,
  'estados' | 'nacionais' | 'locais' | 'ferias' | 'pendentes'
> & {
  estados: EstadoTela[];
  nacionais: FeriadoTela[];
  locais: FeriadoLocalTela[];
  ferias: FeriasTela[];
  /** Escopos da localização do cliente sem feriados do ano carregados (RN35): "Curitiba/PR". */
  pendentes: string[];
};

/** Janela de diferenças ao trocar a localização (RF30) com listas sempre presentes. */
export type DiferencasLocalizacao = Omit<
  DiferencasLocalizacaoGo,
  'saem' | 'entram' | 'ficam' | 'clientes' | 'avisos'
> & {
  saem: FeriadoDiferenca[];
  entram: FeriadoDiferenca[];
  ficam: FeriadoDiferenca[];
  clientes: string[];
  /** Da busca na feriadosapi (RF30, RN35): sem chave, fora do plano… */
  avisos: string[];
};

function feriadoLocal(f: FeriadoLocalTelaGo): FeriadoLocalTela {
  return { ...f, clientes: f.clientes ?? [] };
}

/** Resumo do preenchimento automático (RF26) com a lista sempre presente. */
export type ResultadoFeriados = Omit<ResultadoFeriadosGo, 'naoAlterados'> & {
  naoAlterados: string[];
};

function resultadoFeriados(r: ResultadoFeriadosGo): ResultadoFeriados {
  return { ...r, naoAlterados: r.naoAlterados ?? [] };
}

/** Buscar na API (RF24): quantos entraram, avisos e o preenchimento. */
export type ResultadoBusca = Omit<ResultadoBuscaGo, 'avisos' | 'preenchido'> & {
  avisos: string[];
  preenchido: ResultadoFeriados;
};

/** URL fixa da feriadosapi (RF28): não é gravada nem editável. */
export const URL_FERIADOSAPI = 'https://feriadosapi.com/api/v1';

/** Cadastro grátis da feriadosapi, para obter a chave (RN37). */
export const PAGINA_CHAVE_FERIADOS = 'https://feriadosapi.com/signup';

/** Evento do Go quando a busca em segundo plano preencheu dias (app.EventoFeriados, RN35). */
export const EVENTO_FERIADOS = 'timesheet:feriados';

/** Dado do evento: o Go manda o ResultadoFeriados em JSON. */
export function resultadoDoEvento(dado: unknown): ResultadoFeriados | null {
  try {
    const r = (typeof dado === 'string' ? JSON.parse(dado) : dado) as ResultadoFeriadosGo | null;
    return r && typeof r.preenchidos === 'number' ? resultadoFeriados(r) : null;
  } catch {
    return null;
  }
}

/**
 * Aviso do preenchimento (RF26): "N dias preenchidos; M dias com lançamento
 * não alterados (datas)"; sem mudança, "Planilhas já estavam em dia".
 */
export function avisoDeFeriados(r: ResultadoFeriados, inicio = ''): string {
  const plural = (n: number, um: string, varios: string) => `${n} ${n === 1 ? um : varios}`;
  const partes: string[] = [];
  if (r.preenchidos > 0) {
    partes.push(plural(r.preenchidos, 'dia preenchido', 'dias preenchidos'));
  }
  if (r.limpos > 0) {
    partes.push(plural(r.limpos, 'dia limpo', 'dias limpos'));
  }
  if (r.naoAlterados.length > 0) {
    partes.push(
      `${plural(r.naoAlterados.length, 'dia com lançamento não alterado', 'dias com lançamento não alterados')} (${r.naoAlterados.join(', ')})`,
    );
  }
  const texto = partes.length > 0 ? partes.join('; ') : 'planilhas já estavam em dia';
  return inicio ? `${inicio}: ${texto}` : texto.charAt(0).toUpperCase() + texto.slice(1);
}

/**
 * Modal "Exportar xlsx" (RF27): escolha gravada, abas do ano, a aberta primeiro
 * (RN36), e a seção Enviar por e-mail do período encerrado (RF36).
 */
export type OpcaoExportacao = Omit<OpcaoExportacaoGo, 'abas' | 'envio'> & {
  abas: string[];
  envio: OpcaoEnvio;
};

/** Seção Enviar por e-mail (RF36): destinatários do cliente, o principal primeiro. */
export type OpcaoEnvio = Omit<OpcaoEnvioGo, 'destinatarios'> & {
  destinatarios: DestinatarioEnvio[];
};

/** Sem seção de envio: período em aberto (RN48). */
export function envioFechado(): OpcaoEnvio {
  return { encerrado: false, modo: '', destinatarios: [], motivo: '' };
}

/** Padrão da planilha com listas sempre presentes. */
export type ConfigPadrao = Omit<ConfigPadraoGo, 'rotulos' | 'projetosSistemas'> & {
  rotulos: RotuloPadrao[];
  projetosSistemas: string[];
};

function padraoDoGo(c: ConfigPadraoGo): ConfigPadrao {
  return { ...c, rotulos: c.rotulos ?? [], projetosSistemas: c.projetosSistemas ?? [] };
}

/** Painel com listas sempre presentes (slice nil do Go chega como null). */
export type Painel = Omit<PainelGo, 'dias' | 'linhas'> & { dias: DiaPainel[]; linhas: Linha[] };

export function painelDoGo(p: PainelGo): Painel {
  return { ...p, dias: p.dias ?? [], linhas: p.linhas ?? [] };
}

/** Sugestões do Ticket com listas sempre presentes (RF19). */
export type Sugestoes = Omit<SugestoesGo, 'jira' | 'recentes'> & {
  jira: NonNullable<SugestoesGo['jira']>;
  recentes: NonNullable<SugestoesGo['recentes']>;
};

function sugestoesDoGo(s: SugestoesGo): Sugestoes {
  return { ...s, jira: s.jira ?? [], recentes: s.recentes ?? [] };
}

/** Dia preenchido no app e na aba com dados diferentes (RN26). */
export type ConflitoDia = Omit<ConflitoDiaGo, 'app' | 'xlsx'> & {
  app: LinhaResumo[];
  xlsx: LinhaResumo[];
};

/** Aba do xlsx na análise; conflitos só em período que já existe (RN26). */
export type AbaAnalisada = Omit<AbaAnalisadaGo, 'conflitos'> & { conflitos: ConflitoDia[] };

/** Análise do xlsx a importar, com listas sempre presentes (RF12, RN09, RN26). */
export type AnaliseImportacao = Omit<
  AnaliseImportacaoGo,
  'abas' | 'ocorrencias' | 'projetosNovos'
> & {
  abas: AbaAnalisada[];
  ocorrencias: NonNullable<AnaliseImportacaoGo['ocorrencias']>;
  projetosNovos: string[];
};

/** O que a importação gravou. */
export type ResultadoImportacao = Omit<ResultadoImportacaoGo, 'projetosIncluidos'> & {
  projetosIncluidos: string[];
};

/** Destinatário com os clientes amarrados sempre presentes (RF07, DT-24). */
export type Destinatario = Omit<DestinatarioGo, 'clientes'> & { clientes: VinculoDestinatario[] };

function destinatarioDoGo(d: DestinatarioGo): Destinatario {
  return { ...d, clientes: d.clientes ?? [] };
}

/** Clientes com a lista sempre presente (RF21). */
export type Clientes = Omit<ClientesGo, 'clientes'> & {
  clientes: NonNullable<ClientesGo['clientes']>;
};

function clientesDoGo(c: ClientesGo): Clientes {
  return { ...c, clientes: c.clientes ?? [] };
}

/** Página da Atlassian onde o dono da conta cria o token (RN24; domain.PaginaTokensAtlassian). */
export const PAGINA_TOKENS = 'https://id.atlassian.com/manage-profile/security/api-tokens';

/** Evento do Go com um pedido da bandeja ou do toast (app.EventoPedido). */
export const EVENTO_PEDIDO = 'janela:pedido';

/** Pedidos da bandeja e do toast à tela (RF14, RF16; app.Pedido*). */
export type Pedido = 'abrir-dia' | 'configuracoes:notificacoes' | 'exportar-fechado';

const PEDIDOS: readonly string[] = ['abrir-dia', 'configuracoes:notificacoes', 'exportar-fechado'];

function comoPedido(valor: unknown): Pedido | null {
  return typeof valor === 'string' && PEDIDOS.includes(valor) ? (valor as Pedido) : null;
}

/** Único ponto do frontend que chama os bindings do Wails (Diretriz 1.3). */
/** Modelo de e-mail (RF35): corpo com as imagens em data:. */
export interface ModeloEmail extends Omit<ModeloEmailGo, 'clientes'> {
  clientes: number[];
}

/** Campos do Assunto e do Corpo do modelo de e-mail (RN45), na ordem de domain.CamposDoEmail. */
export const CAMPOS_DO_EMAIL = [
  'nome-colaborador',
  'nome-arquivo',
  'inicio',
  'fim',
  'cliente',
  'nome-destinatario',
] as const;

function modeloDoGo(m: ModeloEmailGo): ModeloEmail {
  return { ...m, clientes: m.clientes ?? [] };
}

/** Envio do banco novo: cliente de e-mail do computador (RN50). */
export function envioVazio(): Envio {
  return {
    modo: 'cliente',
    servidor: '',
    porta: 587,
    seguranca: 'starttls',
    usuario: '',
    senhaSalva: false,
  };
}

@Injectable({ providedIn: 'root' })
export class TimesheetApi {
  /** Versão 1.MINOR.BUILD embutida no executável (RNF08). */
  versao(): Promise<string> {
    return SistemaService.Versao();
  }

  /** Clientes por nome e o selecionado (RF21). */
  async clientes(): Promise<Clientes> {
    return clientesDoGo(await ClienteService.Clientes());
  }

  /** Troca o cliente: tudo o que o app lê e grava passa a ser dele (RN27). */
  async selecionarCliente(id: number): Promise<Clientes> {
    return clientesDoGo(await ClienteService.Selecionar(id));
  }

  /** Inclui o cliente, com cópia do padrão do selecionado ou em branco; devolve o ID. */
  criarCliente(nome: string, copiarPadrao: boolean): Promise<number> {
    return ClienteService.Criar(nome, copiarPadrao);
  }

  renomearCliente(id: number, nome: string): Promise<void> {
    return ClienteService.Renomear(id, nome);
  }

  /** Exclui com tudo o que é do cliente; excluir o selecionado seleciona outro. */
  async excluirCliente(id: number): Promise<Clientes> {
    return clientesDoGo(await ClienteService.Excluir(id));
  }

  /** Períodos do mais recente ao mais antigo (RF05). */
  async planilhas(): Promise<ResumoPlanilha[]> {
    return (await PlanilhaService.Planilhas()) ?? [];
  }

  /** Cria a planilha do período seguinte ao último (RF02). */
  novaPlanilha(): Promise<ResumoPlanilha> {
    return PlanilhaService.NovaPlanilha();
  }

  /** Cabeçalho, indicadores, faixa de dias e linhas da planilha (RF04). */
  async painel(planilhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.Painel(planilhaId));
  }

  /** Grava a linha (RN02–RN04) e devolve o painel atualizado. */
  async salvarLinha(linha: Linha): Promise<Painel> {
    return painelDoGo(await PlanilhaService.SalvarLinha(linha));
  }

  /** Nova linha vazia na mesma data (RF06). */
  async dividirDia(linhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.DividirDia(linhaId));
  }

  /** Exclui a linha; a única do dia é recusada (RN25). */
  async excluirLinha(linhaId: number): Promise<Painel> {
    return painelDoGo(await PlanilhaService.ExcluirLinha(linhaId));
  }

  /** Horas da linha ainda não salva, com o motivo; ajuste inválido em erroAjuste (RN02, RN03). */
  previaHoras(linha: Linha): Promise<PreviaHoras> {
    return PlanilhaService.PreviaHoras(linha);
  }

  /** Ausências na grafia canônica (RN04). */
  async ausencias(): Promise<string[]> {
    return (await PlanilhaService.Ausencias()) ?? [];
  }

  /** Opções do campo Projeto/Sistema. */
  async projetosSistemas(): Promise<string[]> {
    return (await PlanilhaService.ProjetosSistemas()) ?? [];
  }

  /** Padrão da planilha, rótulos e lista de Projetos/Sistemas (RF11). */
  async padrao(): Promise<ConfigPadrao> {
    return padraoDoGo(await PadraoService.Padrao());
  }

  /** Valida e grava o padrão e a lista juntos (RF11). */
  async salvarPadrao(config: ConfigPadrao): Promise<ConfigPadrao> {
    return padraoDoGo(await PadraoService.SalvarPadrao(config));
  }

  /** Colaborador do app: nome e e-mail (RF33, RN43). */
  colaborador(): Promise<Colaborador> {
    return ColaboradorService.Colaborador();
  }

  /** Grava nome e e-mail; o nome vai às planilhas em aberto de todos os clientes. */
  salvarColaborador(colaborador: Colaborador): Promise<Colaborador> {
    return ColaboradorService.SalvarColaborador(colaborador);
  }

  /** Como enviar (RF34): modo, servidor SMTP e se há senha no cofre. */
  envio(): Promise<Envio> {
    return EnvioService.Envio().then((e) => e ?? envioVazio());
  }

  /** Grava o modo e o servidor; senha nova vai ao cofre (vazia = manter a salva). */
  salvarEnvio(envio: Envio, senha: string): Promise<Envio> {
    return EnvioService.SalvarEnvio(envio, senha).then((e) => e ?? envioVazio());
  }

  /** Apaga a senha do SMTP do cofre. */
  removerSenhaSmtp(): Promise<Envio> {
    return EnvioService.RemoverSenha().then((e) => e ?? envioVazio());
  }

  /** Login no SMTP sem enviar nem gravar; senha vazia = a salva. "Conectado" ou erro com o motivo. */
  testarSmtp(envio: Envio, senha: string): Promise<string> {
    return EnvioService.TestarConexao(envio, senha);
  }

  /** Modelos de e-mail por nome, com os clientes amarrados (RF35). */
  modelosEmail(): Promise<ModeloEmail[]> {
    return ModeloEmailService.Modelos().then((l) => (l ?? []).map(modeloDoGo));
  }

  /** Grava o modelo (id 0 = novo); cliente de outro modelo muda para este (RN46). */
  salvarModeloEmail(modelo: ModeloEmail): Promise<ModeloEmail> {
    return ModeloEmailService.SalvarModelo(modelo).then(modeloDoGo);
  }

  /** Apaga o modelo; os clientes dele ficam sem modelo (RN46). */
  excluirModeloEmail(id: number): Promise<void> {
    return ModeloEmailService.ExcluirModelo(id);
  }

  /** Assunto e corpo preenchidos com o cliente selecionado e a planilha da prévia (RN45). */
  previaEmail(assunto: string, corpo: string): Promise<PreviaEmail> {
    return ExportacaoService.PreviaEmail(assunto, corpo);
  }

  /** Todos os destinatários do app por nome, com os clientes amarrados (RF07, DT-24). */
  async destinatarios(): Promise<Destinatario[]> {
    return ((await DestinatarioService.Destinatarios()) ?? []).map(destinatarioDoGo);
  }

  /**
   * Insere (id 0) ou atualiza e troca os clientes amarrados; e-mail inválido ou
   * repetido é recusado pelo Go (RF08).
   */
  async salvarDestinatario(destinatario: Destinatario): Promise<Destinatario> {
    return destinatarioDoGo(await DestinatarioService.SalvarDestinatario(destinatario));
  }

  /** Apaga a pessoa e os vínculos com todos os clientes. */
  excluirDestinatario(id: number): Promise<void> {
    return DestinatarioService.ExcluirDestinatario(id);
  }

  /** Nome que o modelo dá ao xlsx (RN30); modelo inválido rejeita com o motivo. */
  previaDoNome(modelo: string): Promise<string> {
    return ExportacaoService.PreviaDoNome(modelo);
  }

  /** Escolha gravada do cliente e abas do ano da planilha, para o modal (RF27, RN36). */
  async opcaoExportacao(planilhaId: number): Promise<OpcaoExportacao> {
    const o = await ExportacaoService.OpcaoExportacao(planilhaId);
    return {
      ...o,
      abas: o.abas ?? [],
      envio: { ...o.envio, destinatarios: o.envio?.destinatarios ?? [] },
    };
  }

  /**
   * Grava a escolha do modal e exporta o período (RF09, RN08) ou, com ano, as
   * abas do ano (RN36); pergunta onde gravar e cancelar não é erro. Com
   * destinatário (≠ 0), envia ou abre o e-mail com o xlsx (RF36, RF37).
   */
  exportarPlanilha(
    planilhaId: number,
    ano: boolean,
    destinatarioId = 0,
  ): Promise<ResultadoExportacao> {
    return ExportacaoService.ExportarPlanilha(planilhaId, ano, destinatarioId);
  }

  /** "Marcar como enviada" depois de abrir o e-mail no programa (P45, RN49). */
  marcarEnviada(planilhaId: number, para: string): Promise<void> {
    return ExportacaoService.MarcarEnviada(planilhaId, para);
  }

  /** Abre o gerenciador de arquivos com o xlsx exportado selecionado. */
  mostrarNaPasta(caminho: string): Promise<void> {
    return ExportacaoService.MostrarNaPasta(caminho);
  }

  /** Aba Feriados do ano (do corrente em diante, RN42); calcula os nacionais se faltar. */
  async abaFeriados(ano: number): Promise<AbaFeriados> {
    const a = await FeriadoService.AbaFeriados(ano);
    return {
      ...a,
      estados: a.estados ?? [],
      nacionais: a.nacionais ?? [],
      locais: (a.locais ?? []).map(feriadoLocal),
      ferias: a.ferias ?? [],
      pendentes: a.pendentes ?? [],
    };
  }

  /** Inclui (id 0) ou edita feriado nacional e reaplica o preenchimento (RF23, RN33). */
  async salvarFeriado(f: FeriadoTela): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.SalvarFeriado(f));
  }

  /** Exclui o feriado e limpa as linhas automáticas dele (RN32, RN33). */
  async excluirFeriado(id: number): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.ExcluirFeriado(id));
  }

  /** Inclui (id 0) ou edita férias e reaplica o preenchimento (RF25, RN33). */
  async salvarFerias(f: FeriasTela): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.SalvarFerias(f));
  }

  /** Exclui as férias e limpa as linhas automáticas delas (RN33). */
  async excluirFerias(id: number): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.ExcluirFerias(id));
  }

  /** Municípios da UF pelo nome, sem acento (RF22); até 20. */
  async municipios(uf: string, busca: string): Promise<MunicipioTela[]> {
    return (await LocalizacaoService.Municipios(uf, busca)) ?? [];
  }

  /** Detectar localização (RN40): só pré-preenche; nada é gravado. */
  detectarLocalizacao(): Promise<DeteccaoTela> {
    return LocalizacaoService.DetectarLocalizacao();
  }

  /** Janela de diferenças do pedido no ano (RF30), sem gravar. */
  async preverLocalizacao(ped: PedidoLocalizacao, ano: number): Promise<DiferencasLocalizacao> {
    const d = await LocalizacaoService.PreverLocalizacao(ped, ano);
    return {
      ...d,
      saem: d.saem ?? [],
      entram: d.entram ?? [],
      ficam: d.ficam ?? [],
      clientes: d.clientes ?? [],
      avisos: d.avisos ?? [],
    };
  }

  /** Grava a localização e aplica a diferença com os manuais mantidos (RF30, RN33). */
  async salvarLocalizacao(ped: PedidoLocalizacao, manter: number[]): Promise<ResultadoFeriados> {
    return resultadoFeriados(await LocalizacaoService.SalvarLocalizacao(ped, manter));
  }

  /** Opções da modal "Deseja replicar em:" (RF32). */
  async opcoesReplicacao(f: FeriadoLocalTela): Promise<OpcaoReplicacao[]> {
    return (await FeriadoService.OpcoesReplicacao(f)) ?? [];
  }

  /** Inclui (id 0) ou edita feriado local no cliente e nos replicados (RF23, RF32). */
  async salvarFeriadoLocal(f: FeriadoLocalTela, replicar: number[]): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.SalvarFeriadoLocal(f, replicar));
  }

  /** Tira o feriado local só do cliente selecionado (RN41). */
  async excluirFeriadoLocal(id: number): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.ExcluirFeriadoLocal(id));
  }

  /** Chave da feriadosapi (RF28): se há uma no cofre e a situação (RN37); a chave nunca volta. */
  chaveFeriados(): Promise<ChaveFeriados> {
    return ChaveFeriadosService.ChaveFeriados();
  }

  /** Grava a chave no cofre do sistema e busca em segundo plano o que falta (RN35, RN37). */
  salvarChaveFeriados(chave: string): Promise<ChaveFeriados> {
    return ChaveFeriadosService.SalvarChave(chave);
  }

  /** Apaga a chave do cofre: a situação volta a Não configurado (RN37). */
  removerChaveFeriados(): Promise<ChaveFeriados> {
    return ChaveFeriadosService.RemoverChave();
  }

  /** "Conectado" ou erro claro; chave vazia usa a salva; não grava (RF28). */
  testarChaveFeriados(chave: string): Promise<string> {
    return ChaveFeriadosService.TestarChave(chave);
  }

  /** Abre o cadastro da feriadosapi no navegador padrão (RN37). */
  abrirPaginaChave(): Promise<void> {
    return ChaveFeriadosService.AbrirPaginaChave();
  }

  /** Buscar na API (RF24): estaduais e municipais do ano para o cliente selecionado. */
  async buscarNaAPI(ano: number): Promise<ResultadoBusca> {
    const r = await ChaveFeriadosService.BuscarNaAPI(ano);
    return { ...r, avisos: r.avisos ?? [], preenchido: resultadoFeriados(r.preenchido) };
  }

  /** Avisa quando a busca em segundo plano preencheu dias (RN35); devolve como parar. */
  aoCarregarFeriados(callback: (r: ResultadoFeriados) => void): () => void {
    return Events.On(EVENTO_FERIADOS, (evento: { data: unknown }) => {
      const r = resultadoDoEvento(evento.data);
      if (r) {
        callback(r);
      }
    });
  }

  /** Botão "Aplicar feriados e férias" (RF26): reaplica nos períodos atual e futuros. */
  async aplicarFeriados(): Promise<ResultadoFeriados> {
    return resultadoFeriados(await FeriadoService.AplicarFeriados());
  }

  /** Aba Notificações: modo do lembrete, horário e Iniciar com o sistema (RF13). */
  notificacoes(): Promise<ConfigNotificacoes> {
    return LembreteService.Notificacoes();
  }

  /** Valida e grava o lembrete; vale na hora. Modo logon liga Iniciar com o sistema (RN11). */
  salvarNotificacoes(config: ConfigNotificacoes): Promise<ConfigNotificacoes> {
    return LembreteService.SalvarNotificacoes(config);
  }

  /** Mostra o toast agora, sem contar como o lembrete do dia (RF13). */
  testarNotificacao(): Promise<void> {
    return LembreteService.TestarNotificacao();
  }

  /** Planilha (criada se faltar) e linha de hoje para o clique no lembrete (RN14). */
  abrirHoje(): Promise<DiaDeHoje> {
    return PlanilhaService.AbrirHoje();
  }

  /** Aba Sistema: iniciar com o sistema, ícone na bandeja e minimizar para ela (RF17). */
  sistema(): Promise<ConfigSistema> {
    return DesktopService.Sistema();
  }

  /** Valida (RN11, RN16), grava e aplica na hora a aba Sistema (RF17). */
  salvarSistema(config: ConfigSistema): Promise<ConfigSistema> {
    return DesktopService.SalvarSistema(config);
  }

  /** "Exportar xlsx" da bandeja: o período de fim mais recente antes de hoje, com a escolha gravada (RF16, RN36). */
  exportarUltimoFechado(): Promise<ResultadoExportacao> {
    return ExportacaoService.ExportarUltimoFechado();
  }

  /** Pedido da bandeja ou do toast ainda não atendido (o Go guarda até a tela buscar). */
  async proximoPedido(): Promise<Pedido | null> {
    return comoPedido(await DesktopService.ProximoPedido());
  }

  /**
   * Avisa cada pedido da bandeja ou do toast; devolve como parar de ouvir.
   * Busca o guardado no Go (e o esquece); sem ele, usa o que veio no evento.
   */
  aoPedido(callback: (pedido: Pedido) => void): () => void {
    return Events.On(EVENTO_PEDIDO, async (evento: { data: unknown }) => {
      const pedido = (await this.proximoPedido()) ?? comoPedido(evento.data);
      if (pedido) {
        callback(pedido);
      }
    });
  }

  /** Aba Jira: URL, e-mail, JQL, se há token salvo e a situação (RF18, RN22); o token nunca volta. */
  jira(): Promise<ConfigJira> {
    return JiraService.Jira();
  }

  /** Valida (RN23), grava o token novo no cofre do sistema (RN20) e consulta em segundo plano. */
  salvarJira(config: ConfigJira): Promise<ConfigJira> {
    return JiraService.SalvarJira(config);
  }

  /** Apaga o token do cofre e desliga o Jira (RF18). */
  removerToken(): Promise<ConfigJira> {
    return JiraService.RemoverToken();
  }

  /** "Conectado como <nome>" ou erro claro; token vazio usa o salvo (RF18). */
  testarConexao(config: ConfigJira): Promise<string> {
    return JiraService.TestarConexao(config);
  }

  /** Última consulta guardada e Recentes, na hora, sem ir ao Jira (RN21). */
  async sugestoes(): Promise<Sugestoes> {
    return sugestoesDoGo(await JiraService.Sugestoes());
  }

  /** Consulta o Jira (limite 5 s) se a guardada tem mais de 15 min, ou sempre com forcar. */
  async atualizarSugestoes(forcar: boolean): Promise<Sugestoes> {
    return sugestoesDoGo(await JiraService.AtualizarSugestoes(forcar));
  }

  /** Abre a página de tokens da Atlassian no navegador padrão (RF20). */
  abrirPaginaTokens(): Promise<void> {
    return JiraService.AbrirPaginaTokens();
  }

  /** Arquivo > Importar xlsx: pergunta o arquivo e mostra o que entra, sem gravar (RF12, RN09). */
  async analisarImportacao(): Promise<AnaliseImportacao> {
    const a = await ImportacaoService.AnalisarImportacao();
    const abas = (a.abas ?? []).map((aba) => ({
      ...aba,
      conflitos: (aba.conflitos ?? []).map((c) => ({ ...c, app: c.app ?? [], xlsx: c.xlsx ?? [] })),
    }));
    return { ...a, abas, ocorrencias: a.ocorrencias ?? [], projetosNovos: a.projetosNovos ?? [] };
  }

  /**
   * Grava a última análise: períodos novos inteiros; nos existentes, os dias
   * vazios no app e os conflitos em que o usuário escolheu o xlsx (RN26).
   */
  async importar(escolhas: EscolhaImportacao[]): Promise<ResultadoImportacao> {
    const r = await ImportacaoService.Importar(escolhas);
    return { ...r, projetosIncluidos: r.projetosIncluidos ?? [] };
  }

  /** Grava só a lista de Projetos/Sistemas; devolve a lista normalizada. */
  async salvarProjetosSistemas(nomes: string[]): Promise<string[]> {
    return (await PadraoService.SalvarProjetosSistemas(nomes)) ?? [];
  }
}

/** Texto do erro vindo do Go (Wails rejeita com Error ou objeto com message). */
export function mensagemDeErro(erro: unknown): string {
  if (erro instanceof Error) {
    return erro.message;
  }
  if (typeof erro === 'object' && erro !== null && 'message' in erro) {
    return String((erro as { message: unknown }).message);
  }
  return String(erro);
}
