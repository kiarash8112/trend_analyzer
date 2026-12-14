# Trend Analyzer

To understand GitHub trending repos, I had to copy repo URLs and ask an LLM what problem each one solves, and, although many other repos solve the same problem, why this one got so popular. So I made this process automatic for my own use.

This repo analyzes the GitHub daily trending page and gives you a sense of what new problems the world is struggling with and how people are solving them. You may also find sources to follow.

For every trending repo, it answers 3 questions right now:

1. **What problem does this repo solve?**
2. **How did it get popular?**
3. **Where was it introduced** that made it popular?

And it tries to give you the sense of the trending projects, not just the list.

## What you get

![A repo in the web UI: the problem, the answer, and its route to trending](docs/screenshot.png)

A daily report (`reports/<date>-daily.md` and `.json`) with, for each repo:

- the problem, the answer, and who it's for
- why it got popular (a list of reasons)
- where it launched (Hacker News, Reddit, X, a blog...) with the link and date
- a dated timeline, each event with its source
- a confidence level and the list of sources used

See [`reports/`](reports/) for real examples.

## How it works

1. Reads [github.com/trending](https://github.com/trending).
2. Collects evidence for each repo: GitHub repo data, star history and Hacker News posts.
3. Uses the local Claude Code or Codex CLI to research the repo and answer the questions.
4. Researches current attention on every run. Only launch details and sourced historical milestones from the local cache or the past month of reports are supplied as leads.
5. Checks that each popularity claim has a corresponding HTTP or HTTPS source and retries once for missing links or low confidence. If the retry fails, a valid low-confidence result is kept. A link alone cannot establish causation.
6. Saves per-attempt duration and confidence in the JSON report under `attempts`. Codex also reports input, cached input, output and reasoning tokens when available. Cached input and reasoning are included in the input and output totals respectively.


## Usage

Install and sign in to [Claude Code](https://claude.com/claude-code) for the default backend, or put the [Codex CLI](https://learn.chatgpt.com/docs/non-interactive-mode) on your PATH and run `codex login` to use Codex.

```bash
cp .env.example .env    # add GITHUB_TOKEN for star history

# analyze today's trending repos
go run ./cmd/analyze_trending

# analyze today's trending repos with Codex
go run ./cmd/analyze_trending -provider codex

# options
go run ./cmd/analyze_trending -since weekly -limit 5
#   -since         daily, weekly or monthly (default daily)
#   -limit         max repos to analyze (default 0, all repos GitHub returns)
#   -concurrency   repos analyzed in parallel (default 2)
#   -max-age       local history age limit (default 72h, 0 disables all historical context)
#   -provider      claude or codex (default ANALYSIS_PROVIDER or claude)
#   -model         model override for the selected provider

# just print the trending list
go run ./cmd/github_trending
```

Set `ANALYSIS_PROVIDER=codex` in `.env` to use Codex for future runs. Set `CODEX_MODEL` or `CLAUDE_MODEL` to choose that provider's model. Historical leads can come from either provider. Use `-max-age 0` to research every repository from scratch.

### Hosted daily reports

The **Daily trend reports** GitHub Actions workflow runs at 3:00 AM in `Asia/Tehran` and commits the day's Markdown and JSON reports to `main` after a successful analysis. It skips days whose reports are already present.

Add a billing-enabled OpenAI API key as the `CODEX_API_KEY` repository secret under **Settings → Secrets and variables → Actions**. The workflow uses API billing. Add `TREND_GITHUB_TOKEN` as an optional secret to enable star history. To test the schedule immediately, open **Actions → Daily trend reports → Run workflow** and select `main`.

### Web UI

```bash
go run ./cmd/report_server     # API on :8080
cd web && npm install && npm start   # UI on :4200
```

Or build the UI once (`cd web && npm run build`) and `report_server` will serve it too.

