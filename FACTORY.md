# Twig factory

How a task becomes a reviewed local branch, using T3 Code. `AGENTS.md` still applies.
Everything stays on this machine: nothing is pushed, and no PR is opened.

## Roles
| Role | Who | Does |
| --- | --- | --- |
| Front desk | one long-lived T3 thread | takes tasks, writes the brief, starts a task thread, reports what needs the owner. Writes no code. |
| Builder | the task thread, [PERSON_NAME] | carries the whole task, from reproducing to the last fix |
| Reviewer | fresh Claude agent, [PERSON_NAME] or [PERSON_NAME] | reads the diff and check output; never sees the builder's reasoning |
| Owner | you | answers questions, merges, pushes, releases |

## A task
1. **Brief.** Goal, how to tell it is met, what must not change. If the goal is unclear, ask before starting.
2. **Thread.** One task, one T3 thread, one new worktree and branch from the local `main`.
3. **Build.** A bug is reproduced by a failing test first. While iterating, run only the file being changed.
4. **Use it.** A change a person can see or press is used in the running app, with the pointer and the keys:
   `python3 tests/use.py`, with a scene for what is new. Its window is clear and behind all others, so it is not
   the "open a window" below.
5. **Gate.** `scripts/check.sh` once, on the final commit; it holds the change to `LAWS.md`. All green, or the task is reported as stuck.
6. **Review.** A new reviewer: [PERSON_NAME] for core, disk, parsing, sync or anything that writes notes; [PERSON_NAME] otherwise.
   It labels findings Important or Nit. The same builder fixes Important ones. At most 3 rounds;
   re-reviews read only the new diff. The reviewer uses the change in the running app again, looking for what the
   scenes do not try. It also runs the longer search of the laws, `python3 scripts/laws.py --long` (about four
   minutes, other cases each time), in every review and not only before a release. A broken law is Important.
7. **Hand over.** Commit on the task branch. Report the branch, what changed, how it was checked and the Nits
   left. Stop there. The owner asks for the merge into local `main`.

## Never without the owner
Push, open a PR, merge, release, delete branches or worktrees, open a window, or change `DESIGN.md`, `SPEC.md` or `verify/`.
A task that needs one of these stops and asks.

**The laws.** An agent may add a law to `LAWS.md`, with its check. Only the owner may loosen or remove one, and
making its check allow more, try less or look away is loosening it. A change that needs that stops and asks.

## Limits
- At most 2 task threads at once, and only for tasks that touch different areas.
- One builder per task. No splitting a task between agents.

## Done means
A change a person can see or press was used in the running app before hand-off and again in review.
**"Not checked in a real window" means not ready to release.**

Gate green, no Important finding open, committed on the task branch, `CHANGELOG.md` and `REPO_MAP.md` updated where the change needs it.
