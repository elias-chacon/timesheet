import { TestBed } from '@angular/core/testing';
import { MatDialogRef } from '@angular/material/dialog';

import { ConfigPadrao, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, configPadrao } from '../../testing/painel-fixture';
import { PeriodStore } from '../dashboard/period-store';
import { letraDaColuna } from './header-preview';
import { SettingsDialogComponent } from './settings-dialog';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

interface Acesso {
  form: { controls: Record<string, { setValue(v: string): void }> };
  rotulosForm: { controls: Record<string, { setValue(v: string): void }> };
  projetos: { set(v: string[]): void };
  logo: { set(v: string): void; (): string };
  escolherLogo(e: Event): void;
}

async function montar(api = apiFalsa()) {
  const ref = { close: vi.fn() };
  TestBed.configureTestingModule({
    imports: [SettingsDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MatDialogRef, useValue: ref },
    ],
  });
  await TestBed.inject(PeriodStore).carregar();
  const fixture = TestBed.createComponent(SettingsDialogComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const salvar = () => [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Salvar')!;
  return { fixture, el, api, ref, comp: fixture.componentInstance as unknown as Acesso, salvar };
}

describe('SettingsDialogComponent', () => {
  it('mostra o padrão do Go no formulário, na pré-visualização e na lista', async () => {
    const { el } = await montar();
    const previa = el.querySelector('[data-testid="previa-cabecalho"]')!.textContent;
    expect(previa).toContain('Timesheet');
    expect(previa).toContain('Fulano de Tal');
    expect(el.querySelector('[data-testid="posicao-cabecalho"]')!.textContent).toContain('B3:J6');
    expect([...el.querySelectorAll<HTMLInputElement>('ts-list-editor .nome')].map((i) => i.value)).toEqual(['ABC', 'XYZ']);
    expect(el.textContent).toContain('Ajuste (sem rótulo)');
  });

  it('salva cabeçalho, rótulos, logo e lista; atualiza o dashboard e fecha (RF11)', async () => {
    const { fixture, comp, api, ref, salvar } = await montar();
    comp.form.controls['colaborador'].setValue('Beltrano');
    comp.form.controls['colunaInicial'].setValue('C');
    comp.rotulosForm.controls['colaborador'].setValue('Nome');
    comp.projetos.set(['ABC']);
    comp.logo.set('data:image/png;base64,AAAA');
    fixture.detectChanges();
    expect((fixture.nativeElement as HTMLElement).textContent).toContain('C3:K6');

    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalledWith(true));

    const enviado = api.salvarPadrao.mock.calls[0][0] as ConfigPadrao;
    expect(enviado).toMatchObject({ colaborador: 'Beltrano', colunaInicial: 'C', logo: 'data:image/png;base64,AAAA', projetosSistemas: ['ABC'] });
    expect(enviado.rotulos.find((r) => r.chave === 'colaborador')?.valor).toBe('Nome');
    expect(TestBed.inject(PeriodStore).projetosSistemas()).toEqual(['ABC']);
    expect(api.painel).toHaveBeenCalledTimes(2); // jornada pode ter mudado: painel recalculado
  });

  it('mostra a recusa do Go e não fecha', async () => {
    const api = apiFalsa();
    api.salvarPadrao.mockRejectedValue(new Error('Projeto/Sistema repetido: "ABC" e "abc"'));
    const { fixture, el, ref, salvar } = await montar(api);
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('Projeto/Sistema repetido');
    });
    expect(ref.close).not.toHaveBeenCalled();
  });

  it('formulário inválido não chama o Go', async () => {
    const { fixture, el, comp, api, salvar } = await montar();
    comp.form.controls['perfil'].setValue('');
    comp.form.controls['jornada'].setValue('8h');
    salvar().click();
    await fixture.whenStable();
    fixture.detectChanges();
    expect(api.salvarPadrao).not.toHaveBeenCalled();
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('Corrija os campos destacados');
  });

  it('recusa logo que não é PNG/JPG antes de ler o arquivo', async () => {
    const { fixture, el, comp } = await montar();
    const arquivo = new File(['GIF89a'], 'logo.gif', { type: 'image/gif' });
    comp.escolherLogo({ target: { files: [arquivo], value: 'x' } } as unknown as Event);
    fixture.detectChanges();
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('PNG ou JPG');
    expect(comp.logo()).toBe('');
  });

  it('lê PNG como data URL', async () => {
    const { comp } = await montar();
    const arquivo = new File([new Uint8Array([0x89, 0x50, 0x4e, 0x47])], 'logo.png', { type: 'image/png' });
    comp.escolherLogo({ target: { files: [arquivo], value: 'x' } } as unknown as Event);
    await vi.waitFor(() => expect(comp.logo()).toMatch(/^data:image\/png;base64,/));
  });

  it('nomeia colunas além do Z', () => {
    expect(letraDaColuna(0)).toBe('A');
    expect(letraDaColuna(25)).toBe('Z');
    expect(letraDaColuna(26)).toBe('AA');
    expect(letraDaColuna(33)).toBe('AH');
  });

  it('erro ao carregar aparece na tela', async () => {
    const api = apiFalsa();
    api.padrao.mockRejectedValue(new Error('banco fechado'));
    const { el } = await montar(api);
    expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
  });
});
