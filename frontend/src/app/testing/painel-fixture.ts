import { vi } from 'vitest';

import { ConfigNotificacoes, ConfigPadrao, Destinatario, Linha, Painel, ResumoPlanilha, TimesheetApi } from '../core/timesheet-api';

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
      linha({ id: 1, data: '2026-10-16', situacaoDia: 'ticket', horas: '08:00', projetoSistema: 'ABC', ticket: 'PROJ-7', atividade: 'Desenvolvimento' }),
      linha({ id: 2, data: '2026-10-17', dia: 'sáb', fimDeSemana: true, situacaoDia: 'fimDeSemana' }),
      linha({ id: 3, data: '2026-10-19', dia: 'seg', situacaoDia: 'ausencia', ausencia: true, atividade: 'Feriado' }),
      linha({ id: 4, data: '2026-10-20', dia: 'ter', situacaoDia: 'pendente' }),
    ],
    ...parcial,
  } as Painel;
}

/** Padrão da planilha como o Go devolve num banco novo, com uma lista. */
export function configPadrao(parcial: Partial<ConfigPadrao> = {}): ConfigPadrao {
  return {
    titulo: 'Timesheet',
    colaborador: 'Fulano de Tal',
    projeto: 'XYZ',
    perfil: 'Dev',
    colunaInicial: 'B',
    jornada: '08:00',
    logo: '',
    logoFundo: '',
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

/** TimesheetApi falso, com respostas configuráveis por teste. */
export function apiFalsa(planilhas: ResumoPlanilha[] = [planilhaOutubro]) {
  return {
    versao: vi.fn().mockResolvedValue('1.0.1'),
    planilhas: vi.fn().mockResolvedValue(planilhas),
    projetosSistemas: vi.fn().mockResolvedValue(['ABC', 'XYZ']),
    ausencias: vi.fn().mockResolvedValue(['Férias', 'Feriado', 'Atestado', 'Declaração', 'Sem Atuação']),
    previaHoras: vi.fn().mockResolvedValue({ horas: '08:00', motivo: '8h ÷ 1 linha no dia, sem ajuste', erroAjuste: '' }),
    painel: vi.fn().mockResolvedValue(painel()),
    novaPlanilha: vi.fn().mockResolvedValue(planilhaNovembro),
    salvarLinha: vi.fn().mockResolvedValue(painel()),
    dividirDia: vi.fn().mockResolvedValue(painel()),
    excluirLinha: vi.fn().mockResolvedValue(painel()),
    padrao: vi.fn().mockResolvedValue(configPadrao()),
    salvarPadrao: vi.fn().mockImplementation(async (c: ConfigPadrao) => c),
    salvarProjetosSistemas: vi.fn().mockImplementation(async (nomes: string[]) => nomes),
    destinatarios: vi.fn().mockResolvedValue([] as Destinatario[]),
    salvarDestinatario: vi.fn().mockImplementation(async (d: Destinatario) => ({ ...d, id: d.id || 99 })),
    excluirDestinatario: vi.fn().mockResolvedValue(undefined),
    exportarPlanilha: vi.fn().mockResolvedValue({
      cancelado: false,
      caminho: 'C:/Docs/timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
      arquivo: 'timesheet-2026-10-16-ate-11-15-fulano-de-tal-PC-01.xlsx',
    }),
    mostrarNaPasta: vi.fn().mockResolvedValue(undefined),
    notificacoes: vi.fn().mockResolvedValue({ modo: 'desligado', horario: '', iniciarComSistema: false, adiarMin: 30 }),
    salvarNotificacoes: vi.fn().mockImplementation(async (c: ConfigNotificacoes) => ({
      ...c,
      horario: c.horario.length === 4 ? '0' + c.horario : c.horario,
      iniciarComSistema: c.iniciarComSistema || c.modo === 'logon',
    })),
    testarNotificacao: vi.fn().mockResolvedValue(undefined),
    abrirHoje: vi.fn().mockResolvedValue({ planilha: planilhaOutubro, linhaId: 4, criada: false, aviso: '' }),
    sistema: vi.fn().mockResolvedValue({ iniciarComSistema: false, mostrarBandeja: true, minimizarParaBandeja: true }),
    salvarSistema: vi.fn().mockImplementation((c: unknown) => Promise.resolve(c)),
    exportarUltimoFechado: vi.fn().mockResolvedValue({ cancelado: false, caminho: 'C:/Docs/fechado.xlsx', arquivo: 'fechado.xlsx' }),
    proximoPedido: vi.fn().mockResolvedValue(null),
    aoPedido: vi.fn().mockReturnValue(() => undefined),
  } satisfies Record<keyof TimesheetApi, unknown>;
}
