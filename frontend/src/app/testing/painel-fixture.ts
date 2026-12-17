import { vi } from 'vitest';

import {
  Colaborador,
  AnaliseImportacao,
  ConfigJira,
  ConfigNotificacoes,
  Cliente,
  Clientes,
  ConfigPadrao,
  Destinatario,
  Linha,
  Painel,
  ResumoPlanilha,
  SituacaoJira,
  Sugestoes,
  TimesheetApi,
  Envio,
  envioVazio,
  ModeloEmail,
  ResultadoEnvio,
  envioFechado,
} from '../core/timesheet-api';

/** Linha de teste com os campos que a tela usa. */
export function linha(parcial: Partial<Linha>): Linha {
  return {
    id: 1,
    planilhaId: 1,
    data: '2026-10-16',
    dia: 'sex',
    fimDeSemana: false,
    situacaoDia: 'pendente',
    ausencia: false,
    ordem: 1,
    horas: '',
    ajuste: '',
    projetoSistema: '',
    ticket: '',
    elementoPep: '',
    atividade: '',
    tarefa: '',
    ...parcial,
  } as Linha;
}

export const planilhaOutubro: ResumoPlanilha = {
  id: 1,
  titulo: '16-10-2026 a 15-11-2026',
  inicio: '2026-10-16',
  fim: '2026-11-15',
} as ResumoPlanilha;

export const planilhaNovembro: ResumoPlanilha = {
  id: 2,
  titulo: '16-11-2026 a 15-12-2026',
  inicio: '2026-11-16',
  fim: '2026-12-15',
} as ResumoPlanilha;

/** Painel com um dia com ticket, um fim de semana, uma ausência e um dia pendente. */
export function painel(parcial: Partial<Painel> = {}): Painel {
  return {
    planilha: planilhaOutubro,
    cabecalho: { titulo: 'Timesheet', colaborador: 'Fulano de Tal', projeto: 'XYZ', perfil: 'Dev' },
    logo: '',
    logoFundo: '',
    indicadores: {
      horasLancadas: '08:00',
      horasPrevistas: '16:00',
      minutosLancados: 480,
      minutosPrevistos: 960,
      diasUteis: 3,
      diasComTicket: 1,
      diasEsperados: 2,
      ausencias: 1,
      pendencias: 1,
    },
    dias: [
      { data: '2026-10-16', dia: 'sex', numero: 16, situacao: 'ticket', hoje: false },
      { data: '2026-10-17', dia: 'sáb', numero: 17, situacao: 'fimDeSemana', hoje: false },
      { data: '2026-10-19', dia: 'seg', numero: 19, situacao: 'ausencia', hoje: false },
      { data: '2026-10-20', dia: 'ter', numero: 20, situacao: 'pendente', hoje: true },
    ],
    linhas: [
      linha({
        id: 1,
        data: '2026-10-16',
        situacaoDia: 'ticket',
        horas: '08:00',
        projetoSistema: 'ABC',
        ticket: 'PROJ-7',
        atividade: 'Desenvolvimento',
      }),
      linha({
        id: 2,
        data: '2026-10-17',
        dia: 'sáb',
        fimDeSemana: true,
        situacaoDia: 'fimDeSemana',
      }),
      linha({
        id: 3,
        data: '2026-10-19',
        dia: 'seg',
        situacaoDia: 'ausencia',
        ausencia: true,
        atividade: 'Feriado',
      }),
      linha({ id: 4, data: '2026-10-20', dia: 'ter', situacaoDia: 'pendente' }),
    ],
    ...parcial,
  } as Painel;
}

/** Clientes como o Go devolve; por padrão o cliente 1 da migração, sozinho (RF21). */
export function clientes(
  lista: Cliente[] = [{ id: 1, nome: 'Cliente 1', planilhas: 2 }],
): Clientes {
  return { clientes: lista, selecionado: lista[0]?.id ?? 1 };
}

