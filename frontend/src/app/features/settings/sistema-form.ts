import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { MatSlideToggleModule } from '@angular/material/slide-toggle';

import { SISTEMA } from '../../core/sistema';
import { ConfigSistema, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';

/**
 * Configurações > Sistema (RF17): iniciar com o sistema, ícone na bandeja e
 * minimizar para a bandeja. Regras finais no Go (RN11, RN16); o diálogo chama
 * salvar() junto com as outras abas.
 */
@Component({
  selector: 'app-sistema-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatSlideToggleModule],
  template: `
    @if (carregando()) {
      <p class="carregando">Carregando…</p>
    } @else {
      <section aria-labelledby="sec-sistema">
        <h3 id="sec-sistema">Sistema</h3>

        <mat-slide-toggle
          data-testid="iniciar-sistema"
          [checked]="iniciarAtual()"
          [disabled]="travarInicio()"
          (change)="iniciar.set($event.checked)"
        >
          Iniciar com o {{ sistema }}
        </mat-slide-toggle>
        <p class="hint">
          @if (travarInicio()) {
            Obrigatório com o lembrete "Ao entrar no {{ sistema }}" (aba Notificações).
          } @else {
            Abre o Timesheet ao entrar no {{ sistema }}, só com o ícone na bandeja (ou minimizado,
            sem a bandeja).
          }
        </p>

        <mat-slide-toggle
          data-testid="mostrar-bandeja"
          [checked]="bandeja()"
          (change)="bandeja.set($event.checked)"
        >
          Mostrar ícone na bandeja
        </mat-slide-toggle>
        <p class="hint">Menu com Inserir task, Exportar xlsx e Configurações de notificação.</p>

        <mat-slide-toggle
          data-testid="minimizar-bandeja"
          [checked]="minimizarAtual()"
          [disabled]="!bandeja()"
          (change)="minimizar.set($event.checked)"
        >
          Minimizar para a bandeja
        </mat-slide-toggle>
        <p class="hint">
          @if (bandeja()) {
            Minimizar e o X da janela deixam só o ícone na bandeja; desligado, o X encerra o app.
          } @else {
            Exige o ícone na bandeja.
          }
        </p>
      </section>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    }
  `,
  styles: `
    :host {
      display: block;
    }
    h3 {
      margin: 16px 0 12px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .hint {
      margin: 4px 0 16px 52px;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .erro {
      color: var(--ts-danger, #b42318);
    }
  `,
})
export class SistemaFormComponent {
  private readonly api = inject(TimesheetApi);
  /** Nome do sistema nos textos: o Timesheet roda no Windows, no macOS e no Linux. */
  protected readonly sistema = inject(SISTEMA);

  /** Modo logon escolhido na aba Notificações: Iniciar com o sistema fica ligado e travado (RN11). */
  readonly travarInicio = input(false);

  protected readonly carregando = signal(true);
  protected readonly erro = signal('');
  protected readonly iniciar = signal(false);
  protected readonly bandeja = signal(true);
  protected readonly minimizar = signal(true);

  /** O que vale agora para Iniciar com o sistema (a aba Notificações mostra o mesmo). */
  readonly iniciarAtual = computed(() => this.travarInicio() || this.iniciar());
  /** RN16: sem ícone na bandeja não há para onde minimizar. */
  protected readonly minimizarAtual = computed(() => this.bandeja() && this.minimizar());

  constructor() {
    this.api
      .sistema()
      .then((c) => this.preencher(c))
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)))
      .finally(() => this.carregando.set(false));
  }

  /** Grava no Go e mostra o que ficou valendo. */
  async salvar(): Promise<void> {
    if (this.carregando()) {
      return;
    }
    this.preencher(
      await this.api.salvarSistema({
        iniciarComSistema: this.iniciarAtual(),
        mostrarBandeja: this.bandeja(),
        minimizarParaBandeja: this.minimizarAtual(),
      }),
    );
  }

  private preencher(c: ConfigSistema): void {
    this.iniciar.set(c.iniciarComSistema);
    this.bandeja.set(c.mostrarBandeja);
    this.minimizar.set(c.minimizarParaBandeja);
  }
}
