import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatRadioModule } from '@angular/material/radio';
import { MatSelectModule } from '@angular/material/select';

import { Envio, TimesheetApi, envioVazio, mensagemDeErro } from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { AjudaCredencial, CredencialAjudaComponent } from '../credencial/credencial-ajuda';
import {
  ConfigCredencial,
  CredencialApiComponent,
  ResultadoTeste,
} from '../credencial/credencial-api';

/** Bloco do SMTP no componente comum das credenciais (RF29, RF34). */
export const CREDENCIAL_SMTP: ConfigCredencial = {
  titulo: 'Servidor de envio (SMTP)',
  tituloId: 'sec-smtp',
  rotuloUrl: 'Servidor SMTP',
  placeholderUrl: 'smtp.exemplo.test',
  dicaUrl: 'Só o nome do servidor, sem porta nem smtp://',
  rotuloToken: 'Senha',
  salvo: 'Senha salva',
  dicaSalvo: 'Senha salva no cofre do sistema. Digite outra só para substituir.',
  dicaNova: 'Guardada no cofre de senhas do sistema ao Salvar, nunca em texto.',
  rotuloAjuda: 'Qual senha usar no SMTP',
  rotuloRemover: 'Remover senha',
  ids: {
    url: 'smtp-servidor',
    token: 'smtp-senha',
    ajuda: 'smtp-ajuda',
    remover: 'smtp-remover',
    testar: 'smtp-testar',
    resultado: 'smtp-resultado',
  },
};

/** Ajuda da senha do SMTP: não há página para abrir (RF34). */
export const AJUDA_SMTP: AjudaCredencial = {
  titulo: 'Qual senha usar no SMTP',
  passos: [
    'Use o servidor, a porta e a segurança que o seu provedor de e-mail indica (em geral <b>587 STARTTLS</b> ou <b>465 SSL/TLS</b>).',
    'Conta com verificação em duas etapas pede uma <b>senha de app</b>, criada na segurança da conta do provedor; a senha normal é recusada.',
    'Digite a senha, use <b>Testar conexão</b> e salve: ela vai só para o cofre de senhas do sistema.',
  ],
  pagina: '',
  botao: '',
  avisos: [
    'A senha nunca fica no banco nem na tela',
    'Conexão sempre cifrada',
    'Sem senha? Use o cliente de e-mail do computador',
  ],
  abrir: () => Promise.resolve(),
};

/** Modal "Qual senha usar no SMTP" sobre o conteúdo comum (RF29). */
@Component({
  selector: 'app-envio-ajuda',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialAjudaComponent],
  template: `<app-credencial-ajuda [ajuda]="ajuda" />`,
})
export class EnvioAjudaComponent {
  protected readonly ajuda = AJUDA_SMTP;
}

/**
 * Configurações > Colaborador > Como enviar (RF34, RN50): cliente de e-mail do
 * computador (padrão, sem configurar nada) ou servidor SMTP com a senha no
 * cofre. Validação final no Go; a aba Colaborador chama salvar() quando o
 * diálogo salva. A senha nunca volta do Go.
 */
