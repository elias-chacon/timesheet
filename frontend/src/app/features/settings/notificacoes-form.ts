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
import { TOAST_MAX_SEG, TOAST_MIN_SEG, Toast } from '../../core/toast';

type Modo = 'desligado' | 'logon' | 'horario';

/**
 * Configurações > Notificações, em duas seções: **do sistema** (RF13: lembrete
 * diário no toast do sistema, horário e "Testar notificação") e **internas**
 * (RNF17: tempo do toast do app e "Testar aviso"). Validação final no Go; o
 * diálogo chama salvar() junto com o Padrão da planilha.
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
      <section class="grupo" aria-labelledby="sec-sistema" data-testid="secao-notificacoes-sistema">
        <h3 id="sec-sistema">Notificações do sistema</h3>
        <p class="dica">
          Aparecem na área de notificações do {{ sistema }}, mesmo com o app minimizado. Toast "No
          que estamos trabalhando hoje?" uma vez por dia útil, mesmo com o dia já lançado; não
          aparece em sábado, domingo nem em dia com ausência lançada. Clicar abre a tela de edição
          de hoje; "Adiar 30 min" lembra de novo depois.
        </p>

        <h4 id="sec-lembrete">Lembrete diário</h4>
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
        <div class="testar">
          <button mat-stroked-button type="button" [disabled]="testando()" (click)="testar()">
            Testar notificação
          </button>
          @if (resultadoTeste(); as texto) {
            <span class="hint" role="status">{{ texto }}</span>
          }
        </div>
      </section>

      <section
        class="grupo"
        aria-labelledby="sec-internas"
        data-testid="secao-notificacoes-internas"
      >
        <h3 id="sec-internas">Notificações internas</h3>
        <p class="dica">
          Avisos do app no canto superior direito da janela ao salvar, incluir, excluir ou remover
          (sucesso, informação, alerta e erro). Avisos com botão (ex.: "Mostrar na pasta") ficam
          pelo menos 10 s, para dar tempo de clicar.
        </p>
        <div class="linha-toast">
          <mat-form-field class="segundos">
            <mat-label>Tempo do aviso (segundos)</mat-label>
            <input
              matInput
              type="number"
              inputmode="numeric"
              [min]="toastMin"
              [max]="toastMax"
              step="1"
              [formControl]="toastSegundos"
              data-testid="toast-segundos"
            />
            <mat-hint>De {{ toastMin }} a {{ toastMax }} s; padrão 2 s</mat-hint>
            @if (toastSegundos.invalid) {
              <mat-error>Use de {{ toastMin }} a {{ toastMax }} segundos</mat-error>
            }
          </mat-form-field>
          <button
            mat-stroked-button
            type="button"
            data-testid="testar-toast"
            [disabled]="toastSegundos.invalid"
            (click)="testarToast()"
          >
            Testar aviso
          </button>
        </div>
      </section>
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
    .grupo + .grupo {
      margin-top: 24px;
      padding-top: 8px;
      border-top: 1px solid var(--ts-border);
    }
    h3 {
      margin: 16px 0 8px;
      color: var(--ts-navy-900);
      font-size: 15px;
      font-weight: 600;
    }
    h4 {
      margin: 16px 0 8px;
      color: var(--ts-navy-900);
      font-size: 14px;
      font-weight: 600;
    }
    .linha-toast {
      display: flex;
      align-items: flex-start;
      gap: 16px;
    }
    .linha-toast button {
      margin-top: 8px;
    }
    .segundos {
      width: 220px;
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
  private readonly toast = inject(Toast);
  protected readonly toastMin = TOAST_MIN_SEG;
  protected readonly toastMax = TOAST_MAX_SEG;
  protected readonly toastSegundos = new FormControl(2, {
    nonNullable: true,
    validators: [
      Validators.required,
      Validators.min(TOAST_MIN_SEG),
      Validators.max(TOAST_MAX_SEG),
      Validators.pattern(/^\d+$/),
    ],
  });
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

  /** Válido para salvar: tempo do aviso sempre; o horário só no modo Horário. */
  valido(): boolean {
    this.toastSegundos.markAsTouched();
    if (this.toastSegundos.invalid) {
      return false;
    }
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
      toastSegundos: Number(this.toastSegundos.value),
    });
    this.preencher(salvo);
  }

  /** Aviso de exemplo com o tempo digitado, antes de salvar (RNF17). */
  protected testarToast(): void {
    this.toast.testar(Number(this.toastSegundos.value));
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
    this.toastSegundos.setValue(c.toastSegundos || 2);
    this.toast.definirTempo(c.toastSegundos);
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
