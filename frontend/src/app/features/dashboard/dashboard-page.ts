import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { firstValueFrom } from 'rxjs';

import {
  AnaliseImportacao,
  ConfigPadrao,
  Linha,
  Pedido,
  ResultadoExportacao,
  ResultadoImportacao,
  TimesheetApi,
  avisoDeFeriados,
  mensagemDeErro,
} from '../../core/timesheet-api';
import { DateBrPipe, dataBr } from '../../shared/ui/date-br.pipe';
import {
  TsCellDef,
  TsCellSave,
  TsColumn,
  TsDataTableComponent,
} from '../../shared/ui/ts-data-table';
import { TsEmptyStateComponent } from '../../shared/ui/ts-empty-state';
import { TsEnviadaComponent } from '../../shared/ui/ts-enviada';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { ClientSelectComponent } from '../clientes/client-select';
import { ClienteStore } from '../clientes/cliente-store';
import { ClientesDialogComponent } from '../clientes/clientes-dialog';
import { ImportDialogComponent, resumoDaImportacao } from '../importacao/import-dialog';
import { DadosConfiguracoes, SettingsDialogComponent } from '../settings/settings-dialog';
import { EntryDialogComponent, ResultadoEdicao } from './entry-dialog';
import { DadosExportacao, EscolhaExportacao, ExportDialogComponent } from './export-dialog';
import { PeriodHeaderComponent } from './period-header';
import { PeriodSelectComponent } from './period-select';
import { CampoInline, PeriodStore } from './period-store';

