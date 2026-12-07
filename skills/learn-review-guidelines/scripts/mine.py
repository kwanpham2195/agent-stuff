"""Find review comments that PR authors acted on, newest merged PRs first, within a token budget.

Usage:
  python3 mine.py --repo OWNER/NAME --out DIR [--since YYYY-MM-DD] [--until YYYY-MM-DD]
                  [--token-budget N] [--humans-only] [--model haiku] [--workers 16] [--mine-workers 4]

Run from a clone of the repository (any branch). A candidate is a root review comment that (1) was
not written by the PR author, (2) shows acceptance (thread resolved or an accepting author reply)
without author pushback, and (3) whose discussed lines changed in a later commit of the same PR.
classify.py then asks a cheap model whether that change addresses the comment.

Walks back from --until (default yesterday, so every day read is complete) to --since (default: the
start of the history), then through each --backlog range a previous run left unread. It stops early
once the classifier has spent --token-budget tokens, or when fewer than RATE_LIMIT_HEADROOM GitHub
GraphQL points remain, so code review on the same account keeps working. Writes
DIR/acted_on.jsonl (confirmed comments, secrets redacted) and DIR/run.json (dates covered, counts, why
it stopped, the ranges left unread and any day the search could not list completely).
"""

from __future__ import annotations

import argparse
import json
import os
import re
import subprocess
import sys
import tempfile
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import date, timedelta
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import classify  # noqa: E402

ACCEPT = re.compile(
    r"\b(done|fixed|addressed|updated|good catch|nice catch|great catch|resolved|will fix|fixing|"
    r"you'?re right|makes sense|agreed|applied|removed|added|thanks|ty|fair|yep|yes)\b",
    re.I,
)
PUSHBACK = re.compile(
    r"\b(disagree|not a bug|intentional|intended|won'?t fix|wontfix|false positive|not an issue|"
    r"this is fine|working as intended|out of scope|nope|incorrect|not needed|already handled|"
    r"no longer relevant|leaving as[- ]is|keep(ing)? (it|this) as)\b",
    re.I,
)
IGNORED_BOTS = {"github-actions", "github-actions[bot]"}
WINDOW = 6  # lines around the discussed line that count as the discussed region
EXCERPT_LIMIT = 6000
SEARCH_LIMIT = 1000  # GitHub search returns at most this many results per query
RATE_LIMIT_HEADROOM = 1000  # GraphQL points left for the rest of the installation
# Measured by Factory on its monorepo: writing the rules from what this budget yields costs about as much again,
# and the whole run takes about 25 minutes.
DEFAULT_TOKEN_BUDGET = 10_000_000
HISTORY_START = date(2008, 1, 1)

SEARCH = """query($q: String!, $after: String) { rateLimit { remaining }
  search(query: $q, type: ISSUE, first: 50, after: $after) { issueCount pageInfo { hasNextPage endCursor }
  nodes { ... on PullRequest { number title mergedAt headRefOid author { login } reviewThreads { totalCount } } } } }"""
COMMENT_FIELDS = """pageInfo { hasNextPage endCursor } nodes { id databaseId body createdAt originalLine line diffHunk
      author { login __typename } originalCommit { oid } replyTo { databaseId } }"""
THREADS = (
    """query($owner: String!, $name: String!, $n: Int!, $after: String) { rateLimit { remaining }
  repository(owner: $owner, name: $name) {
  pullRequest(number: $n) { reviewThreads(first: 50, after: $after) { pageInfo { hasNextPage endCursor }
    nodes { id isResolved path comments(first: 100) { %s } } } } } }"""
    % COMMENT_FIELDS
)
THREAD_COMMENTS = (
    """query($id: ID!, $after: String) { rateLimit { remaining } node(id: $id) {
  ... on PullRequestReviewThread { comments(first: 100, after: $after) { %s } } } }"""
    % COMMENT_FIELDS
)


class RateLimitLow(Exception):
    """Fewer than RATE_LIMIT_HEADROOM GraphQL points remain."""


class GitReadFailed(Exception):
    """A commit or diff some threads of a PR need could not be read.

    ``rows`` holds the candidates from the PR's other threads, which were read normally.
    """

    def __init__(self, message: str, rows: list[dict] = ()):
        super().__init__(message)
        self.rows = list(rows)


