import { Browser, Page, chromium, test as base } from '@playwright/test';
import { ChildProcess, execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { createServer } from 'node:net';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

/** Executável testado: bin/timesheet.exe do repositório, ou TIMESHEET_EXE. */
const EXE = process.env['TIMESHEET_EXE'] ?? resolve(__dirname, '..', '..', 'bin', 'timesheet.exe');

/** Tempo para o app abrir: o primeiro WebView2 de um runner novo do CI é lento. */
const ESPERA_ABRIR_MS = process.env.CI ? 90_000 : 30_000;

/** App real em execução: página do WebView2 e como reabrir com o mesmo banco. */
export interface AppEmExecucao {
  page: Page;
  /** Fecha e abre de novo o executável mantendo a pasta de dados. */
  reabrir(): Promise<Page>;
  /** Pasta usada como %APPDATA% (banco em Timesheet\timesheet.db). */
  dados: string;
  /** Pasta onde o "Exportar xlsx" grava sem o diálogo (TIMESHEET_E2E_EXPORT_DIR). */
  exportacoes: string;
  /** Arquivo que o "Importar xlsx" lê sem o diálogo (TIMESHEET_E2E_IMPORT_FILE). */
  importacao: string;
}

function portaLivre(): Promise<number> {
  return new Promise((ok, falha) => {
    const servidor = createServer();
    servidor.unref();
    servidor.on('error', falha);
    servidor.listen(0, '127.0.0.1', () => {
      const endereco = servidor.address();
      servidor.close(() =>
        typeof endereco === 'object' && endereco
          ? ok(endereco.port)
          : falha(new Error('sem porta')),
      );
    });
  });
}

const esperar = (ms: number) => new Promise((r) => setTimeout(r, ms));

class Execucao {
  private processo?: ChildProcess;
  private browser?: Browser;

  readonly exportacoes: string;
  /** Arquivo que o "Importar xlsx" lê, sem o diálogo "Abrir" (TIMESHEET_E2E_IMPORT_FILE). */
  readonly importacao: string;

  constructor(readonly dados: string) {
    this.exportacoes = join(dados, 'exportados');
    this.importacao = join(dados, 'importar.xlsx');
    mkdirSync(this.exportacoes);
  }

  async abrir(): Promise<Page> {
    if (!existsSync(EXE)) {
      throw new Error(`Executável não encontrado: ${EXE}. Rode "wails3 task build" antes.`);
    }
    const porta = await portaLivre();
    const processo = spawn(EXE, [], {
      env: {
        ...process.env,
        APPDATA: this.dados,
        TIMESHEET_E2E_CDP_PORT: String(porta),
        TIMESHEET_E2E_EXPORT_DIR: this.exportacoes,
        TIMESHEET_E2E_IMPORT_FILE: this.importacao,
        // "Detectar localização" sem o serviço do sistema nem internet (RN40).
        TIMESHEET_E2E_LOCALIZACAO: 'Curitiba/PR/sistema',
      },
      stdio: 'ignore',
    });
    this.processo = processo;
    let saiu = false;
    processo.on('exit', () => (saiu = true));

    const limite = Date.now() + ESPERA_ABRIR_MS;
    while (!this.browser) {
      if (saiu) {
        throw new Error(
          'O Timesheet de teste encerrou ao abrir (o app do usuário aberto não atrapalha: ID de instância próprio no e2e).',
        );
      }
      if (Date.now() > limite) {
        throw new Error(`Porta de depuração ${porta} não abriu em ${ESPERA_ABRIR_MS / 1000} s`);
      }
      try {
        this.browser = await chromium.connectOverCDP(`http://127.0.0.1:${porta}`, {
          timeout: 2_000,
        });
      } catch {
        await esperar(300);
      }
    }
    return this.paginaDoApp(limite);
  }

  /** O WebView2 começa em about:blank e só depois carrega o frontend. */
  private async paginaDoApp(limite: number): Promise<Page> {
    while (Date.now() < limite) {
      const page = this.browser!.contexts()
        .flatMap((c) => c.pages())
        .find((p) => !p.url().startsWith('about:'));
      if (page) {
        await page.locator('app-root').waitFor();
        return page;
      }
      await esperar(200);
    }
    throw new Error(`A página do app não carregou em ${ESPERA_ABRIR_MS / 1000} s`);
  }

  async fechar(): Promise<void> {
    await this.browser?.close().catch(() => undefined);
    this.browser = undefined;
    const pid = this.processo?.pid;
    if (pid && this.processo?.exitCode === null) {
      // /T derruba também os processos do WebView2 filhos do app.
      try {
        execFileSync('taskkill', ['/PID', String(pid), '/T', '/F'], { stdio: 'ignore' });
      } catch {
        // já encerrado
      }
      await esperar(500);
    }
    this.processo = undefined;
  }
}

/** `app`: executável real com banco vazio numa pasta temporária, por teste. */
export const test = base.extend<{ app: AppEmExecucao }>({
  app: async ({}, use) => {
    const execucao = new Execucao(mkdtempSync(join(tmpdir(), 'timesheet-e2e-')));
    const app: AppEmExecucao = {
      page: await execucao.abrir(),
      dados: execucao.dados,
      exportacoes: execucao.exportacoes,
      importacao: execucao.importacao,
      reabrir: async () => {
        await execucao.fechar();
        app.page = await execucao.abrir();
        return app.page;
      },
    };
    try {
      await use(app);
    } finally {
      await execucao.fechar();
      rmSync(execucao.dados, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 });
    }
  },
});

export { expect } from '@playwright/test';

/** Título do período de hoje pela RN01 (16 → 15), ex.: "16-11-2026 a 15-12-2026". */
export function tituloDoPeriodo(hoje = new Date()): string {
  const inicio = new Date(hoje.getFullYear(), hoje.getMonth() - (hoje.getDate() >= 16 ? 0 : 1), 16);
  const fim = new Date(inicio.getFullYear(), inicio.getMonth() + 1, 15);
  const f = (d: Date) =>
    `${String(d.getDate()).padStart(2, '0')}-${String(d.getMonth() + 1).padStart(2, '0')}-${d.getFullYear()}`;
  return `${f(inicio)} a ${f(fim)}`;
}
