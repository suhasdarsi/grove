# DESIGN.md draft: Board, objectives and agent turns

Drafted by Lens on branch `ui-cleanup` (2026-12-01), for the owner of
DESIGN.md to merge. It describes what the code on this branch draws. Where it
differs from an earlier section, this draft is meant to win, as section 0
revisions do.

## Board

### Reference

The Board layout comes from the **Dream inbox, frame at 0.34s**: a flat,
ranked inbox list. The empty-state frame of the same recording is a
secondary reference, used only for the empty Needs you state.

What we took from it:

- **Flat rows on the page surface.** There are no cards and no lane
  backgrounds. Rows are 40pt tall and split by a hairline `divider`, with a
  `hover` wash and radius 6 on hover.
- **An unread dot.** It is a 6pt `accent` dot at the start of a row the
  person has not opened yet. Opening the task clears it.
- **The source first.** It is UI 13 in `text/secondary` and 150pt wide. It
  is hidden below 760pt of Board width.
- **A bold title, then a muted preview on the same line.** The title is UI
  at 600 in `text/primary`. The preview is `text/secondary`: the task's
  reason, or else the first line of the agent's latest reply.
- **A right-aligned trailing column** holding the status word in its status
  colour.
- **Tabs with counts.** "Needs you" and "All tasks" are UI 13, 600 when
  active, with a 2pt `accent` underline. Counts are plain caption numbers
  in `text/secondary`, not pills.
- **A quiet outlined button at top right.** "New task" has a 1pt `taskRim`
  outline, radius 6 and a plus icon. Nothing on the Board is a solid
  primary button.
- **Filters at the right end of the tab row.** There is a pill search
  ("Find tasks", 180pt, radius 14) and menu buttons: All pages (only with
  more than one source), All statuses and All agents. They show on All
  tasks only. While the task pane is open they move to their own line under
  the tabs, so they never run past the Board's edge.

What we left out on purpose:

- Dream's fonts, colours, icons and illustration. The Board uses Grove's
  Paper Mono, the Stone and Graphite tokens (0.13), and Grove's own icons.
- The priority bars and timestamps from the reference rows. Grove tasks have
  neither as a first-class field.
- The reference's single list for everything. **All tasks keeps the four
  lanes** (To do, In progress, Needs attention, Done). Each lane is at least
  216pt wide. A narrow Board scrolls the lanes sideways instead of squeezing
  the cards.

### Structure

- **The Board opens on Needs you.** It lists the tasks waiting on the
  person, Run failed first and then Ready for review. When the list is empty
  it says "Nothing needs you" and shows the one-line new-task row.
- **New task is a single line.** It is a hairline row with a plus icon and
  the placeholder "New task — type a title and press Enter". Enter creates
  the task, switches to All tasks and selects it. Escape cancels.
- **The task pane header**, from left to right:
  - a caption reading `<status> · from <page>` (up to 2 lines);
  - a `···` menu with Open in outline, Open work note, a separator, and a
    Task settings toggle;
  - one `×` labelled "Close task details". There is no second Close
    sidebar above it (see Conflicts).
- **Under the header**, one solid primary action fits the state: Complete
  task, Reopen task or Release claim. There is only one.
- **Task settings** is a compact bordered section (radius 6) behind the
  `···` toggle. It holds the Agent assignee menu, Start or Queue, and the
  hold and cancel controls. Their reasons are optional.

### One status vocabulary

The Board and its pane use these words, defined in one place
(`board_status.go`), and no others:

To do · Queued · Waiting · Running · In progress · On hold · Ready for
review · Run failed · Done · Canceled

Colours:

- Run failed uses `canceledText`.
- Ready for review, In progress and On hold use `doing`.
- Done uses `tag`.
- The rest use `text/secondary`.

The pane, the cards, the inbox rows and the status filter all use the same
word for the same state.

## Objectives

- **A completed objective's outcome** is a sentence followed by a link to
  its work note: "Completed. Add Teal to Supertags — Work". At rest the link
  draws without `[[ ]]`, the way a property value does (section 4). The
  saved Markdown keeps `[[…]]`, and the brackets show while the line is
  being edited.
- **Work notes** (pages whose first block carries `grove-work-origin`) are
  left out of the sidebar's All pages list. They stay reachable from:
  - the objective's checked box ("Open completed work");
  - the task pane's `···` → Open work note;
  - the link itself;
  - search.

## Agent turns

- **The request** reads as the person wrote it: an `@handle` in `link` at
  500, then the text. There is no "To" label.
- **The reply** starts with `@handle:` in `link` at 500, then the reply.
  There is no "Reply ·" label.
- **The status row** is led by the handle, as in `@builder · Running`. The
  state is in `text/secondary`, and an error is appended after ` — `.
- **Usage moves to a tooltip.** "Used: …" no longer shows inline. It is the
  tooltip of the status row and of the reply it belongs to.
- **A finished turn shows no status row.** When the status is Ready with no
  error and no children, the row is hidden at render time. The saved
  `Grove status: Ready` line is unchanged.
- **Enter that sends a mention** keeps the caret in the request. It does
  not leave an empty bullet under the request.
- **The memory receipt caption** is just the message, without the
  "Grove status:" prefix.

## Supertag colours

- **Six named colours**, in this order: teal, blue, purple, rose, amber and
  slate. Each has a light pair and a dark pair (text on fill), all at 6:1 or
  better:

  | Name | Light text / fill | Dark text / fill |
  |---|---|---|
  | teal | `#005C56` / `#CEE8E4` | `#65DCD0` / `#193D3B` |
  | blue | `#1A4F8B` / `#D6E3F3` | `#8DB8EE` / `#1C2E45` |
  | purple | `#5B3A8C` / `#E4DCF0` | `#C3A8EE` / `#2E2440` |
  | rose | `#8C2341` / `#F3D9E0` | `#F09AB2` / `#42202B` |
  | amber | `#6B4500` / `#F2E2C2` | `#E8B862` / `#3D2E12` |
  | slate | `#3F4650` / `#DDE0E4` | `#B7BEC8` / `#2C3036` |

- **The picker** is the same row of buttons in the definition pane: Default
  followed by the six names. It wraps when narrow.
- **Storage** is unchanged: `supertag-color:: <name>`. An unknown name reads
  as Default.

## Conflicts with the current DESIGN.md (not changed in code)

- **5 and 0.12, the right sidebar.** These sections ask for a fixed "Close
  sidebar" above every pane stack, plus an `×` per entry. The Board task
  pane now has only the entry's `×`, following the brief's "one close". The
  rest of the right sidebar still follows 5. Section 5 needs a sentence
  exempting the Board task pane, or the pane needs the bar back.
- **0.12, four sizes.** The type table says Caption is `text/tertiary`, but
  0.13 says no word may use `text/tertiary`. The code follows 0.13 and
  draws captions in `text/secondary`. The 0.12 table should say so.
- **3, links.** Section 3 says `[[links]]` show dimmed brackets at rest.
  The outcome line under a completed objective is now the one exception.
- **Board cards.** No section describes the All tasks cards yet: the title,
  the source, the status chip and the assignee. This draft covers only
  their status words.