class BudgetSpent(Exception):
    """The classifier has spent the token budget."""


def gh_graphql(query: str, **variables) -> dict:
    args = ["gh", "api", "graphql", "-f", f"query={query}"]
    for key, value in variables.items():
        if value is not None:
            args += ["-F" if isinstance(value, int) else "-f", f"{key}={value}"]
    for attempt in range(5):
        done = subprocess.run(args, capture_output=True, text=True)
        if done.returncode == 0:
            data = json.loads(done.stdout)["data"]
            remaining = (data.get("rateLimit") or {}).get(
                "remaining", RATE_LIMIT_HEADROOM
            )
            if remaining < RATE_LIMIT_HEADROOM:
                raise RateLimitLow(f"{remaining} GraphQL points left")
            return data
        time.sleep(15 * (attempt + 1))
    raise RuntimeError(done.stderr[-300:])


def git(*args: str) -> subprocess.CompletedProcess:
    # PRs are mined in parallel, so no fetch may start background maintenance or share FETCH_HEAD.
    return subprocess.run(
        ["git", "-c", "gc.auto=0", "-c", "maintenance.auto=false", *args],
        capture_output=True,
        text=True,
    )


def private_dir(path: Path) -> None:
    """Create ``path`` readable only by the current user; mined review history is not redacted."""
    path.mkdir(mode=0o700, parents=True, exist_ok=True)
    path.chmod(0o700)


def private_file(path: Path):
    """Open ``path`` for writing with owner-only permissions, including when it already exists."""
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    os.fchmod(fd, 0o600)
    return os.fdopen(fd, "w")


def merged_prs(
    repo: str,
    since: date,
    until: date,
    min_threads: int = 1,
    truncated: list | None = None,
):
    """Yield batches of merged PRs with review threads, newest first.

    A date range whose search exceeds SEARCH_LIMIT is split in half, newer half first, so no result is
    silently cut off and the walk never lists more history than it reaches. A single day that still
    exceeds it cannot be split further; it is read as far as the search goes and recorded in
    ``truncated``.
    """
    q = f"repo:{repo} is:pr is:merged merged:{since}..{until}"
    page = gh_graphql(SEARCH, q=q, after=None)["search"]
    if page["issueCount"] > SEARCH_LIMIT:
        if since < until:
            mid = since + (until - since) // 2
            yield from merged_prs(
                repo, mid + timedelta(days=1), until, min_threads, truncated
            )
            yield from merged_prs(repo, since, mid, min_threads, truncated)
            return
        print(
            f"  {since}: {page['issueCount']} merged PRs, more than the search can list",
            file=sys.stderr,
        )
        if truncated is not None:
            truncated.append(str(since))
    prs = []
    while True:
        prs += [
            n
            for n in page["nodes"]
            if n and n["reviewThreads"]["totalCount"] >= min_threads
        ]
        if not page["pageInfo"]["hasNextPage"]:
            break
        page = gh_graphql(SEARCH, q=q, after=page["pageInfo"]["endCursor"])["search"]
    if prs:
        yield sorted(prs, key=lambda p: p["mergedAt"], reverse=True)


def threads(repo: str, number: int) -> list[dict]:
    owner, name = repo.split("/")
    out, after = [], None
    while True:
        conn = gh_graphql(THREADS, owner=owner, name=name, n=number, after=after)[
            "repository"
        ]["pullRequest"]["reviewThreads"]
        for thread in conn["nodes"]:
            comments = thread["comments"]
            while comments["pageInfo"]["hasNextPage"]:
                page = gh_graphql(
                    THREAD_COMMENTS,
                    id=thread["id"],
                    after=comments["pageInfo"]["endCursor"],
                )["node"]["comments"]
                comments = {
                    "pageInfo": page["pageInfo"],
                    "nodes": comments["nodes"] + page["nodes"],
                }
            thread["comments"] = comments
            out.append(thread)
        if not conn["pageInfo"]["hasNextPage"]:
            return out
        after = conn["pageInfo"]["endCursor"]


