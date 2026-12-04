# Grove: reading and changing the user's notes

Grove is an outliner. The user's notes are plain Markdown files in one
folder, the graph, in the format Logseq uses. The `grove` command reads,
searches and changes them. Grove picks up every change while it is open.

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
    grove rename $G "Old" "New"      # renames and rewrites every link to it
    grove delete $G "Page name"      # moves the file to logseq/.recycle
    grove stats $G                   # counts of pages, blocks and links

Everything prints JSON except `read` (Markdown) and `help`. Errors go to
standard error with a non-zero exit status.

## The format

- Every line of an outline is a block: `- ` then its text. A child block is
  indented one tab more than its parent.
- A page may start with properties, one per line: `type:: [[Project]]`.
  A block's properties go on the lines after it, indented like its text:
  `  id:: 6a1f…`. Never change or remove an `id::`: other blocks point at it.
- Links: `[[Page name]]`, `#tag`, `#[[two words]]`. A link to a page that does
  not exist yet is fine; the page appears once something links to it.
- A block reference is `((uuid))`: the text of the block with that `id::`.
- Tasks start with `TODO`, `DOING`, `DONE` or `CANCELED`; a priority follows
  as `[#A]`: `- TODO [#A] Order the seeds`.
- Headings are `- ## Heading`. Bold `**x**`, italic `*x*`, code `` `x` ``,
  strikethrough `~~x~~`, highlight `==x==`.
- Journal days live in `journals/YYYY_MM_DD.md`; other pages in
  `pages/<name>.md`.

## Working with the user's notes

- Read a page before changing it, and keep everything you were not asked to
  change exactly as it was, including properties and indentation.
- To add something, prefer `append`: it adds one line and touches nothing
  else. To change a page, read it, make the whole new text from what you
  just read, and `write` it at once; never write from an old or partial read.
- `write` keeps the page as it was in `logseq/bak/<file>/<time>.md` and
  prints that path as `backup`; `rename` does the same for every file it
  rewrites (`backups`). Tell the user where, if they may want it back.
- If Grove is open with unsaved typing on the page you write, their typing
  wins and your version goes to `logseq/bak`. Read the page back after
  writing to check.
- Delete or rename only when the user asks. `delete` keeps the file in
  `logseq/.recycle`, from where it can be put back.
- Say which pages you changed.
