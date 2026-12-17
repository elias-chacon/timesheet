import {
  ChangeDetectionStrategy,
  Component,
  computed,
  inject,
  signal,
  viewChild,
} from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

import { TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { EnvioFormComponent } from './envio-form';
import { ModelosEmailFormComponent } from './modelos-email-form';

/**
 * Configurações > Colaborador (RF33): nome e e-mail da pessoa, valem para
 * todos os clientes (RN43). O nome vai ao cabeçalho das planilhas (e à prévia
 * do Padrão da planilha); o e-mail é o remetente do envio. Validação final no
 * Go; o diálogo chama salvar() junto com as outras abas.
 */
@Component({
  selector: 'app-colaborador-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatFormFieldModule,
    MatInputModule,
    EnvioFormComponent,
    ModelosEmailFormComponent,
  ],
  template: `
    @if (carregando()) {
      <p class="carregando">Carregando…</p>
    } @else {
      <section aria-labelledby="sec-colaborador">
        <h3 id="sec-colaborador">Colaborador</h3>
        <p class="dica">
          Quem aponta as horas, em todos os clientes. O nome vai ao cabeçalho das planilhas novas e
          das em aberto; o e-mail é o remetente quando o timesheet for enviado.
        </p>
        <form [formGroup]="form" class="grade" id="form-colaborador">
          <mat-form-field appearance="outline">
            <mat-label>Nome do colaborador</mat-label>
            <input matInput formControlName="nome" autocomplete="off" maxlength="100" />
            <mat-error>Obrigatório, até 100 caracteres</mat-error>
          </mat-form-field>
          <mat-form-field appearance="outline">
            <mat-label>E-mail do colaborador</mat-label>
            <input
              matInput
              type="email"
              formControlName="email"
              autocomplete="off"
              maxlength="254"
            />
            <mat-hint>Remetente do envio do timesheet</mat-hint>
            <mat-error>{{ erroEmail() }}</mat-error>
          </mat-form-field>
        </form>
      </section>
      <app-envio-form [emailColaborador]="email()" />
      <app-modelos-email-form />
    }
  `,
  styles: `
    :host {
      display: block;
      padding-top: 12px;
    }
    h3 {
      margin: 0 0 4px;
      font-size: 14px;
    }
    .dica,
    .carregando {
      margin: 0 0 12px;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .grade {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 0 16px;
    }
  `,
})
export class ColaboradorFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly envio = viewChild(EnvioFormComponent);

  protected readonly form = inject(FormBuilder).nonNullable.group({
    nome: ['', [Validators.required, Validators.maxLength(100)]],
    email: ['', Validators.maxLength(254)],
  });
  protected readonly carregando = signal(true);
  /** Recusa do Go para o e-mail, mostrada no campo (como em Destinatários, RF08). */
  protected readonly erroEmail = signal('');
  private readonly valores = toSignal(this.form.valueChanges, {
    initialValue: this.form.getRawValue(),
  });

  /** Nome digitado, para a prévia do cabeçalho no Padrão da planilha. */
  readonly nome = computed(() => this.valores().nome ?? '');
  protected readonly email = computed(() => this.valores().email ?? '');

  constructor() {
    this.form.controls.email.valueChanges.subscribe(() => this.erroEmail.set(''));
    this.api
      .colaborador()
      .then((c) => this.form.setValue({ nome: c.nome, email: c.email }))
      .catch(() => undefined)
      .finally(() => this.carregando.set(false));
  }

  /** O que impede salvar a aba ('' = nada): nome vazio ou o Como enviar. */
  problema(): string {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      return 'Preencha o nome do colaborador.';
    }
    return this.envio()?.problema() ?? '';
  }

  /**
   * Grava nome e e-mail, depois o Como enviar (RF34); recusa de e-mail aparece
   * no campo e o erro sobe para o diálogo.
   */
  async salvar(): Promise<void> {
    try {
      const salvo = await this.api.salvarColaborador(this.form.getRawValue());
      this.form.setValue({ nome: salvo.nome, email: salvo.email });
      await this.envio()?.salvar();
    } catch (e) {
      const mensagem = mensagemDeErro(e);
      if (mensagem.includes('e-mail')) {
        this.erroEmail.set(mensagem);
        this.form.controls.email.setErrors({ go: mensagem });
        this.form.controls.email.markAsTouched();
      }
      throw e;
    }
  }
}
