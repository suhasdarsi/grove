# Today's catch-up (draft)

Draft for Orbit to fold into DESIGN.md. Code: `app/daily_catchup.go`.

## What it is

A short, collapsible outline section at the top of **today's** journal page.
It lists what needs Suhas today. The day's own outline sits below it,
unchanged. It is drawn from data Grove already holds. It makes no model or
network call and writes nothing to Markdown.

## Shape

- An outline parent, **Catch up**, in body 15/24 at weight 600, followed by
  a caption count: "3 need you · 7 in all", or just "7" when nothing needs you.
- The section sits in a quiet frame (1px `divider` border, radius 8, no fill)
  so it reads as generated rather than typed. Its bullets and arrow line up
  with the outline's columns.
- Child rows are ordinary outline rows:
  - bullet, then the task's own checkbox
  - **lead-in:** in weight 600, then the title in `text`, then one line of
    detail in UI 13 `text2`
  - the guide line is the outline's own (1px `divider` at 40%)
- At most 5 rows, then a quiet "N more on Board" link in `link` at 500.
- Collapsing uses the parent's arrow, as anywhere in the outline: a chevron
  on hover or when collapsed, and a ringed bullet when collapsed. Collapsed
  state lasts for the session only.
- Empty state: one line, "Nothing needs you today", in UI `text2`, with no
  frame.
- Past days and zoomed views show nothing.

## Ranking (one list)

1. **Run failed**: Board status colour (`canceledText`). Detail: the error.
2. **Ready for review**: `doing`. Detail: the agent's latest line, or else
   the page name.
3. **Overdue**, then **Due today**: ink `text`. These are open tasks from
   Today's carried list, in its existing priority and due order. Detail:
   the page name.
4. **Done**: agent work that was delivered, has a work summary, and has not
   been dismissed or opened this session. Detail: the summary line.

A block appears at most once. Lead-ins reuse the Board's status words, so
there is one vocabulary. "Overdue" and "Due today" are date phrases and are
deliberately not red, so that red still means a failed run.

## Behaviour

- Checkbox: completes the real task (or objective), the same as a carried
  row.
- Clicking or pressing Enter on the text opens the real block, zoomed, and
  marks it opened (the Board's `read` map).
- Reply or delegate: from the zoomed block, Enter adds a child where
  `@handle …` is typed. There is no inline composer.
- "N more on Board" opens the Board on **Needs you** when any hidden row is
  there. Otherwise it opens **All tasks**.

## Accessibility

- The head is a disclosure ("Catch up", expanded or collapsed) and toggles
  with Enter or Space.
- Rows are links labelled "lead: title", and the frame is a group.
- Every colour is an existing token already checked for AA in DESIGN 0.13
  and 0.14. No new colours were added.

## Not in this version

- "Finished since you last opened Today". This needs a stored timestamp,
  which is a data-format change.
- Persisting the collapsed state, which is a settings change.
- Typing a reply inline under a catch-up row, which is an editor change.
- Waiting and On hold rows: these wait on others or were parked by Suhas.
