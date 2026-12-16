import { ResultadoFeriados } from '../../core/timesheet-api';

/**
 * O que uma seção da aba Feriados pede ao formulário: a ação que grava (null
 * = o usuário cancelou numa janela), o texto do aviso e o que fazer depois
 * do sucesso (ex.: limpar o formulário da seção).
 */
export interface Alteracao {
  acao: () => Promise<ResultadoFeriados | null>;
  /** Início do aviso; função quando depende do resultado (ex.: quantos entraram da API). */
  feito: string | (() => string);
  depois?: () => void;
}
