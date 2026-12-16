import { TestBed } from '@angular/core/testing';

import { MunicipioTela, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { MunicipioCamposComponent } from './municipio-campos';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

async function montar(municipio: MunicipioTela) {
  const api = apiFalsa();
  TestBed.configureTestingModule({
    imports: [MunicipioCamposComponent],
    providers: [{ provide: TimesheetApi, useValue: api }],
  });
  const fixture = TestBed.createComponent(MunicipioCamposComponent);
  fixture.componentRef.setInput('estados', [
    { uf: 'PR', nome: 'Paraná' },
    { uf: 'SP', nome: 'São Paulo' },
  ]);
  fixture.componentRef.setInput('municipio', municipio);
  fixture.detectChanges();
  await fixture.whenStable();
  const el = fixture.nativeElement as HTMLElement;
  const campo = () => el.querySelector<HTMLInputElement>('[data-testid="localizacao-municipio"]')!;
  return { fixture, api, el, campo };
}

describe('MunicipioCamposComponent', () => {
  it('sem UF o município fica desabilitado', async () => {
    const { campo } = await montar({ ibge: 0, nome: '', uf: '' });
    expect(campo().disabled).toBe(true);
  });

  it('digitar busca no Go, limpa a escolha e escolher na lista grava o município (RF22)', async () => {
    const { fixture, api, campo } = await montar({ ibge: 4106902, nome: 'Curitiba', uf: 'PR' });
    expect(campo().value).toBe('Curitiba');
    campo().focus();
    campo().value = 'sao jo';
    campo().dispatchEvent(new Event('input'));
    expect(fixture.componentInstance.municipio()).toEqual({ ibge: 0, nome: '', uf: 'PR' });
    await esperar(250);
    expect(api.municipios).toHaveBeenCalledWith('PR', 'sao jo');
    fixture.detectChanges();
    await fixture.whenStable();
    const opcao = Array.from(document.querySelectorAll<HTMLElement>('mat-option')).find((o) =>
      o.textContent?.includes('São José dos Pinhais'),
    )!;
    opcao.click();
    fixture.detectChanges();
    expect(fixture.componentInstance.municipio()).toEqual({
      ibge: 4125506,
      nome: 'São José dos Pinhais',
      uf: 'PR',
    });
    expect(campo().value).toBe('São José dos Pinhais');
  });
});
