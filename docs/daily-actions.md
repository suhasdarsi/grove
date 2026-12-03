# Daily actions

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
