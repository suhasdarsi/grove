# Daily actions with Codex

Open Journals or today's journal page. An open task appears when its due date has passed or is today, or when it was captured
today. A task written in today's journal already counts as captured today.
Tasks written in Today stay in place. Tasks carried from other pages appear
under a regular `[[Action Item]]` outline block, with their nested notes.
Their checkbox changes the original task and supports Undo. Click a carried
row or its bullet to edit the task in the focused outline. Today uses the computer's local date.

Use ordinary child bullets for dates, with the ISO form
YYYY-MM-DD. For example:

    - TODO Draft the meeting agenda #[[Action Item]]
      - Due: 2026-12-03
      - Captured: 2026-12-01

TODO, DOING, NOW, LATER, and WAITING are open. DONE and CANCELED stop
carryover. Capture alone shows a task on its capture date. Add a due date
to carry overdue work forward. To insert the available fields, type `#act`
and choose **Action Item**. Any checkbox still works on its own.

## Connected tasks

Open **Settings → Sources** with **⌘,**. Choose an enabled MCP server from
your Codex configuration. Choose a JSON resource or a tool the server
advertises as read-only. To scope a tool to the tasks you want, enter its
arguments as a JSON object. Authenticate the server in Codex if needed.
Choose **Check tasks** to see how many open tasks the source returns, then
choose **Connect source** to import them.

Grove accepts a JSON array or a result with a standard task list such as
`tasks`, `items`, or `issues`. For other responses, supply the task list
path. Dots traverse objects and `*` traverses arrays, as in
`data.groups.*.tasks`. Use **Field mapping** for custom ID, title, status,
due-date, or link keys. Each source reads one response per refresh.

Grove checks connected sources when the graph opens and every ten minutes
while it is open. It imports open tasks into the journal on the day it
first sees them. When a task leaves the successful source result it stops
carrying into Today. Local edits and checkbox progress stay in the original
journal. **Disconnect** stops future reads of that source.

## Suggestions and review

Today shows up to three suggestions, ordered by task priority and due
date, with source order breaking ties. Suggestions and replies appear
as ordinary nested blocks. Outstanding Codex review requests stay in
the corresponding task's subtree.

Choose **More → Suggest actions** from Today to share excerpts from up
to three eligible tasks with Codex. Grove saves the plans by task and
context. Refreshing or reopening the graph reuses a completed plan.
Grove labels its fallback suggestions as local. The planner sorts advice
into **Agent can handle** and **Needs your review**. Imported work and
external actions stay in review even when the model marks them as ready.
Choose **Dismiss suggestion** from the focused task's More menu to leave
its task open without the suggestion.

## Hand off a task

Type an instruction as an immediate child of an open checkbox task and
press Enter at its end:

    - TODO Send a reply to the team
      - @agent Draft a short email with two possible meeting dates

A bare **@agent** asks Codex to prepare the next step from the task
context. A new **@agent** child continues the same task thread. A materially
edited, previously submitted instruction can be submitted again. The
checkbox remains the completion control. Grove does not start a turn when
it loads or pastes a mention, when the editor loses focus, or when it
refreshes advice. If Grove closes before a queued instruction starts,
type a fresh @agent child and press Enter.

**Sign in to Codex…** in **Settings → Agent** opens the installed
Codex CLI's managed ChatGPT sign-in. Its credentials and thread history
stay in Grove's dedicated Codex home.

Grove writes status and replies as nested blocks under the submitted
instruction. The focused task's More menu provides **Cancel Codex task**
and **Retry Codex task** when relevant. A retry checks the saved turn first.
From Today, **Recover deleted draft** writes a retained result into the
current journal when its task was deleted.

The local runner handles one request at a time with a three-minute
deadline, a read-only sandbox and no approval escalation, command tools,
web search, browser tools, plugins, or connectors. Research uses material
already in the task. Grove writes results through its normal note save
path. External sends, publishes, and writes require manual action.

The graph's local action state, reply records and connection preferences are under
Grove's user configuration directory, keyed by the graph's resolved path.
Provider thread and turn IDs stay there. The Markdown contains regular
blocks, stable block IDs, and drafted text.
Moving the graph to a different path starts a separate local action record.

The bridge uses local CLI sign-in for this prototype. Public plan-backed
distribution has its own [OpenAI eligibility and setup process](https://developers.openai.com/siwc/token-sharing-open-source).

[Codex App Server documentation](https://learn.chatgpt.com/docs/app-server)
