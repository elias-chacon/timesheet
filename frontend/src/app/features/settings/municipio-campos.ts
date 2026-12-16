import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  linkedSignal,
  model,
  signal,
} from '@angular/core';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';

import { EstadoTela, MunicipioTela, TimesheetApi } from '../../core/timesheet-api';

/** Nenhum município escolhido. */
export const SEM_MUNICIPIO: MunicipioTela = { ibge: 0, nome: '', uf: '' };

/** Espera depois da última tecla antes de buscar. */
const ESPERA_BUSCA_MS = 200;

/**
 * UF e Município da lista do IBGE (RF22, RF31): a UF num seletor e o
 * município num autocompletar que busca no Go por parte do nome, sem acento.
 * Digitar sem escolher na lista deixa o município vazio (ibge 0).
 */
@Component({
  selector: 'app-municipio-campos',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatAutocompleteModule, MatFormFieldModule, MatInputModule, MatSelectModule],
  template: `
    <mat-form-field class="uf" subscriptSizing="dynamic">
      <mat-label>UF</mat-label>
      <mat-select
        [attr.data-testid]="prefixo() + '-uf'"
        [value]="uf()"
        [disabled]="desabilitado()"
        (selectionChange)="trocarUf($event.value)"
      >
        @for (e of estados(); track e.uf) {
          <mat-option [value]="e.uf">{{ e.uf }} · {{ e.nome }}</mat-option>
        }
      </mat-select>
    </mat-form-field>
    <mat-form-field class="municipio" subscriptSizing="dynamic">
      <mat-label>Município</mat-label>
      <input
        matInput
        [attr.data-testid]="prefixo() + '-municipio'"
        placeholder="Digite parte do nome"
        [value]="texto()"
        [disabled]="!uf() || desabilitado()"
        [matAutocomplete]="lista"
        (input)="digitar($any($event.target).value)"
      />
      <mat-autocomplete
        #lista="matAutocomplete"
        [displayWith]="nomeDe"
        (optionSelected)="escolher($event.option.value)"
      >
        @for (m of opcoes(); track m.ibge) {
          <mat-option [value]="m">{{ m.nome }}</mat-option>
        }
      </mat-autocomplete>
    </mat-form-field>
  `,
  styles: `
    :host {
      display: flex;
      flex-wrap: wrap;
      gap: 8px 12px;
      align-items: center;
    }
    .uf {
      width: 190px;
    }
    .municipio {
      flex: 1 1 220px;
    }
  `,
})
export class MunicipioCamposComponent {
  private readonly api = inject(TimesheetApi);

  readonly estados = input.required<EstadoTela[]>();
  readonly municipio = model<MunicipioTela>(SEM_MUNICIPIO);
  readonly prefixo = input('localizacao');
  readonly desabilitado = input(false);

  protected readonly uf = linkedSignal(() => this.municipio().uf);
  protected readonly texto = linkedSignal(() => this.municipio().nome);
  protected readonly opcoes = signal<MunicipioTela[]>([]);
  protected readonly nomeDe = (m: MunicipioTela | string | null) =>
    typeof m === 'string' ? m : (m?.nome ?? '');
  private espera: ReturnType<typeof setTimeout> | undefined;
  private consulta = 0;

  protected trocarUf(uf: string): void {
    this.uf.set(uf);
    this.texto.set('');
    this.opcoes.set([]);
    this.municipio.set({ ...SEM_MUNICIPIO, uf });
  }

  protected digitar(texto: string): void {
    this.texto.set(texto);
    if (this.municipio().ibge !== 0) {
      this.municipio.set({ ...SEM_MUNICIPIO, uf: this.uf() });
    }
    clearTimeout(this.espera);
    this.espera = setTimeout(() => void this.buscar(texto), ESPERA_BUSCA_MS);
  }

  protected escolher(m: MunicipioTela): void {
    this.texto.set(m.nome);
    this.municipio.set(m);
  }

  private async buscar(texto: string): Promise<void> {
    const consulta = ++this.consulta;
    const lista = texto.trim() ? await this.api.municipios(this.uf(), texto) : [];
    if (consulta === this.consulta) {
      this.opcoes.set(lista);
    }
  }
}
