import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { FormBuilder, FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatTabsModule } from '@angular/material/tabs';

import { ConfigPadrao, RotuloPadrao, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { TsListEditorComponent } from '../../shared/ui/ts-list-editor';
import { PeriodStore } from '../dashboard/period-store';
import { HeaderPreviewComponent } from './header-preview';

/** Tamanho máximo da logo, conferido também no Go. */
const MAX_LOGO_BYTES = 2 * 1024 * 1024;

/**
 * Editar > Configurações (Design do Dashboard): por enquanto a aba Padrão da
 * planilha (RF11). Validação final e normalização no Go; vale para as próximas
 * planilhas (RN05), exceto a jornada.
 */
@Component({
  selector: 'app-settings-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatTabsModule,
    TsListEditorComponent,
    HeaderPreviewComponent,
  ],
  templateUrl: './settings-dialog.html',
  styleUrl: './settings-dialog.scss',
})
export class SettingsDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly store = inject(PeriodStore);
  private readonly ref = inject<MatDialogRef<SettingsDialogComponent, boolean>>(MatDialogRef);

  protected readonly colunas = Array.from({ length: 26 }, (_, i) => String.fromCharCode(65 + i));

  protected readonly form = inject(FormBuilder).nonNullable.group({
    titulo: ['', [Validators.required, Validators.maxLength(100)]],
    colaborador: ['', [Validators.required, Validators.maxLength(100)]],
    projeto: ['', [Validators.required, Validators.maxLength(100)]],
    perfil: ['', [Validators.required, Validators.maxLength(100)]],
    colunaInicial: ['B'],
    jornada: ['08:00', [Validators.required, Validators.pattern(/^\d{1,2}:\d{2}$/)]],
  });
  protected readonly rotulosForm = new FormGroup<Record<string, FormControl<string>>>({});

  protected readonly rotulos = signal<RotuloPadrao[]>([]);
  protected readonly logo = signal('');
  protected readonly projetos = signal<string[]>([]);
  protected readonly carregando = signal(true);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');

  private readonly valores = toSignal(this.form.valueChanges, { initialValue: this.form.getRawValue() });
  private readonly valoresRotulos = toSignal(this.rotulosForm.valueChanges, { initialValue: {} });

  protected readonly rotulosCabecalho = computed(() => this.rotulos().filter((r) => r.grupo === 'cabecalho'));
  protected readonly rotulosTabela = computed(() => this.rotulos().filter((r) => r.grupo === 'tabela'));
  protected readonly linhasPrevia = computed(() => {
    const v = this.valores();
    const r = this.valoresRotulos() as Record<string, string | undefined>;
    const rotulo = (chave: string) => r[chave] || this.rotulos().find((x) => x.chave === chave)?.padrao || '';
    return [
      { rotulo: rotulo('colaborador'), valor: v.colaborador ?? '' },
      { rotulo: rotulo('projeto'), valor: v.projeto ?? '' },
      { rotulo: rotulo('perfil'), valor: v.perfil ?? '' },
    ];
  });
  protected readonly tituloPrevia = computed(() => this.valores().titulo ?? '');
  protected readonly colunaPrevia = computed(() => this.valores().colunaInicial ?? 'B');

  constructor() {
    this.api
      .padrao()
      .then((config) => this.preencher(config))
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)))
      .finally(() => this.carregando.set(false));
  }

  protected escolherLogo(evento: Event): void {
    const campo = evento.target as HTMLInputElement;
    const arquivo = campo.files?.[0];
    campo.value = '';
    if (!arquivo) {
      return;
    }
    if (!['image/png', 'image/jpeg'].includes(arquivo.type) || arquivo.size > MAX_LOGO_BYTES) {
      this.erro.set('A logo deve ser PNG ou JPG de até 2 MB.');
      return;
    }
    const leitor = new FileReader();
    leitor.onload = () => {
      this.logo.set(String(leitor.result));
      this.erro.set('');
    };
    leitor.readAsDataURL(arquivo);
  }

  protected async salvar(): Promise<void> {
    if (this.form.invalid) {
      this.form.markAllAsTouched();
      this.erro.set('Corrija os campos destacados.');
      return;
    }
    this.ocupado.set(true);
    this.erro.set('');
    try {
      const valoresRotulos = this.rotulosForm.getRawValue();
      const config: ConfigPadrao = {
        ...this.form.getRawValue(),
        logo: this.logo(),
        rotulos: this.rotulos().map((r) => ({ ...r, valor: valoresRotulos[r.chave] ?? '' })),
        projetosSistemas: this.projetos(),
      };
      const salvo = await this.api.salvarPadrao(config);
      await this.store.padraoSalvo(salvo);
      this.ref.close(true);
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.ocupado.set(false);
    }
  }

  private preencher(config: ConfigPadrao): void {
    this.form.setValue({
      titulo: config.titulo,
      colaborador: config.colaborador,
      projeto: config.projeto,
      perfil: config.perfil,
      colunaInicial: config.colunaInicial,
      jornada: config.jornada,
    });
    for (const r of config.rotulos) {
      this.rotulosForm.addControl(r.chave, new FormControl(r.valor, { nonNullable: true, validators: Validators.maxLength(40) }));
    }
    this.rotulos.set(config.rotulos);
    this.logo.set(config.logo);
    this.projetos.set(config.projetosSistemas);
  }
}
