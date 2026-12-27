---
name: grove
description: Read, search, tag and change the user's notes in Grove, an outliner that keeps plain Markdown outlines in one folder, with the grove command. Use when the user asks about their notes, journal, pages, tasks or supertags (tags with fields), or asks to add, edit, classify, reorganise, rename or delete them.
---

# Grove: reading and changing the user's notes

Grove is an outliner. The user's notes are plain Markdown outlines in one
folder, the graph. The `grove` command reads, searches, tags and changes
them. Grove picks up every change while it is open.

## Find the graph first

    G=$(grove where --plain)         # the folder alone; without --plain, JSON

Every other command takes that folder as its first argument, written `$G`
below.

## Commands

    grove pages $G                   # every page: name, journal or not, file
    grove search $G "words"          # pages and blocks that match
    grove read $G "Page name"        # the page's Markdown
    grove read $G today              # today's journal (or YYYY-MM-DD)
    grove backlinks $G "Page name"   # blocks that link to the page
    grove append $G today "TODO Call [[Sam]]"   # adds one block at the end
    grove write $G "Page name" file.md          # replaces the page (or - for stdin)
    grove rename $G "Old" "New"      # renames and rewrites every link to it; a failure undoes itself
    grove delete $G "Page name"      # moves the file to grove/.recycle
    grove recycled $G                # deleted pages in grove/.recycle, newest first
    grove restore $G <file> [--as <page>] # puts one back under the name it had, or --as one (never over a file)
    grove purge $G <file>|--all [--dry-run] # deletes it (or every one) for good; only ever inside grove/.recycle
    grove favorites $G [add|remove "Page name"]
    grove stats $G                   # counts of pages, blocks and links

Supertags (see below):

    grove tags $G                    # every tag, its fields, how many have it
    grove tagged $G "Blog Post" Status=Draft    # what has the tag (filters optional)
    grove tag $G "Page name" "Blog Post"        # tags the page, with the tag's fields
    grove untag $G "Page name" "Blog Post"
    grove set $G "Page name" Status Published   # sets one of the page's fields
    grove migrate-tags $G > plan.json           # lists pages to move tags onto, writes nothing
    grove migrate-tags $G --apply plan.json     # converts exactly what plan.json lists
    grove tag-icon $G "Blog Post" book-open     # the tag's icon (one of Grove's set), or none
    grove tag-color $G "Blog Post" teal         # the tag's colour, none, or default
    grove rename-option $G "Blog Post" Status Draft Writing   # in the definition and every note
    grove rename-field $G "Blog Post" Status Stage --dry-run  # counts the notes and live queries to rename
    grove rename-field $G "Blog Post" Status Stage            # the definition, every note's line, valid queries (others listed, left)
    grove tag-delete $G "Blog Post" --dry-run   # what deleting the tag would change; writes nothing
    grove tag-delete $G "Blog Post"             # off every page and block, then its definition

Everything prints JSON except `read` (Markdown) and `help`. Errors go to
standard error with a non-zero exit status.

## The format

- Every line of an outline is a block: `- ` then its text. A child block is
  indented one tab more than its parent.
- A block may have hidden bookkeeping lines after it, indented like its
  text: `  id:: 6a1f…`. Never change or remove an `id::`: other blocks point
  at it.
- Links: `[[Page name]]`, `#tag`, `#[[two words]]`. A link to a page that does
  not exist yet is fine; the page appears once something links to it.
- A block reference is `((uuid))`: the text of the block with that `id::`.
- Tasks start with `TODO`, `DOING`, `DONE` or `CANCELED`; a priority follows
  as `[#A]`: `- TODO [#A] Order the seeds`.
- An open task with a `Due: 2026-12-05` child (or a journal link such as
  `Due: [[Dec 5th, 2026]]`) shows on Today from that day, tagged or not. Don't write an Action Item block or
  tag for it: Grove gathers these itself.
- Headings are `- ## Heading`. Bold `**x**`, italic `*x*`, code `` `x` ``,
  strikethrough `~~x~~`, highlight `==x==`.
- Journal days live in `journals/YYYY_MM_DD.md`; other pages in
  `pages/<name>.md`.

## Supertags: how pages and blocks are classified

A supertag is a tag with fields. Classify with supertags, never with
`type::` or other `key:: value` properties.

- A tag's fields are defined on the tag's page, in a block marked
  `supertag-template:: true` with one `Name: default` child per field.
  `grove tags` lists them, each with its `type` and, for a choice or
  multi-select, its `options`. Its other children are starter content:
  `grove tag` copies them into the page (leaving out any already there) and
  `untag` leaves them.
- A field may have a type, written under its line in the definition:

      - Supertag fields
        supertag-template:: true
      	- Status: Draft
      		- type: choice
      		- options: Draft, In review, Published
      	- Published:
      		- type: date

  Types: `text` (no type line: what every field was before), `number`,
  `choice` (single select: one option; options separated by commas, and
  an option holds no `,` or `|`), `multi-select` (any of the options,
  written `Topic: AI, Personal`), `date` (`2026-12-05`, or a journal link
  such as `[[Dec 5th, 2026]]`), `checkbox` (`Yes` or `No`), `url`
  (`https://example.com` or `example.com/page`) and `email`. A type line
  may also say `string`, `select` or `single select`; Grove writes the
  words above.
  `grove set` refuses a value that does not fit, saying what the field
  takes, and writes a choice or multi-select as its options are spelled.
  A value already in a note that does not fit stays as it is: report it,
  don't fix it unasked. `grove tagged` filters match a choice, box,
  number or day however it is written (`Status=draft` finds
  `Status: Draft`), and a multi-select that has the option asked for
  (`Topic=AI` finds `Topic: AI, Personal`).
