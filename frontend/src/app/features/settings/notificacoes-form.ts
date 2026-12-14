import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { AbstractControl, FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatRadioModule } from '@angular/material/radio';

import { SISTEMA } from '../../core/sistema';
import { ConfigNotificacoes, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';

type Modo = 'desligado' | 'logon' | 'horario';

/**
 * Configurações > Notificações (RF13): modo do lembrete diário, horário e
 * "Testar notificação". Validação final no Go; o diálogo chama salvar() junto
 * com o Padrão da planilha.
 */
@Component({
  selector: 'app-notificacoes-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatInputModule,
    MatRadioModule,
  ],
  template: `
    @if (carregando()) {
      <p class="carregando">Carregando…</p>
    } @else {
      <p class="dica">
        Toast "No que estamos trabalhando hoje?" uma vez por dia útil, mesmo com o dia já lançado;
        não aparece em sábado, domingo nem em dia com ausência lançada. Clicar abre a tela de edição
        de hoje; "Adiar 30 min" lembra de novo depois.
      </p>

      <section aria-labelledby="sec-lembrete">
        <h3 id="sec-lembrete">Lembrete diário</h3>
        <mat-radio-group class="modos" [formControl]="modo" aria-labelledby="sec-lembrete">
          <mat-radio-button value="desligado">Desligado</mat-radio-button>
          <mat-radio-button value="logon">Ao entrar no {{ sistema }}</mat-radio-button>
          <mat-radio-button value="horario">Horário</mat-radio-button>
        </mat-radio-group>

        @if (modoAtual() === 'horario') {
          <mat-form-field class="horario">
            <mat-label>Horário</mat-label>
            <input
              matInput
              [formControl]="horario"
              placeholder="HH:MM"
              maxlength="5"
              data-testid="lembrete-horario"
            />
            <mat-hint>Ex.: 09:30</mat-hint>
            @if (horario.hasError('required')) {
              <mat-error>Informe o horário</mat-error>
            } @else if (horario.invalid) {
              <mat-error>Use HH:MM entre 00:00 e 23:59</mat-error>
            }
          </mat-form-field>
        }

        <mat-checkbox [checked]="iniciarMarcado()" disabled data-testid="iniciar-com-sistema">
          Iniciar com o {{ sistema }}
        </mat-checkbox>
        <p class="hint">
          @if (modoAtual() === 'logon') {
            Obrigatório neste modo: o app abre no logon e mostra o lembrete.
          } @else {
            Ligado automaticamente ao escolher "Ao entrar no {{ sistema }}"; muda na aba Sistema.
          }
        </p>

        @if (modoAtual() === 'horario' && !iniciarMarcado()) {
          <p class="aviso" role="note" data-testid="aviso-app-aberto">
            O lembrete depende do app aberto. Se estiver fechado no horário, ele aparece na próxima
            abertura do dia.
          </p>
        }
      </section>

      <div class="testar">
        <button mat-stroked-button type="button" [disabled]="testando()" (click)="testar()">
          Testar notificação
        </button>
        @if (resultadoTeste(); as texto) {
          <span class="hint" role="status">{{ texto }}</span>
        }
      </div>
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .dica,
    .hint {
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    h3 {
      margin: 16px 0 8px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .modos {
      display: flex;
      flex-wrap: wrap;
      gap: 8px 24px;
      margin-bottom: 12px;
    }
    .horario {
      display: block;
      width: 200px;
    }
    .hint {
      margin: 0 0 12px 40px;
    }
    .aviso {
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-blue-50);
      color: var(--ts-navy-900);
      font-size: 13px;
    }
    .testar {
      display: flex;
      align-items: center;
      gap: 12px;
      margin-top: 16px;
    }
  `,
})
export class NotificacoesFormComponent {
  private readonly api = inject(TimesheetApi);
  /** Nome do sistema nos textos: o Timesheet roda no Windows, no macOS e no Linux. */
  protected readonly sistema = inject(SISTEMA);

  protected readonly modo = new FormControl<Modo>('desligado', { nonNullable: true });
  protected readonly horario = new FormControl('', {
    nonNullable: true,
    validators: [Validators.required, horarioValido],
  });
  protected readonly carregando = signal(true);
  protected readonly testando = signal(false);
  protected readonly resultadoTeste = signal('');
  private readonly iniciarGravado = signal(false);
  /** Iniciar com o sistema como está na aba Sistema (ainda não salvo). */
  readonly iniciarComSistema = input<boolean | undefined>(undefined);
  private readonly adiarMin = signal(30);

  protected readonly modoAtual = toSignal(this.modo.valueChanges, {
    initialValue: this.modo.value,
  });
  /** Modo "Ao entrar no sistema" escolhido (a aba Sistema trava Iniciar com o sistema). */
  readonly modoLogon = computed(() => this.modoAtual() === 'logon');
  /** RN11: no modo logon, Iniciar com o sistema fica marcado e travado. */
  protected readonly iniciarMarcado = computed(
    () => this.modoLogon() || (this.iniciarComSistema() ?? this.iniciarGravado()),
  );

  constructor() {
    this.api
      .notificacoes()
      .then((c) => this.preencher(c))
      .catch((e: unknown) => this.resultadoTeste.set(mensagemDeErro(e)))
      .finally(() => this.carregando.set(false));
  }

  /** Válido para salvar: o horário só conta no modo Horário. */
  valido(): boolean {
    if (this.modo.value !== 'horario') {
      return true;
    }
    this.horario.markAsTouched();
    return this.horario.valid;
  }

  /** Grava no Go e mostra o que ficou valendo (horário normalizado, início ligado). */
  async salvar(): Promise<void> {
    if (this.carregando()) {
      return;
    }
    const salvo = await this.api.salvarNotificacoes({
      modo: this.modo.value,
      horario:
        this.modo.value === 'horario'
          ? this.horario.value
          : this.horario.valid
            ? this.horario.value
            : '',
      iniciarComSistema: this.iniciarMarcado(),
      adiarMin: this.adiarMin(),
    });
    this.preencher(salvo);
  }

  protected async testar(): Promise<void> {
    this.testando.set(true);
    this.resultadoTeste.set('');
    try {
      await this.api.testarNotificacao();
      this.resultadoTeste.set(
        `Notificação enviada. Se não aparecer, confira as notificações do ${this.sistema}.`,
      );
    } catch (e) {
      this.resultadoTeste.set(mensagemDeErro(e));
    } finally {
      this.testando.set(false);
    }
  }

  private preencher(c: ConfigNotificacoes): void {
    this.modo.setValue(c.modo as Modo);
    this.horario.setValue(c.horario);
    this.iniciarGravado.set(c.iniciarComSistema);
    this.adiarMin.set(c.adiarMin || 30);
  }
}

/** HH:MM (ou H:MM) entre 00:00 e 23:59; a regra final é a do Go (domain.ParseHorario). */
function horarioValido(controle: AbstractControl): { horario: true } | null {
  const texto = String(controle.value ?? '').trim();
  if (!texto) {
    return null;
  }
  const [h, m, resto] = texto.split(':');
  const ok =
    resto === undefined &&
    h !== undefined &&
    m !== undefined &&
    h.length >= 1 &&
    h.length <= 2 &&
    m.length === 2 &&
    [...h, ...m].every((c) => c >= '0' && c <= '9') &&
    Number(h) <= 23 &&
    Number(m) <= 59;
  return ok ? null : { horario: true };
}
