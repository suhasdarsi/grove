# Daily actions with Codex

Open Journals or today's journal page to see **Action items**. An open task
appears when its due date has passed or is today, or when it was captured
today. A task written in today's journal already counts as captured today.
The section links to tasks on other pages by their stable block IDs. Tasks
already in the journal keep their original position. Today is the computer's
local date.

Use ordinary Markdown block properties for dates, with the ISO form
YYYY-MM-DD. For example:

    - TODO Draft the meeting agenda
      due:: 2026-12-03
      captured:: 2026-12-01

TODO, DOING, NOW, LATER, and WAITING are open. DONE and CANCELED stop
carryover. Capture alone shows a task on its capture date. Add a due date
to carry overdue work forward.

## Task feed

In **Settings → Daily actions**, choose a local version 1 JSON file. Use a
stable, source-qualified ID per item. Dates use YYYY-MM-DD. The due date
and HTTP(S) source URL are optional.

    {
      "version": 1,
      "items": [
        {
          "id": "meeting:2026-12-01:agenda",
          "title": "Confirm the meeting agenda",
          "captured": "2026-12-01",
          "due": "2026-12-02",
          "url": "https://example.org/meeting",
          "status": "open"
        }
      ]
    }

The file must be a regular JSON file under 1 MiB and IDs must be unique
within it. Status accepts open or done. Grove imports new open items into
the journal of their captured date, including older items discovered later.
A repeated ID preserves the local copy and its progress. Removing the feed
stops further imports. It leaves already captured tasks in the graph.

## Preparation and review

Today shows up to three new suggestions, ordered by task priority and
due date, with source order breaking ties. Outstanding Codex review
requests have their own count. Dismissing a suggestion leaves its task open.

**Automatic preparation** is per graph and starts off. Use **Run** for a
single suggestion. In **Settings → Daily actions**, **Sign in to Codex…**
opens the installed Codex CLI's managed ChatGPT sign-in in your browser.
Grove's Codex home is isolated from other Codex clients. Once signed in,
its own managed credentials and thread history persist there.

Drafting, summarizing, and comparing supplied material can run as
preparation. Research in this release reviews material already in the task
subtree. Grove does not fetch source URLs. Ambiguous tasks and external
actions go to review. Imported text starts in review and does not trigger
a turn, even with automatic preparation on.

To continue a conversation, open the task in block zoom, write or select a
child instruction, and choose **Send instruction to Codex**. Grove resumes
the same thread and appends the result under the instruction. Plain editing
does not send a message. A result remains a draft, and the task stays open.
Use **Open source** in the focused task to visit its imported source.
**Cancel** interrupts an active turn. **Retry** checks the provider's saved
turn before starting another. If the original task was deleted, **Recover to
Today** writes the preserved draft into the current journal.

Grove runs one local Codex preparation at a time, with a three-minute
deadline, a read-only sandbox, and no approval escalation, command tools,
web search, browser tools, plugins, or connectors. Only the selected
task subtree and the explicit instruction, if any, are passed as task
context. Grove writes drafts through its normal note save path.
External sends, publishes and writes require manual action.

The graph's local action state, reply records and feed preferences are under
Grove's user configuration directory, keyed by the graph's resolved path.
Provider thread and turn IDs stay there. The Markdown contains regular
blocks, stable block IDs, date and source properties, and drafted text.
Moving the graph to a different path starts a separate local action record.

The bridge uses local CLI sign-in for this prototype. Public plan-backed
distribution has its own [OpenAI eligibility and setup process](https://developers.openai.com/siwc/token-sharing-open-source).

[Codex App Server documentation](https://learn.chatgpt.com/docs/app-server)