def region_overlaps(diff: str, line: int | None) -> str:
    """Hunks of ``diff`` whose old-side range covers ``line`` (+/- WINDOW), or '' if none."""
    if not diff.strip():
        return ""
    if line is None:
        return diff[:EXCERPT_LIMIT]
    header, *hunks = re.split(r"(?m)^(?=@@ )", diff)
    kept = []
    for hunk in hunks:
        m = re.match(r"@@ -(\d+)(?:,(\d+))? \+\d+(?:,\d+)? @@", hunk)
        if m:
            start, length = int(m.group(1)), int(m.group(2) or "1")
            if start - WINDOW <= line <= start + max(length, 1) + WINDOW:
                kept.append(hunk)
    return (header.strip() + "\n" + "".join(kept))[:EXCERPT_LIMIT] if kept else ""


def is_bot(author: dict) -> bool:
    login = author.get("login") or ""
    return author.get("__typename") == "Bot" or login.endswith("[bot]")


def accepted(resolved: bool, author_replies: str) -> bool:
    return (resolved or bool(ACCEPT.search(author_replies))) and not PUSHBACK.search(
        author_replies
    )


def pr_candidates(repo: str, pr: dict, humans_only: bool) -> list[dict]:
    n, head, pr_author = (
        pr["number"],
        pr["headRefOid"],
        (pr.get("author") or {}).get("login"),
    )
    git(
        "fetch",
        "-q",
        "--no-write-fetch-head",
        "origin",
        f"+refs/pull/{n}/head:refs/review-guidelines/pr/{n}",
    )
    rows, failures = [], []
    for t in threads(repo, n):
        comments = t["comments"]["nodes"]
        if not comments:
            continue
        root, replies = comments[0], comments[1:]
        author = root.get("author") or {}
        login = author.get("login") or ""
        if root.get("replyTo") or login in IGNORED_BOTS or login == pr_author:
            continue
        if humans_only and is_bot(author):
            continue
        author_text = " ".join(
            r["body"]
            for r in replies
            if (r.get("author") or {}).get("login") == pr_author
        )
        if not accepted(t["isResolved"], author_text):
            continue
        commit = (root.get("originalCommit") or {}).get("oid")
        if not commit:
            failures.append("a review comment has no original commit")
            continue
        if git("cat-file", "-e", f"{commit}^{{commit}}").returncode != 0:
            git("fetch", "-q", "--no-write-fetch-head", "origin", commit)
        line = root.get("originalLine") or root.get("line")
        diff = git("diff", "--no-color", "-U3", commit, head, "--", t["path"])
        if diff.returncode != 0:
            failures.append(f"git diff failed: {diff.stderr.strip()[-300:]}")
            continue
        later = region_overlaps(diff.stdout, line)
        if not later:
            continue
        rows.append(
            {
                # The GraphQL node ID is always present and unique, unlike databaseId.
                "id": f"{n}-{root['id']}",
                "pr": n,
                "created_at": root["createdAt"],
                "path": t["path"],
                "line": line,
                "source": "bot" if is_bot(author) else "human",
                "comment": root["body"],
                "replies": [
                    {
                        "role": "author"
                        if (r.get("author") or {}).get("login") == pr_author
                        else "reviewer",
                        "body": r["body"],
                    }
                    for r in replies
                ],
                "resolved": t["isResolved"],
                "later_diff": later,
            }
        )
    if failures:
        raise GitReadFailed(
            f"PR {n}: {len(failures)} thread(s) unread: {failures[0]}", rows
        )
    return rows


def unread_range(
    since: date, until: date, merged_days: list[str], incomplete_days: list[str]
) -> dict | None:
    """The part of a newest-first walk over ``since..until`` that a stop left unread, or None if none.

    The newest day with a PR whose candidates were not all classified, or else the oldest day reached,
    is included, since a stop can land partway through a day.
    """
    frontier = (
        max(incomplete_days)
        if incomplete_days
        else min(merged_days)
        if merged_days
        else None
    )
    end = min(until, date.fromisoformat(frontier)) if frontier else until
    if end < since:
        return None
    return {"since": str(since), "until": str(end)}


