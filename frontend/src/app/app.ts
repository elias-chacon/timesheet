import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { TimesheetApi } from './core/timesheet-api';
import { DashboardPage } from './features/dashboard/dashboard-page';

/** Casca do aplicativo: dashboard e versão no rodapé (RNF08). */
@Component({
  selector: 'app-root',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [DashboardPage],
  styleUrl: './app.scss',
  templateUrl: './app.html',
})
export class App {
  private readonly api = inject(TimesheetApi);
  protected readonly versao = signal('');

  constructor() {
    this.api.versao().then((v) => this.versao.set(v));
  }
}
