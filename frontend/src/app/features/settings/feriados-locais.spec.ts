import { TestBed } from '@angular/core/testing';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa } from '../../testing/painel-fixture';
import { PeriodStore } from '../dashboard/period-store';
import { FeriadosFormComponent } from './feriados-form';

const esperar = (ms = 0) => new Promise((r) => setTimeout(r, ms));

async function montar(api = apiFalsa()) {
  const store = { recarregarPainel: vi.fn().mockResolvedValue(undefined) };
  TestBed.configureTestingModule({
    imports: [FeriadosFormComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: PeriodStore, useValue: store },
    ],
  });
  const fixture = TestBed.createComponent(FeriadosFormComponent);
  fixture.detectChanges();
  await esperar();
  await fixture.whenStable();
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const atualizar = async () => {
    await esperar();
    await fixture.whenStable();
    fixture.detectChanges();
  };
  const botao = (rotulo: string, dentro = 'body') =>
    Array.from(document.querySelectorAll<HTMLButtonElement>(`${dentro} button`)).find(
      (b) => b.getAttribute('aria-label') === rotulo || b.textContent?.trim() === rotulo,
    )!;
  const porId = (id: string) => el.querySelector<HTMLElement>(`[data-testid="${id}"]`)!;
  return { fixture, el, api, store, atualizar, botao, porId };
}