@Component({
  selector: 'app-envio-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatFormFieldModule,
    MatInputModule,
    MatRadioModule,
    MatSelectModule,
    CredencialApiComponent,
  ],
  template: `
    <section aria-labelledby="sec-como-enviar">
      <h3 id="sec-como-enviar">Como enviar</h3>
      <mat-radio-group
        class="modos"
        [formControl]="form.controls.modo"
        aria-labelledby="sec-como-enviar"
      >
        <mat-radio-button value="cliente">Cliente de e-mail do computador</mat-radio-button>
        <mat-radio-button value="smtp">Servidor SMTP</mat-radio-button>
      </mat-radio-group>

      @if (modo() === 'cliente') {
        <p class="dica" data-testid="dica-cliente">
          O app gera o e-mail (com o xlsx anexo e as imagens) e abre no programa de e-mail padrão do
          computador, para você revisar e enviar. O Outlook clássico e o Thunderbird abrem como
          rascunho; o novo Outlook e o Mail do Windows abrem só para leitura: use Encaminhar.
        </p>
      } @else {
        <app-credencial-api
          [config]="credencial"
          [url]="form.controls.servidor"
          [token]="senha"
          [tokenSalvo]="senhaSalva()"
          [ocupado]="ocupado()"
          [resultado]="resultado()"
          (ajuda)="ajuda()"
          (testar)="testar()"
          (remover)="remover()"
        >
          <mat-form-field campos appearance="outline" subscriptSizing="dynamic">
            <mat-label>Porta</mat-label>
            <input
              matInput
              type="number"
              min="1"
              max="65535"
              [formControl]="form.controls.porta"
              data-testid="smtp-porta"
            />
          </mat-form-field>
          <mat-form-field campos appearance="outline" subscriptSizing="dynamic">
            <mat-label>Segurança</mat-label>
            <mat-select
              [formControl]="form.controls.seguranca"
              data-testid="smtp-seguranca"
              (selectionChange)="trocarSeguranca()"
            >
              <mat-option value="starttls">STARTTLS</mat-option>
              <mat-option value="tls">SSL/TLS</mat-option>
            </mat-select>
          </mat-form-field>
          <mat-form-field campos appearance="outline" subscriptSizing="dynamic">
            <mat-label>Usuário</mat-label>
            <input
              matInput
              [formControl]="form.controls.usuario"
              autocomplete="off"
              maxlength="254"
              data-testid="smtp-usuario"
            />
            <mat-hint>Vazio = e-mail do colaborador</mat-hint>
          </mat-form-field>
        </app-credencial-api>
      }
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </section>
  `,
  styles: `
    :host {
      display: block;
      margin-top: 8px;
    }
    h3 {
      margin: 0 0 4px;
      font-size: 14px;
    }
    .modos {
      display: flex;
      gap: 16px;
      margin-bottom: 4px;
    }
    .dica {
      margin: 4px 0 0;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .erro {
      color: var(--ts-idle-fg);
    }
  `,
})
export class EnvioFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly dialog = inject(MatDialog);

  /** E-mail digitado na aba (ainda não salvo): usuário do Testar quando o campo vem vazio. */
  readonly emailColaborador = input('');

  protected readonly credencial = CREDENCIAL_SMTP;
  protected readonly form = inject(FormBuilder).nonNullable.group({
    modo: ['cliente'],
    servidor: ['', Validators.maxLength(253)],
    porta: [587, [Validators.min(1), Validators.max(65535)]],
    seguranca: ['starttls'],
    usuario: ['', Validators.maxLength(254)],
  });
  protected readonly senha = new FormControl('', { nonNullable: true });
  protected readonly senhaSalva = signal(false);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly resultado = signal<ResultadoTeste | null>(null);
  protected readonly modo = toSignal(this.form.controls.modo.valueChanges, {
    initialValue: this.form.controls.modo.value,
  });

  constructor() {
    this.form.valueChanges.subscribe(() => this.resultado.set(null));
    this.api
      .envio()
      .then((e) => this.preencher(e))
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)));
  }

  /** O que impede salvar ('' = nada): SMTP exige o servidor; o resto o Go confere. */
  problema(): string {
    let motivo = '';
    if (this.form.controls.modo.value === 'smtp' && !this.form.controls.servidor.value.trim()) {
      motivo = 'Informe o servidor SMTP.';
    } else if (this.form.invalid) {
      this.form.markAllAsTouched();
      motivo = 'Porta de 1 a 65535.';
    }
    return motivo;
  }

  /** Grava o modo e o servidor; senha digitada vai ao cofre. */
  async salvar(): Promise<void> {
    this.preencher(await this.api.salvarEnvio(this.envio(), this.senha.value));
  }

  /** 587 ↔ 465 ao trocar a segurança, se a porta era a usual da outra. */
  protected trocarSeguranca(): void {
    const { seguranca, porta } = this.form.getRawValue();
    if (seguranca === 'tls' && porta === 587) {
      this.form.controls.porta.setValue(465);
    } else if (seguranca === 'starttls' && porta === 465) {
      this.form.controls.porta.setValue(587);
    }
  }

  protected ajuda(): void {
    this.dialog.open(EnvioAjudaComponent, { width: '560px', maxWidth: 'calc(100vw - 32px)' });
  }

  /** Login com o que está na tela (senha vazia = a salva), sem gravar (RF34). */
  protected async testar(): Promise<void> {
    this.ocupado.set(true);
    this.resultado.set(null);
    try {
      const envio = this.envio();
      envio.usuario = envio.usuario.trim() || this.emailColaborador().trim();
      const texto = await this.api.testarSmtp(envio, this.senha.value);
      this.resultado.set({ ok: true, texto });
    } catch (e) {
      this.resultado.set({ ok: false, texto: mensagemDeErro(e) });
    } finally {
      this.ocupado.set(false);
    }
  }

  protected async remover(): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Remover senha',
      mensagem:
        'Apagar a senha do SMTP do cofre do sistema? O envio por SMTP fica sem senha até você digitar outra.',
      confirmar: 'Remover',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    this.ocupado.set(true);
    try {
      this.preencher(await this.api.removerSenhaSmtp());
      this.erro.set('');
      this.toast.sucesso('Senha do SMTP removida');
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }

  private envio(): Envio {
    const v = this.form.getRawValue();
    return { ...envioVazio(), ...v, porta: Number(v.porta) || 0, senhaSalva: this.senhaSalva() };
  }

  private preencher(e: Envio): void {
    this.form.setValue(
      {
        modo: e.modo,
        servidor: e.servidor,
        porta: e.porta,
        seguranca: e.seguranca,
        usuario: e.usuario,
      },
      { emitEvent: true },
    );
    this.senha.setValue('');
    this.senhaSalva.set(e.senhaSalva);
    this.resultado.set(null);
  }
}
