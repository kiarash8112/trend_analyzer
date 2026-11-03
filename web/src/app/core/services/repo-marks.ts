import { Injectable, Signal, computed, signal } from '@angular/core';
import { RepoResult } from '../models/report';
import { DateMark, eventForDate } from '../utils/marks';
import { parseDay } from '../utils/dates';

/**
 * What date and version marks need to know about the repo on screen. One instance per slide, so
 * a date can tell whether it is on that repo's route and light up its stop.
 */
@Injectable()
export class RepoMarks {
  private source: Signal<RepoResult> | null = null;

  readonly repoName = computed(() => this.source?.().evidence.repo.name ?? '');
  /** The route event a reader is pointing at through a date, as its timestamp. */
  readonly activeDay = signal<number | null>(null);

  private readonly timeline = computed(() => this.source?.().insight?.timeline ?? []);

  bind(result: Signal<RepoResult>): void {
    this.source = result;
  }

  /** The timestamp of the route stop this date points at, or null when it is not on the route. */
  stopFor(mark: DateMark): number | null {
    const event = eventForDate(mark, this.timeline());
    return event ? parseDay(event.date) : null;
  }
}