describe('Aba Feriados: localização e feriados do cliente', () => {
  it('Detectar pré-preenche com a origem e só Salvar grava, depois da janela de diferenças (RF22, RF30, RN40)', async () => {
    const { el, api, store, atualizar, botao, porId } = await montar();
    porId('detectar-localizacao').click();
    await atualizar();
    expect(porId('aviso-deteccao').textContent).toContain('Detectado pelo IP (aproximado)');
    expect(el.querySelector<HTMLInputElement>('[data-testid="localizacao-municipio"]')!.value).toBe(
      'São Paulo',
    );
    expect(api.salvarLocalizacao).not.toHaveBeenCalled();

    porId('salvar-localizacao').click();
    await vi.waitFor(() =>
      expect(document.querySelector('app-diferencas-dialog')?.textContent).toContain(
        'Feriados de Curitiba/PR → São Paulo/SP',
      ),
    );
    const janela = document.querySelector('app-diferencas-dialog')!;
    expect(janela.textContent).toContain('1 dia será limpo e 0 preenchidos');
    expect(janela.textContent).toContain('Clientes afetados: ABC');
    expect(api.preverLocalizacao).toHaveBeenCalledWith(
      { alvo: 'colaborador', ibge: 3550308, fonte: '', incluirFacultativos: false },
      2026,
    );
    janela.querySelector<HTMLInputElement>('[data-testid="sai-9"] input')!.click();
    botao('Confirmar', 'app-diferencas-dialog').click();
    await vi.waitFor(() =>
      expect(api.salvarLocalizacao).toHaveBeenCalledWith(
        expect.objectContaining({ ibge: 3550308 }),
        [9],
      ),
    );
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Localização salva: 1 dia limpo'),
    );
    expect(store.recarregarPainel).toHaveBeenCalled();
  });

  it('Cancelar na janela não grava e volta à cidade gravada (RF30)', async () => {
    const { el, api, atualizar, botao, porId } = await montar();
    porId('detectar-localizacao').click();
    await atualizar();
    porId('salvar-localizacao').click();
    await vi.waitFor(() => expect(document.querySelector('app-diferencas-dialog')).not.toBeNull());
    botao('Cancelar', 'app-diferencas-dialog').click();
    await vi.waitFor(() => expect(document.querySelector('app-diferencas-dialog')).toBeNull());
    await atualizar();
    expect(api.salvarLocalizacao).not.toHaveBeenCalled();
    expect(el.querySelector<HTMLInputElement>('[data-testid="localizacao-municipio"]')!.value).toBe(
      'Curitiba',
    );
  });

  it('primeira localização salva direto, sem janela', async () => {
    const api = apiFalsa();
    api.preverLocalizacao.mockResolvedValueOnce({
      abre: false,
      de: '',
      para: 'São Paulo/SP',
      ano: 2026,
      anoAtual: 2026,
      saem: [],
      entram: [],
      ficam: [],
      clientes: [],
      limpos: 0,
      preenchidos: 0,
    });
    const { atualizar, porId } = await montar(api);
    porId('detectar-localizacao').click();
    await atualizar();
    porId('salvar-localizacao').click();
    await vi.waitFor(() =>
      expect(api.salvarLocalizacao).toHaveBeenCalledWith(expect.anything(), []),
    );
    expect(document.querySelector('app-diferencas-dialog')).toBeNull();
  });

  it('lista os locais do cliente e incluir abre a replicação com notas e bloqueio (RF23, RF32)', async () => {
    const { el, api, fixture, botao, porId } = await montar();
    expect(el.textContent).toContain('Estaduais e municipais · ABC');
    expect(porId('local-2026-09-08').textContent).toContain('Municipal · Curitiba/PR');

    const preencher = (id: string, valor: string) => {
      const c = el.querySelector<HTMLInputElement>(`[data-testid="${id}"]`)!;
      c.value = valor;
      c.dispatchEvent(new Event('input'));
    };
    preencher('local-data', '2026-11-20');
    preencher('local-motivo', 'Padroeira');
    fixture.detectChanges();
    await fixture.whenStable();
    porId('form-local').dispatchEvent(new Event('submit'));
    await vi.waitFor(() =>
      expect(document.querySelector('app-replicar-dialog')?.textContent).toContain(
        '(feriados de São Paulo/SP)',
      ),
    );
    const modal = document.querySelector('app-replicar-dialog')!;
    expect(modal.textContent).toContain("já tem 'Outro' nesta data");
    expect(
      modal.querySelector<HTMLInputElement>('[data-testid="replicar-4"] input')!.disabled,
    ).toBe(true);
    modal.querySelector<HTMLInputElement>('[data-testid="replicar-2"] input')!.click();
    botao('Confirmar', 'app-replicar-dialog').click();
    await vi.waitFor(() =>
      expect(api.salvarFeriadoLocal).toHaveBeenCalledWith(
        expect.objectContaining({
          id: 0,
          data: '2026-11-20',
          motivo: 'Padroeira',
          abrangencia: 'municipal',
        }),
        [2],
      ),
    );
    await vi.waitFor(() =>
      expect(document.body.textContent).toContain('Feriado incluído: 1 dia preenchido'),
    );
  });

  it('Não replicar grava só no cliente; Esc na replicação não grava', async () => {
    const { api, botao, porId } = await montar();
    botao('Editar Nossa Senhora da Luz').click();
    porId('form-local').dispatchEvent(new Event('submit'));
    await vi.waitFor(() => expect(document.querySelector('app-replicar-dialog')).not.toBeNull());
    expect(document.querySelector('app-replicar-dialog')?.textContent).toContain(
      'vale em todos os clientes marcados',
    );
    botao('Não replicar', 'app-replicar-dialog').click();
    await vi.waitFor(() =>
      expect(api.salvarFeriadoLocal).toHaveBeenCalledWith(expect.objectContaining({ id: 9 }), []),
    );
  });

  it('excluir local diz em quais clientes continua (RN41)', async () => {
    const { api, botao } = await montar();
    botao('Excluir Nossa Senhora da Luz').click();
    await vi.waitFor(() =>
      expect(document.querySelector('ts-confirm-dialog')?.textContent).toContain(
        'Continua em XYZ.',
      ),
    );
    botao('Excluir', 'ts-confirm-dialog').click();
    await vi.waitFor(() => expect(api.excluirFeriadoLocal).toHaveBeenCalledWith(9));
  });

  it('cliente com localização própria e facultativos salva pela janela; sem localização avisa e trava (RF31, RN31)', async () => {
    const api = apiFalsa();
    const aba = await api.abaFeriados(2026);
    api.abaFeriados.mockResolvedValue({
      ...aba,
      localizacao: { ibge: 0, nome: '', uf: '' },
      cliente: { ...aba.cliente, efetiva: { ibge: 0, nome: '', uf: '' } },
    });
    const { el, atualizar, porId } = await montar(api);
    expect(el.textContent).toContain('Informe a localização para feriados estaduais e municipais.');
    expect(el.querySelector<HTMLInputElement>('[data-testid="local-motivo"]')!.disabled).toBe(true);

    porId('incluir-facultativos').querySelector('input')!.click();
    await atualizar();
    porId('salvar-feriados-cliente').click();
    await vi.waitFor(() => expect(document.querySelector('app-diferencas-dialog')).not.toBeNull());
    expect(api.preverLocalizacao).toHaveBeenCalledWith(
      { alvo: 'cliente', fonte: 'colaborador', ibge: 0, incluirFacultativos: true },
      2026,
    );
  });
});