/** Dashboard (RF01, RF04–RF06): liga o PeriodStore aos componentes. */
/** Data local de hoje, aaaa-mm-dd. */
function hojeIso(): string {
  const d = new Date();
  const dois = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${dois(d.getMonth() + 1)}-${dois(d.getDate())}`;
}

@Component({
  selector: 'app-dashboard-page',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatButtonModule,
    DateBrPipe,
    TsCellDef,
    TsDataTableComponent,
    TsEmptyStateComponent,
    TsStatusChipComponent,
    TsEnviadaComponent,
    PeriodHeaderComponent,
    PeriodSelectComponent,
    ClientSelectComponent,
  ],
  templateUrl: './dashboard-page.html',
  styleUrl: './dashboard-page.scss',
})
export class DashboardPage {
  protected readonly store = inject(PeriodStore);
  protected readonly clientes = inject(ClienteStore);
  private readonly api = inject(TimesheetApi);
  private readonly avisos = inject(MatSnackBar);
  private readonly dialog = inject(MatDialog);
  private readonly tabela = viewChild(TsDataTableComponent);

  protected readonly colunas = computed<TsColumn<Linha>[]>(() => [
    { chave: 'data', rotulo: 'Data', largura: '108px', valor: (l) => dataBr(l.data) },
    { chave: 'dia', rotulo: 'Dia', largura: '56px' },
    { chave: 'horas', rotulo: 'Horas', largura: '72px', alinhamento: 'direita' },
    {
      chave: 'projetoSistema',
      rotulo: 'Projeto/Sistema',
      largura: '170px',
      editavel: 'selecao',
      opcoes: this.store.projetosSistemas(),
    },
    { chave: 'ticket', rotulo: 'Ticket', largura: '150px', editavel: 'texto', maximo: 50 },
    { chave: 'atividade', rotulo: 'Atividade', editavel: 'texto' },
  ]);

  protected readonly chaveLinha = (l: Linha): number => l.id;
  protected readonly classeLinha = (l: Linha): string =>
    [l.fimDeSemana ? 'ts-row-muted' : '', l.data === this.hoje() ? 'ts-row-marked' : ''].join(' ');

  protected readonly exportando = signal(false);
  protected readonly aplicando = signal(false);
  /** Período atual ou futuro (fim ≥ hoje): só nele vale o preenchimento (RN42). */
  protected readonly emAberto = computed(() => {
    const fim = this.store.painel()?.planilha.fim;
    return !!fim && fim >= hojeIso();
  });
  protected readonly importando = signal(false);

  private readonly hoje = computed(() => this.store.painel()?.dias.find((d) => d.hoje)?.data ?? '');
  protected readonly pendencias = computed(() => this.store.painel()?.indicadores.pendencias ?? 0);
  protected readonly total = computed(() => {
    const p = this.store.painel();
    return p ? `Total do período: ${p.indicadores.horasLancadas} · ${p.linhas.length} linhas` : '';
  });

  constructor() {
    // Pedido feito antes de a tela existir (janela aberta pela bandeja ou
    // pelo toast) é atendido depois de carregar os períodos.
    this.executar(async () => {
      await Promise.all([this.store.carregar(), this.clientes.carregar()]);
      const pedido = await this.api.proximoPedido();
      if (pedido) {
        void this.atender(pedido);
      }
    });
    const parar = this.api.aoPedido((pedido) => void this.atender(pedido));
    // Busca na feriadosapi em segundo plano preencheu dias (RN35): recarrega e avisa.
    const pararFeriados = this.api.aoCarregarFeriados((r) => {
      void this.store.recarregarPainel();
      this.avisos.open(avisoDeFeriados(r, 'Feriados da API'), 'Fechar', { duration: 8000 });
    });
    inject(DestroyRef).onDestroy(() => {
      parar();
      pararFeriados();
    });
  }

  /** Pedidos do toast (RF14) e do menu da bandeja (RF16). */
  async atender(pedido: Pedido): Promise<void> {
    switch (pedido) {
      case 'abrir-dia':
        return this.abrirHoje();
      case 'configuracoes:notificacoes':
        return this.configuracoes('notificacoes');
      case 'exportar-fechado':
        return this.gravarXlsx(() => this.api.exportarUltimoFechado());
    }
  }

  /**
   * Tela de edição de hoje (RN14): o Go cria a planilha do período se faltar e
   * escolhe a linha; dia já com ticket abre a última linha e avisa.
   */
  async abrirHoje(): Promise<void> {
    try {
      const hoje = await this.api.abrirHoje();
      await this.store.irPara(hoje.planilha.id, hoje.criada);
      const linha = this.store.painel()?.linhas.find((l) => l.id === hoje.linhaId);
      if (linha) {
        this.irParaDia(linha.data);
        this.abrir(linha);
      }
      if (hoje.aviso) {
        this.avisos.open(hoje.aviso, 'Fechar', { duration: 8000 });
      }
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    }
  }

  protected selecionar(id: number): void {
    this.executar(() => this.store.selecionar(id));
  }

  /** Troca o cliente (RF21): o dashboard recarrega com as planilhas dele. */
  protected selecionarCliente(id: number): void {
    this.executar(async () => {
      await this.clientes.selecionar(id);
      this.avisos.open(`Cliente: ${this.clientes.nomeSelecionado()}`, undefined, {
        duration: 3000,
      });
    });
  }

  /** Diálogo Clientes (RF21): incluir, selecionar, renomear e excluir. */
  protected gerenciarClientes(): void {
    this.dialog.open(ClientesDialogComponent, {
      width: '680px',
      maxWidth: 'calc(100vw - 32px)',
      maxHeight: 'calc(100vh - 32px)',
      autoFocus: 'first-tabbable',
    });
  }

  protected novaPlanilha(): void {
    this.executar(() => this.store.novaPlanilha(), 'Planilha criada');
  }

  protected salvarCelula(evento: TsCellSave<Linha>): void {
    this.executar(() =>
      this.store.salvarCampo(evento.linha, evento.chave as CampoInline, evento.valor),
    );
  }

  /** Duplo clique ou Enter na linha abre a tela detalhada (RF06). */
  protected abrir(linha: Linha): void {
    const ref = this.dialog.open<EntryDialogComponent, Linha, ResultadoEdicao>(
      EntryDialogComponent,
      {
        data: linha,
        width: '680px',
        maxWidth: 'calc(100vw - 32px)',
        maxHeight: 'calc(100vh - 32px)',
        autoFocus: 'first-tabbable',
      },
    );
    ref.afterClosed().subscribe((resultado) => {
      const avisos: Record<ResultadoEdicao, string> = {
        salvo: 'Lançamento salvo',
        dividido: `Linha incluída em ${dataBr(linha.data)}`,
        excluido: 'Linha excluída',
        limpo: `Linha de ${dataBr(linha.data)} limpa; o dia continua na planilha`,
      };
      if (resultado) {
        this.avisos.open(avisos[resultado], undefined, { duration: 3000 });
      }
    });
  }

  /**
   * Editar > Exportar xlsx (RF09, RF27): o modal pergunta se vão também as
   * abas anteriores do ano (RN36); depois grava onde o usuário escolher (nome
   * RN08/RN30) e oferece mostrar o arquivo na pasta.
   */
  protected async exportar(): Promise<void> {
    const id = this.store.selecionadaId();
    if (id === null || this.exportando()) {
      return;
    }
    const ref = this.dialog.open<ExportDialogComponent, DadosExportacao, EscolhaExportacao>(
      ExportDialogComponent,
      { data: { planilhaId: id }, width: '480px', maxWidth: '95vw' },
    );
    const escolha = await firstValueFrom(ref.afterClosed());
    // Cancelar, Esc e clique fora fecham sem escolha: não exporta.
    if (escolha?.marcarPara) {
      await this.marcarEnviada(id, escolha.marcarPara);
    } else if (escolha) {
      await this.gravarXlsx(
        () => this.api.exportarPlanilha(id, escolha.ano, escolha.destinatarioId),
        id,
      );
    }
  }

  /** "Marcar como enviada" (P45): grava quando e para quem (RN49). */
  private async marcarEnviada(planilhaId: number, para: string): Promise<void> {
    try {
      await this.api.marcarEnviada(planilhaId, para);
      await this.store.recarregarEnvio();
      this.avisos.open(`Marcada como enviada para ${para}`, 'Fechar', { duration: 6000 });
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    }
  }

  /**
   * "Aplicar feriados e férias" (RF26): reaplica o preenchimento nos períodos
   * atual e futuros e mostra o resumo; o painel aberto recarrega.
   */
  protected async aplicarFeriados(): Promise<void> {
    this.aplicando.set(true);
    try {
      const r = await this.api.aplicarFeriados();
      await this.store.recarregarPainel();
      this.avisos.open(avisoDeFeriados(r), 'Fechar', { duration: 8000 });
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    } finally {
      this.aplicando.set(false);
    }
  }

  /**
   * Exporta (botão ou bandeja) e avisa onde gravou; cancelar não mostra nada.
   * Com e-mail (RF37): enviado, aberto no programa (com Marcar como enviada,
   * P45) ou o motivo da falha, com o xlsx já gravado.
   */
  private async gravarXlsx(
    exportar: () => Promise<ResultadoExportacao>,
    planilhaId = 0,
  ): Promise<void> {
    if (this.exportando()) {
      return;
    }
    this.exportando.set(true);
    try {
      const resultado = await exportar();
      const envio = resultado.envio;
      if (resultado.cancelado) {
        return;
      }
      if (!envio?.para) {
        this.avisos
          .open(`Planilha exportada: ${resultado.arquivo}`, 'Mostrar na pasta', { duration: 10000 })
          .onAction()
          .subscribe(() => this.executar(() => this.api.mostrarNaPasta(resultado.caminho)));
      } else if (envio.erro) {
        this.avisos.open(`Exportado; o e-mail não foi enviado: ${envio.erro}`, 'Fechar', {
          duration: 15000,
        });
      } else if (envio.enviado) {
        this.avisos.open(`Exportado e enviado para ${envio.para}`, 'Fechar', { duration: 10000 });
        await this.store.recarregarEnvio();
      } else {
        this.avisos
          .open('E-mail aberto no seu programa de e-mail', 'Marcar como enviada', {
            duration: 30000,
          })
          .onAction()
          .subscribe(() => void this.marcarEnviada(planilhaId, envio.para));
      }
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    } finally {
      this.exportando.set(false);
    }
  }

  /**
   * Arquivo > Importar xlsx (RF12), até existir o menu nativo: o Go pergunta o
   * arquivo e analisa; o diálogo mostra o relatório (RN09) e grava ao confirmar.
   */
  protected async importar(): Promise<void> {
    if (this.importando()) {
      return;
    }
    this.importando.set(true);
    try {
      const analise = await this.api.analisarImportacao();
      if (analise.cancelado) {
        return;
      }
      const resultado = await firstValueFrom(
        this.dialog
          .open<ImportDialogComponent, AnaliseImportacao, ResultadoImportacao>(
            ImportDialogComponent,
            {
              data: analise,
              width: '760px',
              maxWidth: 'calc(100vw - 32px)',
              maxHeight: 'calc(100vh - 32px)',
            },
          )
          .afterClosed(),
      );
      // Merge (RN26) muda dias de planilha existente sem importar nenhuma nova: recarrega também.
      if (resultado && resultado.importadas + resultado.mescladas > 0) {
        await this.store.importado(resultado.planilhaId);
        this.avisos.open(resumoDaImportacao(resultado), undefined, { duration: 4000 });
      }
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    } finally {
      this.importando.set(false);
    }
  }

  /** Editar > Configurações (o menu nativo ainda não existe): padrão da planilha (RF11). */
  protected configuracoes(aba: DadosConfiguracoes['aba'] = 'padrao'): void {
    if (
      this.dialog.openDialogs.some((d) => d.componentInstance instanceof SettingsDialogComponent)
    ) {
      return; // já aberto (pedido repetido pela bandeja)
    }
    this.dialog
      .open<SettingsDialogComponent, DadosConfiguracoes, ConfigPadrao>(SettingsDialogComponent, {
        data: { aba },
        width: '860px',
        maxWidth: 'calc(100vw - 32px)',
        maxHeight: 'calc(100vh - 32px)',
        autoFocus: 'first-tabbable',
      })
      .afterClosed()
      .subscribe((salvo) => {
        if (salvo) {
          this.avisos.open(avisoDoPadrao(salvo.planilhasAtualizadas), undefined, {
            duration: 4000,
          });
        }
      });
  }

  protected irParaDia(data: string): void {
    const indice = this.store.painel()?.linhas.findIndex((l) => l.data === data) ?? -1;
    this.tabela()?.mostrarIndice(indice);
  }

  private async executar(acao: () => Promise<void>, sucesso?: string): Promise<void> {
    try {
      await acao();
      if (sucesso) {
        this.avisos.open(sucesso, undefined, { duration: 3000 });
      }
    } catch (erro) {
      this.avisos.open(mensagemDeErro(erro), 'Fechar', { duration: 8000 });
    }
  }
}

/** Aviso do padrão salvo: diz se a planilha em aberto também recebeu o cabeçalho (RN05). */
export function avisoDoPadrao(atualizadas: number): string {
  if (atualizadas === 0) {
    return 'Padrão salvo';
  }
  return atualizadas === 1
    ? 'Padrão salvo e aplicado à planilha em aberto'
    : `Padrão salvo e aplicado às ${atualizadas} planilhas em aberto`;
}
