import { Component, computed, inject, input } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { Insight } from '../../../core/models/report';
import { RepoMarks } from '../../../core/services/repo-marks';
import { routeLayout, routeStripLayout } from '../../../core/utils/route-layout';
import { MarkedText } from '../marked-text/marked-text';
import { RouteStrip } from '../route-strip/route-strip';

/**
 * A repo's timeline drawn as a metro route spaced by real dates. Phones get the same
 * route as a strip map, read one event at a time.
 */
@Component({
  selector: 'app-route-map',
  imports: [MarkedText, NgTemplateOutlet, RouteStrip],
  templateUrl: './route-map.html',
  styleUrl: './route-map.css',
})
export class RouteMap {
  readonly insight = input.required<Insight>();
  /** The report's date as a UTC timestamp; the route ends there. */
  readonly reportDay = input.required<number>();

  private readonly repoMarks = inject(RepoMarks, { optional: true });

  protected readonly layout = computed(() => routeLayout(this.insight(), this.reportDay()));
  protected readonly strip = computed(() => routeStripLayout(this.insight(), this.reportDay()));

  /** True for the stop a reader is pointing at through a date in the text. */
  protected isLit(times: number[]): boolean {
    const day = this.repoMarks?.activeDay() ?? null;
    return day !== null && times.includes(day);
  }
}
