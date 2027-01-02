# The laws of Twig

What Twig always does, whatever you write and press. No change goes in, and no
version goes out, while one of these is broken or has no check.

**Your notes**

1. Words you typed are never lost: not by a reload, a failed save, or another program changing the file.
2. Opening or looking at anything never changes a file.
3. An edit changes only the lines it is about.
4. Undo puts back both the screen and the file.
5. What is on screen and what is in the file always agree once saved.

**Tasks**

6. Every open task is in Open tasks exactly once, under the day it is due.
7. Choosing a day puts the task under that day at once, and writes that day.
8. Ticking and then unticking leaves the file as it was.
9. Ticking a repeating task always gives it a later day.

**Habits**

10. A streak ends only on a planned day that was missed, and never today.
11. A rest day or a pause never ends a streak.
12. Days ticked in two places are all kept.

**Using it**

13. Everything that can be pressed can be reached with the keys, and has a name VoiceOver can say.

## What a check can and cannot tell

Each law has a check in `app/`. It makes up many cases at random (notes, habits,
steps, sizes of window, changes by another program), does them in the real app
without its window, and looks for one that breaks the law, in what is drawn and
in the files. What it finds is made as small as it can be.

- It is a search for a case that breaks the law, not a proof that there is none.
  Bend proves such rules for every case there can be; Twig is not written in
  Bend, and a law that holds here held in the cases tried.
- It tries only what its check knows how to do. Something new that a law is about
  has to be added to that check.
- It does not replace using a change in the running app (`tests/use.py`). A law
  says nothing of how a thing looks, or whether it is any good.
- For law 13, the keys must reach each thing, or it must have a key of its own,
  listed by name in the check.

## What the checks allow for now

Cases where Twig does something a law, read to the letter, does not allow. Each
was so before the laws were written, and waits for the owner: the law gets better
words, or Twig changes.

- **Law 4.** Folding is kept in the file and is not a step of undo.
- **Law 6.** A task you tick stays in the list until you leave it.
- **Law 8.** A task that was Doing, Now, Later or Waiting comes back as To do. A
  repeating task ticked on its page has moved on to its next day there and is not
  ticked any more: the Undo in its notice puts it back.
- **Law 10.** With a repeat of some times a week no single day is planned. The
  streak ends with a whole week, Sunday to Saturday, that had too few.

## Changing a law

Anyone may add a law, with its check. Only the owner may loosen or remove one, and
that includes the list above and what a check allows. A change that cannot be made
without that stops, and asks.

A law is one numbered line here, in plain words, and keeps its number. Its check is
a test tagged `law` and named `law 7: ...`, or `law 7, keys: ...` where it has more
than one. `app/laws_tests.blood` says how one is written. `python3 scripts/laws.py`
runs them.