/** Padrão da planilha como o Go devolve num banco novo, com uma lista. */
export function configPadrao(parcial: Partial<ConfigPadrao> = {}): ConfigPadrao {
  return {
    titulo: 'Timesheet',
    projeto: 'XYZ',
    perfil: 'Dev',
    colunaInicial: 'B',
    jornada: '08:00',
    logo: '',
    logoFundo: '',
    diaInicio: 16,
    modeloArquivo: '',
    rotulos: [
      { chave: 'colaborador', grupo: 'cabecalho', padrao: 'Colaborador', valor: 'Colaborador' },
      { chave: 'projeto', grupo: 'cabecalho', padrao: 'Projeto', valor: 'Projeto' },
      { chave: 'perfil', grupo: 'cabecalho', padrao: 'Perfil', valor: 'Perfil' },
      { chave: 'ajuste', grupo: 'tabela', padrao: '', valor: '' },
      { chave: 'tarefa', grupo: 'tabela', padrao: 'Tarefa', valor: 'Tarefa' },
    ],
    projetosSistemas: ['ABC', 'XYZ'],
    planilhasAtualizadas: 0,
    ...parcial,
  };
}

export const JQL_PADRAO = 'assignee = currentUser() AND updated >= -30d ORDER BY updated DESC';

/** Situação do Jira como o Go devolve. */
export function situacaoJira(parcial: Partial<SituacaoJira> = {}): SituacaoJira {
  return { estado: 'nao-configurado', em: '', ultimaBoa: '', detalhe: '', ...parcial };
}

/** Aba Jira num banco novo: desligado, sem URL nem token. */
export function configJira(parcial: Partial<ConfigJira> = {}): ConfigJira {
  return {
    ativo: false,
    url: '',
    email: '',
    jql: JQL_PADRAO,
    token: '',
    tokenSalvo: false,
    jqlPadrao: JQL_PADRAO,
    situacao: situacaoJira(),
    ...parcial,
  };
}

/** Sugestões do Ticket com uma task em andamento, uma a fazer e um recente. */
export function sugestoes(parcial: Partial<Sugestoes> = {}): Sugestoes {
  return {
    situacao: situacaoJira({
      estado: 'conectado',
      em: '2026-10-20T12:00:00Z',
      ultimaBoa: '2026-10-20T12:00:00Z',
    }),
    jira: [
      {
        ticket: 'ABC-1',
        resumo: '[SR-1- ABC] Ajustar relatório',
        situacao: 'Em andamento',
        categoria: 'indeterminate',
        projetoSistema: 'ABC',
        atividade: '[SR-1- ABC] Ajustar relatório',
      },
      {
        ticket: 'ABC-2',
        resumo: 'Revisar XYZ',
        situacao: 'A fazer',
        categoria: 'new',
        projetoSistema: 'XYZ',
        atividade: 'Revisar XYZ',
      },
    ],
    recentes: [
      {
        ticket: 'PROJ-7',
        resumo: 'Desenvolvimento',
        situacao: '',
        categoria: '',
        projetoSistema: 'ABC',
        atividade: 'Desenvolvimento',
      },
    ],
    ...parcial,
  };
}

/** Aba sem período no banco: nada a comparar (RN26). */
function semMescla() {
  return { existe: false, iguais: 0, soNoApp: 0, doXlsx: 0, conflitos: [] };
}

/** Análise de um xlsx: aba existente com 2 dias vazios no app e 2 conflitos, aba nova, aba fora do padrão e dois descartes. */
export function analiseImportacao(parcial: Partial<AnaliseImportacao> = {}): AnaliseImportacao {
  return {
    cancelado: false,
    arquivo: 'timesheet antigo.xlsx',
    abas: [
      {
        titulo: '16-10-2026 a 15-11-2026',
        linhas: 32,
        descartadas: 2,
        completados: 0,
        ignorada: '',
        existe: true,
        iguais: 26,
        soNoApp: 1,
        doXlsx: 2,
        conflitos: [
          {
            data: '2026-10-20',
            app: [
              {
                ajuste: '',
                projetoSistema: 'ABC',
                ticket: 'APP-1',
                elementoPep: '',
                atividade: 'Do app',
                tarefa: '',
              },
            ],
            xlsx: [
              {
                ajuste: '+1h',
                projetoSistema: 'XYZ',
                ticket: '123456',
                elementoPep: '',
                atividade: 'Suporte',
                tarefa: '',
              },
              {
                ajuste: '',
                projetoSistema: 'ABC',
                ticket: 'ABC-2',
                elementoPep: '',
                atividade: 'Dev',
                tarefa: '',
              },
            ],
          },
          {
            data: '2026-10-21',
            app: [
              {
                ajuste: '',
                projetoSistema: 'ABC',
                ticket: 'APP-2',
                elementoPep: '',
                atividade: 'Outro',
                tarefa: '',
              },
            ],
            xlsx: [
              {
                ajuste: '',
                projetoSistema: 'ABC',
                ticket: 'ABC-3',
                elementoPep: '',
                atividade: 'Dev',
                tarefa: '',
              },
            ],
          },
        ],
      },
      {
        titulo: '16-02-2026 a 15-03-2026',
        linhas: 28,
        descartadas: 0,
        completados: 1,
        ignorada: '',
        ...semMescla(),
      },
      {
        titulo: 'Resumo',
        linhas: 0,
        descartadas: 0,
        completados: 0,
        ignorada: 'sem a tabela do timesheet',
        ...semMescla(),
      },
    ],
    ocorrencias: [
      {
        aba: '16-10-2026 a 15-11-2026',
        linha: 39,
        data: '16/11/2026',
        motivo: 'data fora do período da aba',
        descartada: true,
      },
      {
        aba: '16-10-2026 a 15-11-2026',
        linha: 12,
        data: '19/10/2026',
        motivo: 'ajuste ignorado: "x"',
        descartada: false,
      },
    ],
    projetosNovos: ['DEF'],
    padraoDe: '',
    ...parcial,
  };
}

