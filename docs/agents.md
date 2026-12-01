# Agents in Grove

Create or open a named agent from **Agents**. Its note contains live Supertag queries for instructions, memories, and skills, plus its threads. **Agent settings** holds the role, provider, model, assigned apps, and permissions. The built-in `@agent` has its own note and can still handle tasks directly. Today’s automatic review and planning use their existing context. Existing profiles create their agent note on first use. Grove keeps the stable profile ID and existing threads. A handle change keeps the old handle as an alias.

### From a note

Type the request in a child block, then press Enter at the end. To send a pasted or previously saved mention, edit that block and press **Shift+Cmd+Enter**, or choose **Send to @handle** from its context menu. Each saved block can be submitted once this way. Use a new child block for another run.

- `@editor Draft a short announcement` starts a thread.
- **Continue thread** inserts `@editor + ` so you can type the follow-up.
- `@editor /edit Tighten this headline` proposes a replacement for the source block. Review the before and after text, then Apply or Dismiss. Undo restores the original.
- `@editor /app wiki Summarize the checklist` reads the operation saved in **Settings → Apps**. Enable agent reads and assign the app first. A turn can select one app read and receives its bounded text. App writes are unavailable.

### Give an agent a file reference

Drop files onto an outline block or use **Attach files…** from its context
menu. Grove copies the files into the graph, with previews for PNG and JPEG.
Send a Codex mention under the same objective. The send hint counts the
files it will receive. Attach files directly to a particular request or
reply to keep them with that part of the outline.

Codex receives images as images. Grove extracts bounded text from PDFs
with selectable text, DOCX, XLSX, PPTX, and UTF-8 files such as Markdown,
CSV, JSON, and source code. ZIP attachments provide a file list. Coding runs
in a linked checkout also get read-only copies of the selected files,
including binary files. Each request can include up to four attachments.
Images can be up to 8 MB and 16 megapixels, and other files up to 16 MB.

### Hand work to another agent

Mention another named agent under the same objective. Grove starts a
separate provider thread for that agent and collects the objective's
current outline when its run begins. An agent queued behind another can
read that agent's finished reply and the objective's shared attachments.
Private memory commands and one-turn connector and guidance reads stay
with their addressed agent. Turns run in submission order. You decide who
goes next by sending their mention.

### Work on code from an outline

On a regular page, open **More → Link code checkout** and choose the root of a
local Git checkout. The link is local to this computer. Create a top-level
block for each feature, then send a child block such as `@builder Add Teal to
Supertags` with a signed-in Codex agent that has edits enabled. Code runs use
Codex 0.171 or newer and make local edits in the linked checkout. Headless
checks can use tools and dependencies already installed on the computer.

The agent's result appears as one child block. Add another mention beneath
that result to continue with the same agent, or start a new feature in a
sibling block. Use **More → Unlink code checkout** to revoke the folder.

### Complete and reopen an objective

Sending an agent mention adds a checkbox to its parent block. Mentions
inside that objective share its checkbox. Click the checkbox when satisfied
with the work. Grove moves the objective to the bottom of its outline,
leaves a short result and a link, and moves the full branch to a work note.
Existing block links still point to the original content.

Open the work note by clicking the checked box or its link. Send another
mention in the work note, or click its checkbox, to reopen the source
objective. Every round uses the same work note.

For a linked checkout, you can explicitly delegate completion with a final
sentence such as “Mark this done if `go test ./app` passes.” Grove checks the
recorded command and exit status in that checkout.

### Agent Supertags

The agent note shows three independently collapsible queries such as `#memories | Agent = @editor`. The same queries work in any outline. Use `#projects | Status = Active` for a single-word tag or `#[[Reading list]] | Author = [[Asha]]` for a multiword tag. Equality uses the whole field value, ignoring case and surrounding space.

The shared `#memories`, `#instructions`, and `#skills` tables each show an **Agent** field. Press Enter at the end of your agent’s query block to add an original. You can also choose Add from the query’s context menu. You can also tag a block in another note and set its Agent field to the owning agent’s note link. Select the result’s bullet or source name to open the original. External items need approval from the owner’s agent note before a run can use them. Use the result’s context menu to revoke access. Editing approved guidance requires fresh approval. Queries show matching items even while approval is pending.

To read another agent’s approved entries for one turn, type `@research /read #memories | Agent = @editor :: Compare these with the launch brief`. The filter also accepts the owner’s page link, such as `Agent = [[agents/editor]]`. A read includes up to 20 matching approved entries or 6 KB of reference text. Shared instructions and skills arrive as quoted reference material. Use `/skill` to select a skill owned by the agent handling the turn.

### Memory and skills

- `@editor remember that release summaries use bullets` saves the fact in that agent’s Memory. You can open its note, edit entries directly, or undo the change.
- `@editor correct release summaries use bullets -> release summaries use numbered lists` changes an exact matching entry in place.
- `@editor forget release summaries use numbered lists` removes an exact matching leaf entry. Multiple matches require you to choose which one to remove in the agent note.
- `@editor /feedback The previous draft was too wordy` asks for a reusable memory suggestion. Saving or dismissing that suggestion is a separate action.

Each request reads the current Instructions and the first 100 Memory blocks or 12 KB, whichever comes first, in outline order. The Memory heading shows how many fit. Use `/skill Release summary: Draft the intro` to load a named skill's text. Skills supply guidance. The status records the instructions, memory, skill, and app used. Changing memory or instructions starts fresh provider context on the next turn in an existing Grove thread. Other agents and unrelated threads receive their own context. Forgetting changes future requests. Earlier provider transcripts follow their provider’s retention policy.

### Providers

Codex uses the local app-server with the ChatGPT sign-in in **Settings → Agent**. Grove can load the signed-in model list, use the provider default, or take a manually supplied model ID.

For Claude, create a workspace-scoped developer API key in Claude Console. Set it as `GROVE_ANTHROPIC_API_KEY` in the environment that launches Grove, then restart Grove. **Settings → Agent** verifies the key and loads the available models. Claude API usage is billed by Anthropic. This provider continues a thread by sending up to six recent exchanges from its current scope. App reads use Grove’s local Codex connection bridge.

## Board

Open **Board** in the sidebar to see tasks from your notes and journals in
status columns. Switch to **Needs you** for agent results ready for review
and failed runs. Search **All tasks** by title, page, agent handle, or Supertag.
Use **New task** to add an item to Today’s journal, or **Make task** on an
existing outline block.

Select a task to open its editable outline beside the Board. Use the usual
outline keys to add a child block or send an agent mention. **Task settings**
contains assignment, prerequisites, holds, and dispatch controls. Starting from the Board adds an ordinary, attributed
agent request to the outline. You can still ask another agent for a follow-up
directly in the same outline. Queued work waits until the prerequisite tasks
are complete. Grove runs one local agent job at a time.

A finished agent reply stays ready for your review. Complete the objective
when you're satisfied. Grove files its history in a linked work note and
leaves the outcome in the source outline. You can reopen the task from the
Board or send a new mention from its work note.
