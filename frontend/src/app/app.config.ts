import {
  ApplicationConfig,
  inject,
  provideAppInitializer,
  provideBrowserGlobalErrorListeners,
} from '@angular/core';
import { MatPaginatorIntl } from '@angular/material/paginator';

import { TimesheetApi } from './core/timesheet-api';
import { Toast } from './core/toast';
import { PaginatorIntlPtBr } from './shared/ui/paginator-intl';

export const appConfig: ApplicationConfig = {
  providers: [
    provideBrowserGlobalErrorListeners(),
    { provide: MatPaginatorIntl, useClass: PaginatorIntlPtBr },
    // Tempo do toast salvo em Notificações internas (RNF17), sem segurar a abertura.
    provideAppInitializer(() => {
      const toast = inject(Toast);
      inject(TimesheetApi)
        .notificacoes()
        .then((c) => toast.definirTempo(c.toastSegundos))
        .catch(() => undefined);
    }),
  ],
};
