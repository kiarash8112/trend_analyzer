import { Injectable } from '@angular/core';
import { httpResource } from '@angular/common/http';
import { ReportSummary, RepoResult } from '../models/report';
import { collectReportSources } from '../utils/report-sources';

@Injectable({ providedIn: 'root' })
export class ReportApi {
  /** All saved reports, newest first. */
  readonly list = httpResource<ReportSummary[]>(() => '/api/reports');

  /** The results of one report; call from an injection context. Skips the request while name is undefined. */
  report(name: () => string | undefined) {
    return httpResource<RepoResult[]>(
      () => {
        const n = name();
        return n ? `/api/reports/${encodeURIComponent(n)}` : undefined;
      },
      {
        parse: (response) =>
          (response as RepoResult[]).map((result) =>
            result.insight ? { ...result, insight: collectReportSources(result.insight) } : result,
          ),
      },
    );
  }
}
