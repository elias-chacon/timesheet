import { TestBed } from '@angular/core/testing';

import { App } from './app';
import { TimesheetApi } from './core/timesheet-api';
import { apiFalsa } from './testing/painel-fixture';

describe('App', () => {
  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [App],
      providers: [{ provide: TimesheetApi, useValue: apiFalsa() }],
    }).compileComponents();
  });

  it('mostra a versão vinda do backend e o dashboard', async () => {
    const fixture = TestBed.createComponent(App);
    await fixture.whenStable();
    fixture.detectChanges();

    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('[data-testid="versao"]')?.textContent).toContain('Timesheet 1.0.1');
    expect(el.querySelector('app-dashboard-page')).not.toBeNull();
  });
});
