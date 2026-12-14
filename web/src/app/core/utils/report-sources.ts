import type { Insight } from '../models/report';

const markdownLink = String.raw`\[([^\]\r\n]+)\]\((https?:\/\/(?:[^\s()]|\([^\s()]*\))+)\)`;
const trailingCitations = new RegExp(
  String.raw`[ \t]*(?:${markdownLink})(?:[ \t]*[·,;][ \t]*(?:${markdownLink}))*[ \t]*$`,
  'gm',
);

/** Moves citations from older article prose into the report's Sources list. */
export function collectReportSources(insight: Insight): Insight {
  const sources = new Set<string>();
  const addSource = (value: string) => {
    const url = value.trim();
    if (/^https?:\/\/[^\s<>]+$/.test(url)) sources.add(url);
  };
  const links = new RegExp(markdownLink, 'g');

  for (const source of insight.sources) {
    const matches = [...source.matchAll(links)];
    if (matches.length) {
      for (const match of matches) addSource(match[2]);
    } else {
      addSource(source);
    }
  }
  for (const source of insight.reason_sources ?? []) addSource(source);
  addSource(insight.launch_url);
  for (const event of insight.timeline) addSource(event.source_url);

  const prose = (value: string) =>
    value
      .replace(trailingCitations, (citations) => {
        for (const match of citations.matchAll(links)) addSource(match[2]);
        return '';
      })
      .replace(links, (_, label: string, url: string) => {
        addSource(url);
        return label;
      });

  return {
    ...insight,
    why_popular: Array.isArray(insight.why_popular)
      ? insight.why_popular.map(prose)
      : prose(insight.why_popular),
    problem: insight.problem === undefined ? undefined : prose(insight.problem),
    solution: insight.solution === undefined ? undefined : prose(insight.solution),
    problem_solved: insight.problem_solved === undefined ? undefined : prose(insight.problem_solved),
    target_users: prose(insight.target_users),
    launch_channel: prose(insight.launch_channel),
    how_it_spread: prose(insight.how_it_spread),
    timeline: insight.timeline.map((event) => ({ ...event, event: prose(event.event) })),
    sources: [...sources],
  };
}
