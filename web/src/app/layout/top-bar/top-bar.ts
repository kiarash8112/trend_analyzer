import { Component, computed, inject, input } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Theme } from '../../core/services/theme';
import { ReportSummary } from '../../core/models/report';
import { DateTabs } from '../../shared/components/date-tabs/date-tabs';

@Component({
  selector: 'app-top-bar',
  imports: [RouterLink, DateTabs],
  templateUrl: './top-bar.html',
  styleUrl: './top-bar.css',
})
export class TopBar {
  protected readonly theme = inject(Theme);
  protected readonly themeAction = computed(() =>
    this.theme.resolved() === 'dark' ? 'Switch to light mode' : 'Switch to dark mode',
  );

  readonly reports = input<ReportSummary[]>([]);
  readonly current = input<string>();
}