/** Modelo Padrão do banco novo (migração 0012), amarrado ao cliente 1. */
export function modeloPadrao(): ModeloEmail {
  return {
    id: 1,
    nome: 'Padrão',
    assunto: 'Timesheet {inicio} a {fim}',
    corpo: '<p>Segue {nome-arquivo}</p>',
    clientes: [1],
  };
}

/** Resultado de exportação sem e-mail pedido. */
export function semEnvio(): ResultadoEnvio {
  return { para: '', enviado: false, aberto: false, erro: '' };
}

/** TimesheetApi falso, com respostas configuráveis por teste. */
export function apiFalsa(planilhas: ResumoPlanilha[] = [planilhaOutubro]) {
  return {
    versao: vi.fn().mockResolvedValue('1.0.1'),
    planilhas: vi.fn().mockResolvedValue(planilhas),
    projetosSistemas: vi.fn().mockResolvedValue(['ABC', 'XYZ']),
    ausencias: vi
      .fn()
      .mockResolvedValue(['Férias', 'Feriado', 'Atestado', 'Declaração', 'Sem Atuação']),
    previaHoras: vi.fn().mockResolvedValue({
      horas: '08:00',
      motivo: '8h ÷ 1 linha no dia, sem ajuste',
      erroAjuste: '',
    }),
    painel: vi.fn().mockResolvedValue(painel()),
    novaPlanilha: vi.fn().mockResolvedValue(planilhaNovembro),
    salvarLinha: vi.fn().mockResolvedValue(painel()),
    dividirDia: vi.fn().mockResolvedValue(painel()),
    excluirLinha: vi.fn().mockResolvedValue(painel()),
    padrao: vi.fn().mockResolvedValue(configPadrao()),
    colaborador: vi
      .fn()
      .mockResolvedValue({ nome: 'Fulano de Tal', email: 'fulano@exemplo.test' } as Colaborador),
    salvarColaborador: vi.fn().mockImplementation(async (c: Colaborador) => c),
    envio: vi.fn().mockResolvedValue(envioVazio()),
    salvarEnvio: vi.fn().mockImplementation(async (e: Envio, senha: string) => ({
      ...e,
      senhaSalva: e.senhaSalva || senha !== '',
    })),
    removerSenhaSmtp: vi.fn().mockResolvedValue(envioVazio()),
    testarSmtp: vi.fn().mockResolvedValue('Conectado'),
    modelosEmail: vi.fn().mockResolvedValue([modeloPadrao()]),
    salvarModeloEmail: vi
      .fn()
      .mockImplementation(async (m: ModeloEmail) => ({ ...m, id: m.id || 9 })),
    excluirModeloEmail: vi.fn().mockResolvedValue(undefined),
    previaEmail: vi
      .fn()
      .mockImplementation(async (assunto: string, corpo: string) => ({ assunto, corpo })),
    salvarPadrao: vi.fn().mockImplementation(async (c: ConfigPadrao) => c),
    salvarProjetosSistemas: vi.fn().mockImplementation(async (nomes: string[]) => nomes),
    destinatarios: vi.fn().mockResolvedValue([] as Destinatario[]),
    salvarDestinatario: vi
      .fn()
      .mockImplementation(async (d: Destinatario) => ({ ...d, id: d.id || 99 })),
    excluirDestinatario: vi.fn().mockResolvedValue(undefined),
    abaFeriados: vi.fn().mockResolvedValue({
      ano: 2026,
      anoAtual: 2026,
      estados: [
        { uf: 'PR', nome: 'Paraná' },
        { uf: 'SP', nome: 'São Paulo' },
      ],
      localizacao: { ibge: 4106902, nome: 'Curitiba', uf: 'PR' },
      cliente: {
        nome: 'ABC',
        fonte: 'colaborador',
        municipio: { ibge: 0, nome: '', uf: '' },
        incluirFacultativos: false,
        efetiva: { ibge: 4106902, nome: 'Curitiba', uf: 'PR' },
      },
      variosClientes: true,
      locais: [
        {
          id: 9,
          data: '2026-09-08',
          motivo: 'Nossa Senhora da Luz',
          repete: true,
          abrangencia: 'municipal',
          origem: 'manual',
          facultativo: false,
          local: 'Curitiba/PR',
          clientes: ['XYZ'],
        },
      ],
      nacionais: [
        {
          id: 1,
          data: '2026-02-16',
          motivo: 'Carnaval',
          repete: false,
          origem: 'calculado',
          facultativo: true,
        },
        {
          id: 2,
          data: '2026-11-02',
          motivo: 'Finados',
          repete: false,
          origem: 'calculado',
          facultativo: false,
        },
      ],
      ferias: [
        { id: 5, inicio: '2026-12-21', fim: '2026-12-23', observacao: 'Viagem', diasUteis: 3 },
      ],
      pendentes: [],
    }),
    chaveFeriados: vi.fn().mockResolvedValue({
      chaveSalva: false,
      situacao: { estado: 'nao-configurado', em: '', ultimaBoa: '', ate: '', detalhe: '' },
    }),
    salvarChaveFeriados: vi.fn().mockResolvedValue({
      chaveSalva: true,
      situacao: { estado: 'nao-usada', em: '', ultimaBoa: '', ate: '', detalhe: '' },
    }),
    removerChaveFeriados: vi.fn().mockResolvedValue({
      chaveSalva: false,
      situacao: { estado: 'nao-configurado', em: '', ultimaBoa: '', ate: '', detalhe: '' },
    }),
    testarChaveFeriados: vi.fn().mockResolvedValue('Conectado'),
    abrirPaginaChave: vi.fn().mockResolvedValue(undefined),
    buscarNaAPI: vi.fn().mockResolvedValue({
      entraram: 2,
      avisos: [],
      preenchido: { preenchidos: 1, limpos: 0, naoAlterados: [] },
    }),
    aoCarregarFeriados: vi.fn().mockReturnValue(() => undefined),
    salvarFeriado: vi.fn().mockResolvedValue({ preenchidos: 1, limpos: 0, naoAlterados: [] }),
    excluirFeriado: vi.fn().mockResolvedValue({ preenchidos: 0, limpos: 1, naoAlterados: [] }),
    salvarFerias: vi
      .fn()
      .mockResolvedValue({ preenchidos: 2, limpos: 0, naoAlterados: ['22/12/2026'] }),
    excluirFerias: vi.fn().mockResolvedValue({ preenchidos: 0, limpos: 0, naoAlterados: [] }),
    municipios: vi.fn().mockResolvedValue([
      { ibge: 4106902, nome: 'Curitiba', uf: 'PR' },
      { ibge: 4125506, nome: 'São José dos Pinhais', uf: 'PR' },
    ]),
    detectarLocalizacao: vi.fn().mockResolvedValue({
      municipio: { ibge: 3550308, nome: 'São Paulo', uf: 'SP' },
      uf: 'SP',
      fonte: 'ip',
      mensagem: 'Detectado pelo IP (aproximado). Confira a cidade detectada.',
    }),
    preverLocalizacao: vi.fn().mockResolvedValue({
      abre: true,
      de: 'Curitiba/PR',
      para: 'São Paulo/SP',
      ano: 2026,
      anoAtual: 2026,
      saem: [
        {
          id: 9,
          data: '2026-09-08',
          motivo: 'Nossa Senhora da Luz',
          abrangencia: 'municipal',
          origem: 'manual',
          local: 'Curitiba/PR',
        },
      ],
      entram: [],
      ficam: [],
      clientes: ['ABC'],
      limpos: 1,
      preenchidos: 0,
      avisos: [],
    }),
    salvarLocalizacao: vi.fn().mockResolvedValue({ preenchidos: 0, limpos: 1, naoAlterados: [] }),
    opcoesReplicacao: vi.fn().mockResolvedValue([
      { clienteId: 2, nome: 'XYZ', marcado: false, nota: '', bloqueio: '' },
      {
        clienteId: 3,
        nome: 'DEF',
        marcado: false,
        nota: '(feriados de São Paulo/SP)',
        bloqueio: '',
      },
      {
        clienteId: 4,
        nome: 'GHI',
        marcado: false,
        nota: '',
        bloqueio: "já tem 'Outro' nesta data",
      },
    ]),
    salvarFeriadoLocal: vi.fn().mockResolvedValue({ preenchidos: 1, limpos: 0, naoAlterados: [] }),
    excluirFeriadoLocal: vi.fn().mockResolvedValue({ preenchidos: 0, limpos: 1, naoAlterados: [] }),
    aplicarFeriados: vi.fn().mockResolvedValue({ preenchidos: 0, limpos: 0, naoAlterados: [] }),
    opcaoExportacao: vi.fn().mockResolvedValue({
      exportarAno: false,
      abas: ['16-10-2026 a 15-11-2026', '16-09-2026 a 15-10-2026'],
      envio: envioFechado(),
    }),
    marcarEnviada: vi.fn().mockResolvedValue(undefined),
    exportarPlanilha: vi.fn().mockResolvedValue({
      cancelado: false,
      caminho: 'C:/Docs/timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
      arquivo: 'timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
      envio: semEnvio(),
    }),
    mostrarNaPasta: vi.fn().mockResolvedValue(undefined),
    previaDoNome: vi
      .fn()
      .mockImplementation(async (m: string) =>
        m ? `${m}.xlsx` : 'timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
      ),
    notificacoes: vi.fn().mockResolvedValue({
      modo: 'desligado',
      horario: '',
      iniciarComSistema: false,
      adiarMin: 30,
      toastSegundos: 2,
    }),
    salvarNotificacoes: vi.fn().mockImplementation(async (c: ConfigNotificacoes) => ({
      ...c,
      horario: c.horario.length === 4 ? '0' + c.horario : c.horario,
      iniciarComSistema: c.iniciarComSistema || c.modo === 'logon',
    })),
    testarNotificacao: vi.fn().mockResolvedValue(undefined),
    abrirHoje: vi
      .fn()
      .mockResolvedValue({ planilha: planilhaOutubro, linhaId: 4, criada: false, aviso: '' }),
    sistema: vi.fn().mockResolvedValue({
      iniciarComSistema: false,
      mostrarBandeja: true,
      minimizarParaBandeja: true,
    }),
    salvarSistema: vi.fn().mockImplementation((c: unknown) => Promise.resolve(c)),
    exportarUltimoFechado: vi.fn().mockResolvedValue({
      cancelado: false,
      caminho: 'C:/Docs/fechado.xlsx',
      arquivo: 'fechado.xlsx',
      envio: semEnvio(),
    }),
    clientes: vi.fn().mockResolvedValue(clientes()),
    selecionarCliente: vi
      .fn()
      .mockImplementation(async (id: number) => ({ ...clientes(), selecionado: id })),
    criarCliente: vi.fn().mockResolvedValue(2),
    renomearCliente: vi.fn().mockResolvedValue(undefined),
    excluirCliente: vi.fn().mockResolvedValue(clientes()),
    proximoPedido: vi.fn().mockResolvedValue(null),
    aoPedido: vi.fn().mockReturnValue(() => undefined),
    jira: vi.fn().mockResolvedValue(configJira()),
    salvarJira: vi.fn().mockImplementation(async (c: ConfigJira) =>
      configJira({
        ...c,
        token: '',
        tokenSalvo: c.tokenSalvo || !!c.token,
        jqlPadrao: JQL_PADRAO,
      }),
    ),
    removerToken: vi.fn().mockResolvedValue(configJira()),
    testarConexao: vi.fn().mockResolvedValue('Conectado como Fulano de Tal'),
    sugestoes: vi.fn().mockResolvedValue(sugestoes()),
    atualizarSugestoes: vi.fn().mockResolvedValue(sugestoes()),
    abrirPaginaTokens: vi.fn().mockResolvedValue(undefined),
    analisarImportacao: vi.fn().mockResolvedValue(analiseImportacao()),
    importar: vi.fn().mockResolvedValue({
      importadas: 1,
      mescladas: 0,
      diasDoXlsx: 0,
      mantidas: 1,
      projetosIncluidos: ['DEF'],
      padraoDe: '',
      planilhaId: 2,
      aviso: '',
    }),
  } satisfies Record<keyof TimesheetApi, unknown>;
}