class Budget:
    """Classifier tokens spent so far, shared by the worker threads."""

    def __init__(self, limit: int):
        self.limit, self.spent, self._lock = limit, 0, threading.Lock()

    def add(self, tokens: int) -> None:
        with self._lock:
            self.spent += tokens

    def exhausted(self) -> bool:
        with self._lock:
            return self.spent >= self.limit


def mine(
    repo: str,
    since: date,
    until: date,
    out: Path,
    budget: Budget,
    humans_only: bool,
    model: str,
    workers: int,
    mine_workers: int = 4,
    candidates_for=pr_candidates,
    classify_one=classify.classify,
    backlog: list[tuple[date, date]] = (),
    record_unread: bool = True,
) -> dict:
    """Mine and classify newest first until the budget, the rate-limit headroom or ``since`` stops it.

    ``backlog`` ranges are walked after ``since..until``. With ``record_unread``, run.json lists every
    range a stop left unread, so a later run can pass them back as ``backlog``.
    """
    cache = out / "verdicts"
    private_dir(cache)
    rows, merged, mining, pending, stopped = [], [], [], [], "start"
    incomplete, truncated, failed, git_failed, row_day = [], [], [], [], {}
    lock = threading.Lock()

    def work(row: dict, day: str, workdir: str) -> None:
        # Checked per call, so candidates queued before the budget ran out are never classified.
        if budget.exhausted():
            with lock:
                incomplete.append(day)
            return
        verdict, tokens = classify_one(row, model, workdir)
        budget.add(tokens)
        if not verdict:
            # A candidate the classifier could not judge keeps its day unread, so a refresh retries it.
            with lock:
                incomplete.append(day)
                failed.append(row["id"])
            return
        if verdict:
            with private_file(cache / f"{row['id']}.json") as fh:
                fh.write(json.dumps(verdict))

    def mine_pr(pr: dict, workdir: str) -> None:
        day = pr["mergedAt"][:10]
        try:
            found = candidates_for(repo, pr, humans_only)
        except RateLimitLow:
            # The PR was not read, so its day stays unread.
            with lock:
                incomplete.append(day)
            raise
        except GitReadFailed as error:
            # Not retried: a commit a force push removed never comes back. The unreadable threads
            # are reported in run.json; the PR's other threads are kept.
            print(f"  {error}", file=sys.stderr)
            with lock:
                git_failed.append(str(error))
            found = error.rows
        with lock:
            row_day.update({row["id"]: day for row in found})
            rows.extend(found)
            merged.append(day)
            if len(merged) % 25 == 0:
                print(
                    f"  {len(merged)} PRs back to {min(merged)}, {len(rows)} candidates, {budget.spent} tokens",
                    file=sys.stderr,
                )
        for row in found:
            if not (cache / f"{row['id']}.json").exists():
                pending.append(pool.submit(work, row, day, workdir))

    def busy(futures: list, limit: int) -> bool:
        for f in futures:
            if f.done() and f.exception():
                raise f.exception()
        return sum(not f.done() for f in futures) >= limit

    ranges = [(since, until), *backlog]
    unread = []
    with (
        tempfile.TemporaryDirectory() as workdir,
        ThreadPoolExecutor(max_workers=workers) as pool,
        ThreadPoolExecutor(max_workers=mine_workers) as miners,
    ):
        index, range_merged_from, range_incomplete_from = 0, 0, 0
        try:
            for index, (range_since, range_until) in enumerate(ranges):
                range_merged_from, range_incomplete_from = len(merged), len(incomplete)
                for batch in merged_prs(
                    repo, range_since, range_until, truncated=truncated
                ):
                    for pr in batch:
                        # Waiting for in-flight work keeps the overshoot past the budget to a few calls.
                        while busy(mining, mine_workers) or busy(pending, 2 * workers):
                            time.sleep(0.2)
                        if budget.exhausted():
                            raise BudgetSpent()
                        mining.append(miners.submit(mine_pr, pr, workdir))
                for f in mining:
                    f.result()
                for f in pending:
                    f.result()
                if len(incomplete) > range_incomplete_from:
                    raise BudgetSpent()
        except BudgetSpent:
            stopped = "budget"
        except RateLimitLow as low:
            print(f"stopping early: {low}", file=sys.stderr)
            stopped = "rate_limit"
        for f in mining:
            # Wait for in-flight PRs. A late rate-limit stop has already marked its day unread; any
            # other error would leave a day silently unread, so it ends the run.
            error = f.exception()
            if error and not isinstance(error, RateLimitLow):
                raise error
        for f in pending:
            f.result()
        # A failed classification outranks the other stop reasons: those candidates were never judged.
        if failed:
            stopped = "classifier_failed"
        if stopped != "start":
            current = unread_range(
                *ranges[index],
                merged[range_merged_from:],
                incomplete[range_incomplete_from:],
            )
            unread = ([current] if current else []) + [
                {"since": str(s), "until": str(u)} for s, u in ranges[index + 1 :]
            ]
    oldest = min(merged) if merged else None
    prs_read = len(merged)

    kept = 0
    with private_file(out / "acted_on.jsonl") as fh:
        for r in rows:
            day = row_day.get(r["id"], "")
            # A refresh rereads its unread ranges, so evidence from them waits for that run and is
            # never counted twice.
            if record_unread and any(u["since"] <= day <= u["until"] for u in unread):
                continue
            f = cache / f"{r['id']}.json"
            if f.exists() and json.loads(f.read_text())["verdict"] == "addressed":
                kept += 1
                fh.write(
                    json.dumps(
                        {
                            "pr": r["pr"],
                            "created_at": r["created_at"],
                            "source": r["source"],
                            "path": r["path"],
                            "comment": classify.redact(r["comment"])[:2000],
                        },
                        ensure_ascii=False,
                    )
                    + "\n"
                )
    summary = {
        "until": str(until),
        "oldest_merged": oldest,
        "stopped": stopped,
        "classifier_failures": len(failed),
        "classifier_error": classify.last_error() if failed else None,
        "git_failures": git_failed,
        "prs": prs_read,
        "candidates": len(rows),
        "acted_on": kept,
        "tokens": budget.spent,
        "unread": unread if record_unread else [],
        "truncated_days": sorted(set(truncated)),
    }
    with private_file(out / "run.json") as fh:
        fh.write(json.dumps(summary, indent=2) + "\n")
    return summary


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--repo", required=True)
    parser.add_argument("--out", required=True)
    parser.add_argument(
        "--since", help="oldest merge date to read (default: the start of the history)"
    )
    parser.add_argument(
        "--until", help="newest merge date to read (default: yesterday)"
    )
    parser.add_argument(
        "--backlog",
        action="append",
        default=[],
        metavar="SINCE..UNTIL",
        help="a range an earlier run left unread, read after the main range (repeatable)",
    )
    parser.add_argument("--token-budget", type=int, default=DEFAULT_TOKEN_BUDGET)
    parser.add_argument(
        "--humans-only",
        action="store_true",
        help="drop comments written by bot accounts",
    )
    parser.add_argument(
        "--model",
        default="haiku",
        help="Claude classifier model; a cheap model is enough",
    )
    parser.add_argument(
        "--workers", type=int, default=16, help="parallel classifier calls"
    )
    parser.add_argument(
        "--mine-workers", type=int, default=4, help="PRs mined in parallel"
    )
    args = parser.parse_args()
    out = Path(args.out)
    private_dir(out)
    since = date.fromisoformat(args.since) if args.since else HISTORY_START
    until = (
        date.fromisoformat(args.until)
        if args.until
        else date.today() - timedelta(days=1)
    )
    backlog = [
        tuple(date.fromisoformat(part) for part in value.split("..", 1))
        for value in args.backlog
    ]
    with tempfile.TemporaryDirectory() as workdir:
        classify.check(args.model, workdir)
    # A first build reads as far back as the budget allows, so only a refresh records what it left unread.
    summary = mine(
        args.repo,
        since,
        until,
        out,
        Budget(args.token_budget),
        args.humans_only,
        args.model,
        args.workers,
        args.mine_workers,
        backlog=backlog,
        record_unread=args.since is not None,
    )
    print(json.dumps(summary), file=sys.stderr)


if __name__ == "__main__":
    main()
