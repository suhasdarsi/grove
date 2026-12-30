# Carried tasks

Open Journals or today's journal page. An open task from another page appears
under an **Action Item** heading when its due date is today or has passed, or
when it was captured today. A task in a journal counts as captured on that
day. Tasks written in Today stay in place.

The heading and the carried tasks are a view. Twig writes nothing to today's
file to show them. Their checkbox changes the original task and supports
Undo. Click a carried row or its bullet to edit the task in the focused
outline. Fold the list with the heading's arrow. **Settings › General › Show
due tasks on Today** turns it off. Today uses the computer's local date.

Type `/due` in a task and pick a day in the calendar; the same changes a date
already there, and Clear or Delete removes it. The date is a child bullet you
can also write yourself: `Due:` takes the ISO form YYYY-MM-DD, which is what
the calendar saves, or a journal link such as `[[Dec 5th, 2026]]`. For example:

    - TODO Draft the meeting agenda
      - Due: 2026-12-03

TODO, DOING, NOW, LATER and WAITING are open. DONE and CANCELED stop
carryover. A task with only a capture date shows on that day; add a due date
to carry it forward while it is overdue. A `Captured: YYYY-MM-DD` child sets
the capture date by hand.

Older versions had a built-in **Action Item** tag. Tasks that carry it keep
working: their `Due`, `Captured` and `Source` lines still read as fields, and
an `[[Action Item]]` block already written in a journal stays as it is.