- A `reference` field takes what has one type, named on a second line:

      	- Author:
      		- type: reference
      		- from: Person

  Its values are links: `[[Page name]]` or `((block-id))` of something
  tagged `#Person`. `grove set` given the plain name of a page with that
  tag writes `[[Page name]]`; any other value is written as given. The
  limit only guides: nothing is refused or changed, and a value of another
  type or plain text stays. `grove tagged` filters match the linked page's
  name, or the linked block's text without its tags. To make a new one, `write`
  the page or add the block, `tag` it, then `set` the field. Renaming the
  type updates `from:`; with no `#Person` definition the field is text.
  (An older `type: relation` with `relation-tag: Person` reads the same.)
- A tag's icon is a `supertag-icon:: <name>` line on that same block
  (one of Grove's curated Reicon outline icons; `grove tags` shows it as
  `icon`). Set it with `grove tag-icon`, never by hand; it is not a field.
- A tag's colour is a `supertag-color:: <name>` line there too: blue,
  teal, green, yellow, orange, red, pink, purple, or none (the text
  colour). With no line, a tag takes a colour from its name, always the
  same. `grove tags` shows the colour it is drawn in as `color`; set it
  with `grove tag-color` (`default` takes the line off), never by hand.
- A page carries tags in its header, before its first bullet: a first line
  of only tags, then one `Name: value` line per field, then a blank line:

      #[[Blog Post]] #idea
      Status: Draft
      Published: [[2026-12-01]]

      - The first block of the page

  Use `grove tag` and `grove set` rather than writing these lines by hand.
  Don't repeat the page's title as a block to hang a tag on.
- A page or a block can have several tags with fields. `untag` keeps every
  field line: those no other tag defines stay as text, below those one
  does, and `tag` makes them fields again, values and all. A new field
  line may go above a `Name: value` line that no tag defines.
- A block carries a tag in its text, its fields as children. A field its
  tags define that it has no line for is just empty; Grove shows it, and
  writes the line when it is filled:

      - Draft the launch note #[[Blog Post]]
      	- Status: Draft

- A `Name: value` line is a field only if a tag on its page or block
  defines that name; otherwise it is ordinary text. A page's header ends
  at its first line that is not a tag line or such a field: a code fence
  or prose there, and everything after it, is the page's own text.
  `grove set` writes only fields a tag of the page defines (or an existing
  property), never `id`, `collapsed` or other bookkeeping, and refuses a
  name or value that would not read back as the same field. It also
  refuses to write a new field line straight onto text (add a blank line
  under the header first), and `untag` refuses when removing the tag
  line would turn the next line into a property such as `id::`.
- Adding a tag that defines a field `X` makes an existing header line
  `X: …` on that page the tag's field: that is the rule. `grove tag`
  lists such lines as `became_fields`; tell the user.
- grove writes only inside the graph folder: a page, or its backups,
  reached through a symbolic link that leads out of it is refused, and
  `migrate-tags` leaves linked page files alone.
- A live query is a block of its own: `#[[Blog Post]] | Status = Draft`.
  A value with a pipe in it is quoted: `#Note | Topic = "A | B"`.
  Grove shows what matches under it; nothing is written. It may end with
  `| sort Field asc` (or `desc`) and `| group Field`, each naming a field
  the tag defines (any other shows as the query's error):
  `#[[Blog Post]] | Status = Draft | sort Published desc | group Author`.
- Older pages may still start with `key:: value` properties. Grove shows
  them as fields of the same name; leave them as they are unless asked.

## Working with the user's notes

- Read a page before changing it, and keep everything you were not asked to
  change exactly as it was, including properties and indentation.
- To add something, prefer `append`: it adds one line and touches nothing
  else. To change a page, read it, make the whole new text from what you
  just read, and `write` it at once; never write from an old or partial read.
- `write`, `tag`, `untag` and `set` keep the page as it was in
  `grove/bak/<file>/<time>.md` and print that path as `backup`; `rename`
  and `migrate-tags --apply` do the same for every file they rewrite. Tell
  the user where, if they may want it back.
- Run `migrate-tags` without `--apply` first, save its output and show the
  user its list; when they agree, pass that saved list to `--apply`. Only
  pages in it are converted, and only if unchanged since; the result lists
  every page as converted (with its backup), skipped (with why), failed or
  untouched, even when it stops early.
- Pages whose name has a `/` live in files with `___`; either spelling
  finds the same page, and the output gives its real name.
- If Grove is open with unsaved typing on the page you write, their typing
  wins and your version goes to `grove/bak`. Read the page back after
  writing to check.
- `tag-delete` takes the tag off every page and block (its field lines
  stay as text; `--remove-fields` removes the fields only it defined),
  then deletes its definition: the tag's page goes to `grove/.recycle`
  when that is all it holds. Run it with `--dry-run` first and show the
  user the numbers. It stops at a file that changed since it was read
  and lists what it did and did not change.
- Delete or rename only when the user asks. `delete` keeps the file in
  `grove/.recycle`, from where it can be put back.
- Say which pages you changed.
