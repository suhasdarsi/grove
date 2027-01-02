# Changelog

All notable changes to Grove are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/).

## [0.39.2] - 2027-01-02

Twig has laws now, rules no version may break, and the faults they found are fixed.

### Added

- `LAWS.md`: thirteen rules no version of Twig may break, in plain words, such as
  "Undo puts back both the screen and the file". Each is tried with thousands of
  cases made up at random before a change goes in, and with many more before a
  release.

### Fixed

- When another program changed a page Twig was saving, Habits, Open tasks and the
  counts of tags show what it changed at once, not only after your next edit.
- The find bar no longer goes away while the keys are in the right sidebar, and
  Tab comes back to it.
- Going back to Find or Replace with Tab or a click shows the words that are in
  it, not an empty line.
- Taking the tick off a task that was Doing, Now, Later or Waiting makes it that
  again, where it used to become To do.
- After Undo in a notice is pressed with the pointer, the keys go back to what
  they were on, such as the task in Open tasks.
- "Click to start writing" comes back when a page is down to one empty block
  again, and goes when it is not.
- When another program changes a page with several lines that read the same while
  you write in one of them, what you type stays in that one. Where the page no
  longer says which it was, the writing stops, with what you typed kept, where
  Twig used to guess.
- When you delete a block and move another that reads much the same into its
  place, what another program did to the deleted one no longer lands on it.
- A new first line under a block goes in as far as the lines after it, which are
  left as they were, in a file that mixes two and four spaces.

## [0.39.1] - 2027-01-02

A task given another day in Open tasks goes to that day.

### Changed

- A task given another day in Open tasks goes to that day at once, in a short
  move, and stays chosen. Where that is out of sight the list stays as it is and
  a notice says "Moved to January 9", with Undo. ⌘Z puts it back in its old
  place. A ticked task still stays until you leave the list.
- In Open tasks, pressing a task's day, how late it is or its repeat opens the
  calendar. So does the whole right end of the row, and all of the row left of
  its words ticks it, so a near miss no longer opens the page.

### Fixed

- D or Space on a chosen task that is scrolled out of sight brings it into view
  first.
- Undoing past a day given to a repeating task shows its earlier tick again.
- VoiceOver hears the name of every day in Open tasks, not only Today's.

## [0.39.0] - 2027-01-02

Habits, with the days you did them and how many in a row.

### Added

- **Habits**, in the sidebar (`g h`): what is left today, one press to tick it,
  and how many days in a row. Each habit has a thread of its last days that
  shows what was done, missed, not needed or paused.
- Plan a habit for every day, chosen weekdays, or a number of times a week.
  Only a planned day you missed ends a run; a pause or a rest day does not.
- A habit's own page: its month, where you fill in or clear a past day, its
  last 12 months, and your notes. A habit is an ordinary page with its days in
  plain text under History.
- "I did it yesterday" puts back a run that yesterday ended.
- Today's habits over today's journal. Settings, General, **Show habits on
  Today** turns it off.

### Changed

- The same habit ticked in two places is merged day by day, so no day is lost.

## [0.38.0] - 2027-01-02

Open tasks has a new look, and tasks can repeat.

### Added

- Tasks can repeat: a `Repeat:` line such as `every week`, `every 3 days`,
  `every Mon, Thu` or `every month on the 31st`. Ticking one moves its `Due:` to
  the next day and notes `Last done:`. Ticking again, or Undo, puts back what was
  there. Choose a repeat under the `/due` calendar.
- Change a task's day from Open tasks, with the calendar button on its row or
  the D key. The row stays until you leave the list.
- The `/due` calendar offers Today, Tomorrow, Next week and No date by name.

### Changed

- Open tasks is laid out as days on a thread: today first, with what is late at
  its top, then each later day, then tasks with no date. A narrow window groups
  later days. Waiting tasks come last in their day.
- Ticking a task there is drawn: the box fills and a line runs through the words.
  Settings, Appearance, **Animations** turns that off.

## [0.37.0] - 2027-01-02

The font you choose now covers the whole app, not only your notes.

### Added

- **Interface font** in Settings, Appearance: the font of the sidebar, tabs,
  menus, search, Settings, lists and notices. It is **Same as notes** unless
  you choose one, so changing **Note font** now changes the whole app. To keep
  the interface in Podkova, choose it there.

### Changed

- Page, day and tag titles, and the words in diagrams, are in the note font.
  They were always in Podkova.
- In a font other than Podkova the interface has sizes of its own, so nothing
  is larger than it should be.
- When Podkova is missing, the notice says which part is without it, and says
  nothing when neither part uses it.

### Fixed

- A saved font that Twig does not offer is drawn and shown as the default. It
  stays in the settings file.

## [0.36.0] - 2027-01-01

Twig has a new look, and what you type is never lost when a page changes on
disk.

### Changed

- A new look, light and dark, from the owner's portfolio: violet ink and paper,
  and the Podkova typeface in notes, titles and the interface. Rows are as tall
  as before. Code stays in Paper Mono.
- The note font you chose is kept. If it was System in 0.35.0, notes may now be in
  Podkova: 0.35.0 saved System the same way as never choosing. To go back, open
  Settings, Appearance and set **Note font** to **System (SF Pro)**.
- Links are underlined words in the colour of the text, and one that opens in
  the browser has a small arrow before it.
- Violet is where you are and what is done, orange is under way, and red is only
  failure or care. The "red" tag colour is now a brick red.
- Buttons are pills, search and questions are pinned cards, and a folded block's
  bullet has a clearer ring.
- In a narrow window Open tasks takes two lines a task sooner, as its text is
  larger.

### Added

- While you write, the line from the block up to its top parent lights up, so
  you can see where you are in a deep outline.
- Accented letters such as Ł, ź, č and İ, and Cyrillic, are drawn in Podkova too.
- If one of Podkova's files is missing, Twig says so and uses the system font,
  with its own sizes, bold and italic. Notes set in another font keep it, and
  Podkova is back once Twig is installed again.

### Fixed

- Text typed in a header field, a table cell or a property is never lost when
  the page changes on disk meanwhile. If the value itself changed, Enter writes
  yours over it and Escape keeps the disk's. If its field, block, tag or page
  is gone, your text is kept in `grove/bak`, and Twig says where.
- After a page is read again, a block goes on being edited only if it is surely
  the same block. Otherwise it is closed, with a notice: text not saved yet
  stays on the page, and Undo brings back what was. Undo waits while a value
  that changed on disk is being typed over, and leaving a note or quitting
  saves an open value first.
- Deleting, restoring and renaming work when `pages/` or `journals/` is on
  another drive than the rest of your notes. A page is whole in one place or
  the other at every step, also when Twig is stopped halfway.
- On exFAT and FAT32 drives a name is one page however its accents are written,
  also in Bengali, Hindi and Vietnamese, after the drive was ejected, and for
  pages an older version or another program made. A page macOS lists but can't
  open is named in a notice, and no second one is made beside it.

## [0.35.0] - 2027-01-01

Twig can be a memory your AI agents share, and programs writing at once no
longer lose or misreport anything.

### Changed

- New colours, light and dark: neutral white and near-black, with a
  deep blue caret on light and a bright blue one on dark, in place of the warm
  palette.
- Bullets start on the heading's left edge, and so do the icons of linked and
  unlinked references, so a page reads as one column. Text follows its bullet
  as before, a little further right.
- Long pages open several times faster, and undoing words on one is quicker:
  what is off the screen is laid out when it is scrolled to. A large library
  starts sooner.
- Search in the app finds every word you type, in any order, as
  `twig search --words` does. What has the words just as typed comes first. It
  says how many blocks it found, and shows the rest when asked; it used to stop
  at 20 without a word.
- Search looks in the fields of pages and blocks too, and so does
  `twig search --words`. A page's header counts, so a page is found by its tag.
- Several plain lines pasted into a block become one block each, in one step of
  undo. ⇧⌘V keeps them in one block.

### Added

- Pictures in notes. `![](…)` with a file in the notes folder is drawn in its
  block, fitted to the column, and shows its Markdown while you write there.
  PNG, JPEG, HEIC, TIFF, GIF, WebP, BMP and AVIF.
- Paste a picture or picture files, or drop them between blocks: they are
  copied into the folder's `assets/` and linked, in one step of undo.
- A picture that is missing, too large, damaged or still in iCloud says which in
  its place, and shows once its file is there. One on the web is never loaded:
  it offers to open in the browser.
- Open tasks, in the sidebar, the Go menu and at `g t`: every task not done on
  any page or journal, as overdue, today, later and with no date. Ticking one
  there ticks it on its own page.
- Web links in notes, `[text](https://…)` and bare addresses, open in the
  browser with a click. A `#` inside an address is no longer read as a tag.
- `/due` picks a due date in the calendar, and changes or clears one.
- A shared memory: a folder of its own where Claude Code, Codex and other
  agents save what later sessions need, with `twig remember` and
  `twig recall`. You read and correct it like any notes.
- `twig memory` makes it, checks it, retracts a fact and imports a folder of
  Markdown notes. Facts keep a note's own dates; `--untyped <kind>` also takes
  notes with no type, dated ones as that day's journal. The report names what
  stayed behind, and an import that was stopped is finished by running it
  again, with nothing said twice. A page you deleted or renamed since stays
  so, and the report says it.
- Settings › Agent › Shared memory connects Claude Code and Codex, showing
  what it will add first, and removes it again.
- `twig read --json` gives a page's version and `twig write --if-version`
  refuses to replace a page that changed since.
- `twig search --words` finds the words in any order, and `--limit` shortens
  the answer.
- The window opens where it was closed, at the same size. When its display is
  gone, or it no longer fits, it opens as near to that as it can.
- The menu bar lists every command again, with the key it has now, and greys
  what can't be used where you are.
- **Open page in the right sidebar** is a command again, in the File menu and
  `⌘K`, and can be given a key.
- Resting the pointer on an icon says what it does and its key; on a name
  that is cut off, it shows all of it.
- Twig can be used without a mouse. Tab and ⇧Tab go through the controls of
  the window, F6 and ⇧F6 from one area to the next, and the arrows within a
  list, a table or the blocks; a blue line marks where you are. While you
  write in a block, Tab still indents, and ⌃Tab leaves it. What a key opened
  gives the focus back when it closes.
- A dialog that deletes for good opens on Cancel.
- Twig gives VoiceOver the names, states and places of everything in the
  window, the text you write with its caret, and says what a change did.
  This has not yet been tried with VoiceOver itself.
- A tag's **Colour** and a field's **Type** open beside their menu, by the
  pointer or with → and ←.
- A select field's options are edited one at a time: rename, add, remove,
  colour and reorder them. Renaming one that notes use asks whether to
  change it there too.
- Search results show tags, links, code, tasks and block references as the
  outline does. A long line starts near the words looked for.

### Fixed

- Commands writing at the same moment take turns. Before, one could be told
  it failed although its line was saved, two could each replace the other's
  page, and temporary files were left behind.
- What another program writes to a page you are typing in goes to the blocks
  it was written to, beside your typing. Where the two can't both apply, both
  versions are on the page.
- Settings › Agent says when an old `grove` command was left, and the first
  launch no longer installs the skill where the command could not be.
- What a shortcut press did is shown wherever Settings › Shortcuts is
  scrolled. A key taken from another command names it and can be undone.
- The note fonts are named for what they draw: "Default" and "New York",
  which drew the system font and Charter, are gone. A saved choice looks as
  it did.
- "Restore as…" in Trash keeps the page's name in sight, offers one, and has
  Restore and Cancel buttons.
- Copying to iCloud asks by the folder's name and shows its place as Finder
  does.
- A new journal date format asks first when it would break links.
- The chosen option of a row of choices is easy to see, light and dark.
- Settings says notes folder, journal date format, open on launch and
  animations, and the switch for automatic update checks is in About.
- Deleting or restoring a page, deleting a tag, renaming a field,
  converting tags and changing the journal date format keep undo and redo
  for the pages they did not change. The notice after deleting a page has
  Undo, which puts the page back.
- Page commands act only on the page in view. From All pages, Trash,
  Settings or a tag's screens they no longer reach a page behind it.
- When the notes folder is gone or can't be read, Twig says so and offers to
  try again or choose another folder. It makes and writes nothing until you
  choose. It also says when the settings themselves can't be read.
- A date in any form Twig can read finds that day's page, in search, links,
  the page switcher and the `twig` command, and never makes a second one. A
  page of its own that has a day's name stays, shown as "… (page)", with a
  link to it on the day.
- Today lists its linked references, as the day's own page does.
- Getting started shows the brackets of the link it asks you to type.
- The text around the block you are writing steps back less: all of it now
  has a contrast of at least 4.5:1, light and dark.
- Undo no longer renames a page that is in Trash: it left an empty page of the
  old name.
- Enter after naming a new page puts the cursor in its first block, ready to
  type. Nothing is saved until something is written.
- Open tasks names a journal as the journal itself is named, in the date format
  you chose.
- Twig takes the keyboard from the moment it opens. It ignored every key until
  its window was clicked once.
- Text that comes several letters at once, as automation tools send it, arrives
  whole in titles, search and other one-line boxes. Only the first letter did.
  Accents by dead keys and input methods work there too.
- `twig memory import` tells apart notes of the same path and title in two
  folders. One never imported comes in although the other's page was deleted
  or renamed.

## [0.34.0] - 2026-12-27

Grove is now Twig (formerly Grove, one last time). It has a new name and a
new icon, and everything you had stays: notes, settings, favorites,
shortcuts, tag views, recovery copies and Trash.

### Changed

- The app, its menus and its texts say Twig. Update from inside the app as
  usual; the file stays `Grove.app` on disk, and Finder and the Dock call it
  Twig. New installs get `Twig.app`.
- The `grove` command is now `twig`, and Claude Code's skill is `twig`. If
  you had Grove's installed, the first launch puts Twig's in their place.
  A skill you edited is left as it is, and so is any `twig` command or skill
  that is not ours: Settings › Agent says so.
- A wide table's bar is there whenever the table is wider than its room, not
  only while it moves, and it is heavier and easier to take hold of. Drag it,
  or click beside its thumb to move by a page. With a mouse, hold Shift and
  turn the wheel: each notch moves the table.
- A swipe that goes mostly up and down no longer nudges a table sideways.

### Fixed

- A wide table moves sideways while the sidebar at the right has the keyboard.

## [0.33.1] - 2026-12-26

### Fixed

- Grove no longer closes when you undo in a block with an accented letter, a
  curly quote, an emoji or a script such as Hindi or Bengali. Undo also puts
  the cursor back where it was before the change.
- Grove no longer closes when you use the calendar of a date field that holds
  words, or when the update check reads a garbled checksum file.
- Every other place that remembers a position in text now keeps to whole
  letters.
- The message for a badly written email address says what one needs, where it
  showed a stray placeholder.

## [0.33.0] - 2026-12-26

### Changed

- The block you are writing no longer has a background behind it. The rest of
  the note dims instead, as in iA Writer's focus mode. This is Block focus
  (`⇧⌘P`), now on unless you turn it off.
- A page's tag and fields line up in one column, with plain type icons, a
  fainter "Empty", and field names shown whole where there is room.

### Fixed

- A wide table's scroll bar no longer sits on the line under the headings: it
  is at the foot of the table, while you scroll sideways.
- A web address in a text field is a link again.
- The trail on a tag's page no longer starts with "Tags", which could not be
  clicked.

## [0.32.0] - 2026-12-26

### Changed

- Grove is now written in Blood; the Go version is gone. Your notes,
  settings, shortcuts, favorites and table views carry over, and an installed
  Grove from 0.30.0 on updates to this one from inside the app.
- Grove now needs macOS 13 or later, which the Go builds needed too.

### Removed

- There is no iPhone or iPad build at present.
- The menu bar no longer lists Grove's commands. They are in ⌘K and in
  Settings › Shortcuts, with their keys.
- The window's size and place are not remembered.
- There are no tooltips, the Tab key does not move between controls, and
  screen readers have not been provided for.
- Menus do not nest, a tag field's options are edited as one line, and search
  results show tags, code and block references as plain text.

### Fixed

- Typing on a very long page no longer slows down with its length.

## [0.31.2] - 2026-12-26

### Fixed

- Grove now works with the notes folder on an exFAT or FAT32 drive. On
  exFAT, new pages couldn't be saved and pages couldn't be renamed. On
  FAT32, saving a page reported an error and renaming a linked page could
  destroy a file. These drives have no way to swap two files in one step, so
  a save moves the old file aside and then puts the new one in its place,
  never over another program's. The version before each page's last save is
  kept in `grove/.recycle/replaced` until the page is deleted or renamed.
- Accented and other non-English page names on those drives are listed once,
  match their `[[links]]`, and can be saved, renamed and deleted.
- On FAT32, which dates files only to 2 seconds, a change another program
  made to a page without changing its length is no longer missed.
- Copying a notes folder from or to an exFAT or FAT32 drive leaves macOS's
  `._` files behind, and keeps accented names as you typed them.
- When a rename goes through but another program's save of the old page can't
  be put back, the app now says so and shows the renamed page, instead of
  reporting that it could not rename.

### Known limits on exFAT and FAT32

- A crash or an unplugged drive in the middle of a save can leave the page
  missing or empty. Its old text is then in Settings › Trash. A sync app may
  carry the empty page to other machines. Eject the drive before unplugging
  it.
- A change another program makes in the very instant of a save can be lost,
  and one that keeps both a page's length and its file time is not noticed.

## [0.31.1] - 2026-12-26

### Fixed

- A page rename that fails partway now undoes itself, so you can try again.
  Before, both pages stayed, links were split between them and the next try
  said the page exists already. Each file is put back only if it still holds
  what the rename wrote. If one can't be (another program changed it, or the
  disk refuses), both pages are kept and the message names the files left and
  how they stand. If only another program's save of the old page can't be put
  back, the rename stands and the message names the file holding that save. A
  crash or power cut during a rename is still not undone.
- `grove rename` now renames the page's favorite too, as the app does.
- A page changing on disk no longer sends your typing into a note. With a
  block left open under Search, Find or a menu, a reload gave the block the
  keys back. It now leaves them where they are, closing Search returns them to
  the block as usual, and a block that had them keeps its selection.
- A note zoomed into a block now stays on that block when Grove reads the page
  again after Undo in the sidebar or a rename, instead of keeping the blocks
  from before.

## [0.31.0] - 2026-12-25

### Changed

- Notes are now in the system font; code stays in Paper Mono. If you never
  chose a note font, you get the new one. To go back, open Settings ›
  Appearance and set **Note font** to **Paper Mono**. A font you had chosen
  is kept.
- A calmer page: a narrower column, more space between lines, larger `#`
  and `##` headings with more room above them, and bullets that hang to the
  left so text lines up with the title. All pages uses the same column and
  title size, and names tags in grey.
- A page's empty fields fold into one **N empty fields** row, and field rows
  are shorter.
- A tag's table has no vertical lines and leaves out columns that are empty
  in every row; a button above it shows them. The title column is wider
  where there is room.
- Links to typed pages are underlined only on hover, and the current
  breadcrumb is grey.
- In Journals, fold arrows show on hover; on iPhone and iPad they stay.
- Search shows journal days by the date their titles show.

## [0.30.1] - 2026-12-25

### Fixed

- What you typed could be lost when a page shown below or beside the one
  you were writing in changed on disk (linked references, a task carried
  to Today).
- A block being edited in the right sidebar stays there when its page
  changes on disk, and you are told when a sidebar page is reloaded.
- Undo after a page was removed outside Grove brings back what its file
  held. It no longer writes an older version back over a removed or
  recreated file.
- A rename stops, keeping the old file, if another program removes the new
  one while it runs.
- Grove no longer quits on two favorites that differ only in case, or on a
  `/` list whose `/` has just gone.
- After a change of date format, Recent, Favorites and the sidebar follow
  the journals' new names, and you are told how many pages still link to
  days by their old ones.
- Back to a zoom on a deleted block shows its page, and Back no longer
  leaves you editing a block that is not on screen.
- Choosing the folder already open stops another one still loading.
- The **More** menu can be used from the keyboard.
- `((` no longer links to a block deleted since the list opened.
- With a block chosen, Backspace and Cmd+V work on it after a page listed
  under its references changes or is removed on disk, or after you tick a
  task in the right sidebar. They could write that other page back as an
  empty outline or make Grove quit.
- Cmd+Z no longer empties a file that has only just arrived, or was made
  again, and redo after undoing a removal no longer writes an empty file.
  After Undo brings a removed page back, Cmd+Z goes on to earlier steps.
- A field or property being typed stays open, with its selection, when
  another page changes on disk. An open `@` or `((` list shows that page's
  blocks as they are now, and chooses none if yours cannot be told apart.

## [0.30.0] - 2026-12-24

Grove is smaller: it is an outliner with tags, and several features are
gone (see Removed). Updating rewrites none of your notes.

### Added

- **Several types** on one page or block. **+ Add type** under a page's
  title also offers **New type…**.
- **From type** fields take things of one type (say `Author`, from
  `Person`): the editor lists those pages and blocks, and can make a new
  one. Anything else you write stays.
- A field that is defined but not yet written shows as an empty row, and
  its line is written only when you fill it.
- **Starter content**: what else a type's definition holds is copied in
  when the type is added. **Edit starter content** in the definition
  opens it.
- Type `>` on an empty child of a typed block to pick or add a field.
- `@` picks a page or a tagged block. `[[`, `((` and `@` now work in
  field editors too.
- A zoomed block lists its linked references, and links in fields count
  as references.
- **Colour** menu for a tag, in the sidebar and on its page.
- **Show due tasks on Today** switch in Settings › General.

### Changed

- Today's carried tasks show under an Action Item heading without being
  written into today's file. Ticking one still changes the task on its
  own page.
- A tagged block opens, folds and zooms like any other block, with its
  fields as rows.
- A click on a link in a field or table cell follows it; a click beside
  it edits.
- Typing a type's `#tag` tags the block like any other tag.
- A link or search result for a page that holds only a type's definition
  opens the type's table.
- The sidebar is the same at every width, and Untagged is now a filter on
  All pages.
- `grove tag` copies a type's starter content into the page.

### Removed

- **The organizer**: Organize now, automatic organization, Review,
  Activity and the "Added to #…" panel. Pages it made are ordinary notes
  and stay. Its own data outside the notes folder is left on disk, unread.
- **The wide-window sidebar**: Search, Ask Grove, Review and the People,
  Companies, Projects, Topics, References, Tasks and Ideas shortcuts.
  Those tags are still in the sidebar's tag list.
- **Ask Claude**, the chat panel. Settings › Agent still installs the
  `grove` command and its skill.
- **Publish to web**, with local preview and folder export. A site you
  already published stays online: delete its Worker in Cloudflare to take
  it down.
- **Relations and rollups**, including reverse columns. A relation that
  names its related tag is now a From type field with the same links; a
  relation that names none, and every rollup, reads as text.
- **Cards view**. A tag's page is a table; a saved sort and grouping are
  kept.
- **Themes and palettes**: Moon haze, Ink, Reading and the six palettes.
  Classic stays, with System, Light and Dark.
- **Type options** other than the note font and text size: interface font
  and size, page title size, code font, text weight and the Paper Mono
  options such as ligatures and slashed zero.
- **The tags directory** and the popup that asked for a type when you
  made a new link.
- **The tag icon picker**. Icons already set still show, and
  `grove tag-icon` still sets them.
- **The Backups card** in Settings. Backups are still kept in `grove/bak`.
- **Action Item as a built-in tag**. It is an ordinary tag now; `Due:`
  and `Captured:` lines still bring tasks to Today.

Your notes are kept as they are, including the lines these features wrote.
An old settings file still loads. Settings for removed features are
ignored, and are dropped the next time Grove saves its settings.

### Fixed

- A due date picked from the calendar now carries its task to Today.

## [0.29.3] - 2026-12-17

### Changed

- Automatic organizing waits for a 15-second pause in your writing, not
  for the caret to leave the page.

### Fixed

- A save during an organizer run stops it only when the text the run
  reads has changed.
- "This page changed during organization" appears only for a run you
  started with Organize now; an automatic run whose page changed tries
  again after the pause.

## [0.29.2] - 2026-12-16

### Changed

- Grove follows a change of time zone without a restart.
- Converting page tags says why the window waits before it starts.
- Menu commands work on blocks chosen in the sidebar.

### Fixed

- Shift+clicking a link inside the sidebar no longer crashes Grove.
- Cmd+K opens the palette over a full-window chat or organizer.
- Text typed across midnight is kept; the journal moves to today once
  nothing is being edited, and never leaves another screen to do so.
- Attaching a page to Claude never sends its private blocks, and a page
  marked private is not sent; private pages stay out of the organizer's
  list of names, and lose their organized facts however they became
  private, including while Grove was closed.
- Organized facts follow a renamed page and go with a deleted one; a
  page linked to a disk that is away keeps them.
- A sidebar entry, or a property being edited, never moves to another
  block when its file changes on disk; an edit that can't be kept says
  so instead of overwriting.
- A page removed on disk closes its sidebar entries; a deleted page
  opened again says it was deleted and leaves Recent.
- Block commands never act on a block hidden behind the palette or
  Find.
- Undoing a failed copy of a notes folder stays inside it.
- A stopped or failed chat turn gives back the question; a timeout says
  so.
- Smaller fixes to card quotes and titles, Mermaid previews, palette
  spacing and organizer undo.

## [0.29.1] - 2026-12-15

### Changed

- Opening a notes folder no longer freezes the window; a slow one says
  "Still opening …" and can be left for another.
- Two copies of Grove running at once keep each other's settings
  instead of overwriting them.
- Renaming a field updates rollups on other tags that read it; renaming
  or deleting a tag updates the relations that point at it.
- Opening a shared folder names every file still to download at once.

### Fixed

- The caret keeps its place moving up and down across blocks of mixed
  sizes and scripts.
- Every backup an action keeps is named in its notice.
- Trash asks for a new name when a file can't be restored under its own.
- A notes folder that is gone at launch is never silently made anew.
- Enter on a zoomed-in page's title, and inside a code block, does what
  it should; Find unfolds to show a match; a private block is never
  sent to be organized.
- A page whose name is too long for a file, an unreadable file, or two
  files for one page name no longer block renames or saves; quitting
  keeps such a page's text in a recovery folder.
- A missing pages folder (renamed, unmounted) no longer blanks every
  page.
- Pages with very long names can be deleted and restored.
- A failed copy to iCloud removes what it wrote, so the folder can be
  used again.
- Tags in scripts with combining marks (Devanagari, accents) are read
  whole; `[[ Foo ]]` links to Foo.
- Removing the option that is a field's default clears the default;
  blank checkboxes count as unchecked; the Action Item tag can't be
  deleted; undoing a field delete brings back the table's sort and
  group.
- A settings save that fails stays shown in Settings until one works.
- Update checks resume after the clock is set back, a release still
  being published no longer reads as "up to date", and downloads cut
  short by quitting are cleaned up.

## [0.29.0] - 2026-12-15

### Added

- **Cancel download** in Settings › Updates stops an update download
  that stalls; the update stays on offer.

### Changed

- Saving no longer loses a change another program writes to the same
  note at the same moment: on Mac (and Linux) disks Grove swaps its
  new version in and puts theirs back if it changed, instead of only
  checking just before writing.
- Renaming a page moves its old file into `grove/.recycle/renamed`
  instead of deleting it, so an editor still writing to it loses
  nothing. Copies there are removed after 7 days; Trash does not list
  them.
- While an update is on offer, Grove keeps checking twice a day, so a
  newer release replaces it; the offer stays on show during a check and
  after a check that fails.

### Fixed

- A save that keeps failing (a read-only file, a full or unplugged
  disk) no longer keeps Grove open for good: closing again within
  10 seconds keeps the unsaved pages in a recovery folder, named at the
  next launch. Logging out or restarting the Mac does the same.
- Quitting while an update installs asks you to wait; quitting again
  goes anyway.
- Text typed in the moment a page's file is changed or removed on disk
  is kept.
- A double click on **Delete page** no longer deletes the page; the
  second, separate click does.
- A page with a very long name can be saved and renamed.
- Editing a value on a block that was deleted meanwhile, or picking a
  block that was deleted since the list opened, now says so.
- If Grove cannot restart into an installed update, it says so.

## [0.28.0] - 2026-12-13

### Changed

- Large notes folders open faster and use less memory: opening 100,000
  blocks takes about 64 ms instead of 116 ms, and the loaded folder uses
  about 79 MiB instead of 97 MiB. Backlinks and Today's task scan are
  faster too.

### Fixed

- Cmd+Z while editing a block undoes the last change (a move, split or
  indent), not only the typing. In Search, Find in Page, Settings and
  other text fields, Undo and Redo act on that field and leave the note
  alone. Undo and Redo are greyed out when there is nothing to take back.
- In Settings › Trash, the arrow keys, Enter and Delete work even if a
  block was being edited when Settings opened.
- A deleted or changed note no longer keeps its old text in memory.

## [0.27.1] - 2026-12-13

### Fixed

- Search finds new journal entries before autosave. Press Enter to open the matching bullet.
- Filter tables and cards by property values, including dates and linked notes.
- Correct blank or duplicate titles without losing your draft.
- Today has tighter bullet spacing. Review and Activity have simpler layouts, inline undo and readable journal dates.
- Empty cells stay quiet until you interact with them. Switching between tables and cards keeps the toolbar in place.
- Improved spacing in Settings, Trash and chat.

## [0.27.0] - 2026-12-13

### Added

- Capture thoughts in Today. The writing area stays clear of backlinks, which remain available on the individual day page.
- Organize a note with Claude Code and see where each thought went. Open a destination, resolve uncertain names in Review, or undo recent changes in Activity.
- Browse People, Companies, Projects, Topics, References, Tasks and Ideas through existing tag tables. Generated Markdown notes link back to the source.
- Automatic organization is off by default. Enable **Organize edited notes** in Settings → Agent to send edited pages and known names to Claude Code after a pause. Usage may be billed.

### Changed

- Updated the Mac icon, sidebar, and Today layout. Colored outline icons identify objects and the organization panel follows the surrounding theme.

## [0.26.0] - 2026-12-13

### Added

- Ask Claude from the page header or Settings → Agent. Grove talks directly to the installed Claude Code CLI. Sign in with `claude auth login` in Terminal.
- Attach a page, stream replies, choose a model and effort, and continue a conversation beside your notes. The chat has no file or shell tools. Check the displayed account before sending. An API key can incur metered charges.
- Assign a configured object type to an existing linked note from its page header.

## [0.25.1] - 2026-12-12

### Changed

- Sidebar entries now have larger labels, matching icon tiles and more space between rows.
- Note properties show their field types beside the labels, with more room between fields.
- Linked and unlinked references have larger headings and distinct icons.

## [0.25.0] - 2026-12-12

### Added

- Create a tagged note directly from a configured tag's New button.
- Hover over crowded relation cells to preview linked notes. Click the
  overflow count to open any of them. Multi-select previews retain their colors.
- Typed note links and tags share tinted icons across outlines, backlinks,
  search results and navigation.

### Changed

- Tag pages open in Table by default and keep saved views. Table and Cards
  share a toolbar with sorting, grouping and filtering.
- Themes brings presets, light and dark palettes and the note preview together.
- The Mac app icon uses a dedicated icon set with transparent margins.

### Fixed

- Moving between table rows clears the previous highlight immediately.
  Hovering no longer shifts values, and Add field stays visible while scrolling.

## [0.24.0] - 2026-12-12

### Added

- Relation properties link pages and blocks using existing Markdown references.
  Search by name, create a linked page, restrict results to a tag, or limit
  the field to one link.
- Optional reverse links show which notes point to a tagged page or block.
  Edit the original relation to update this read-only view.
- Rollup properties count linked notes, show related values, sum or average
  numbers, find the earliest or latest date, and count unchecked boxes.

## [0.23.9] - 2026-12-12

### Changed

- Single select and Multi-select options now get automatic colors. Right-click
  an option and choose Color to customize it. Colors follow renamed options.
- Sidebar context menus now follow the active Grove theme.
- Date fields show a calendar on hover or focus. Checkboxes and links have
  larger touch targets on mobile.

### Fixed

- Outdated Multi-select options no longer hide colors on valid selections.
- Changing a tag icon returns focus to the note you were editing.

## [0.23.8] - 2026-12-12

### Changed

- The main and Settings sidebars now use 28-point rows on desktop, with
  tighter icon spacing and smaller gaps between sections. Touch targets
  remain at least 44 points tall on iOS.

## [0.23.7] - 2026-12-12

### Changed

- Cards share the toolbar width and expand to five columns on large displays.
  Lists and Settings have more room while notes retain their reading width.
- A new Grove icon combines three leaves with folded book pages.

## [0.23.6] - 2026-12-12

### Changed

- More offers actions for the current page or collection. Phones can go
  forward from this menu, which scrolls on short screens.
- Page and zoomed block properties use the same date and choice controls as
  tables. Cards, queries and editors read the same field definitions.
- Simplified Appearance controls and unified filters in Tags, Shortcuts and
  Publish. Clearing a selection returns to browsing. Live removals still
  require review.
- Enlarged touch targets in lists, tables, menus and Settings.

## [0.23.5] - 2026-12-12

### Changed

- Tables and cards share property formatting. When a select column needs
  manual options, Grove explains why and leaves note values untouched.

## [0.23.4] - 2026-12-12

### Changed

- Soft backgrounds and spacing group cards, table headings and settings.
  Removed decorative lines from navigation, search, menus and references.

## [0.23.3] - 2026-12-12

### Changed

- Sidebar and Settings selections use a neutral background with roomier rows.
- Cards separate the preview from field values and align text fields in rows.
- Page dates and tag details are easier to read. Search distinguishes keyboard
  selection from hover, and empty collections share a consistent layout.

## [0.23.2] - 2026-12-12

### Changed

- Page lists, tag views, Settings and menus ease into view. Navigation
  highlights follow the selection, switches slide and toolbar icons
  respond to presses.
- Cards and tables share a stable toolbar.
- Turning off animations now makes folding and unfolding immediate.

## [0.23.1] - 2026-12-12

### Changed

- The gallery now offers three light and three dark palettes with new
  names. Grove keeps your selected colors if they’re still available.
  Other selections return to the built-in colors for that mode.

## [0.23.0] - 2026-12-12

### Added

- Settings → Themes lets you choose colors separately for light and
  dark mode while keeping your fonts and layout.

## [0.22.2] - 2026-12-12

### Changed

- Column menus show the active property type and sort direction, with
  icons and colors that follow the Grove theme. Select menus use the
  same colored labels as the table.
- Settings has a shorter theme preview and aligned font menus with
  keyboard navigation. Journal formats and shortcuts have more room on
  narrow screens.

### Fixed

- Arrow keys can pick a value in an empty select cell. Long lists scroll
  to the active option and open above the cell when space is tight.

## [0.22.1] - 2026-12-12

### Changed

- Grove Publish now opens with an introduction, a featured note and
  an interactive map of public links. Note pages include a section
  outline, estimated reading time and a local graph.

## [0.22.0] - 2026-12-12

### Added

- Select pages and journal days in **Settings → Publish**. Preview or
  export a static notebook on Mac, or publish it to Cloudflare Workers
  Static Assets. Review the selection again to update or remove notes.
- Published sites include local search, links and backlinks between
  selected notes, Mermaid diagrams and a light or dark reading theme.

## [0.21.0] - 2026-12-12

### Added

- Click a tag table column heading and choose **Property type** to change
  how its values display and edit. Select fields can pick up existing
  values as options. The same menu includes sorting controls.
- Collapse linked and unlinked references separately. Open a source
  directly from its page or journal heading.

### Fixed

- Tag tables use the available width and keep the add-field button clear
  of the last column. Multi-tag rows use the selected tag’s property types.
- Mermaid diagrams wrap long labels, improve connector placement and
  allow horizontal scrolling for wide diagrams.

## [0.20.0] - 2026-12-12

### Added

- Use **Settings → Library → iCloud Drive** to copy your notes to an empty
  folder in iCloud Drive or open an existing shared library. Keep the folder
  downloaded and let changes arrive before editing on another device.
  Grove does not merge simultaneous edits.
- Note fields now support multiple selections, URLs and email addresses.

### Changed

- Updated navigation, cards, settings and narrow layouts.
- Upgraded MyGo to 0.11.1 and added experimental iPhone and iPad layouts
  in the source. This release includes an Apple silicon Mac installer only.

### Fixed

- Grove detects replacement notes even when their size and modification
  time stay the same.
- Offline notes and graph settings no longer block other updates in an
  open library. Grove protects offline favorites from being overwritten.
- Improved recovery of unsaved edits.

### Testing limits

- Shared folder changes were tested with simulated file transfers. Live
  iCloud transfers and iOS device builds remain unverified. Keep a separate
  backup before connecting your library.

## [0.19.0] - 2026-12-06

### Added

- Mermaid code blocks render as diagrams in notes. Click an outline
  diagram to edit its Markdown. If the preview fails, the source is
  still visible as code.
- The `[[` picker can link to a note, create a note with a configured
  type, or create a new type. The picker uses the icons from your graph.

### Changed

- Choose a note type in the `[[` picker. Typing `#Type` in the outline
  no longer assigns a configured note type.
- A typed note's fields and body appear when you open the note. The
  surrounding outline shows the note's title and type.

## [0.18.1] - 2026-12-05

### Changed

- Settings is pinned to the bottom of the sidebar. Find deleted notes
  and the restore and delete controls under Settings → Trash.

### Fixed

- Opened supertag blocks use the page-title style and the note font for
  their fields, with more space between the fields and the outline.
- When the outline is empty, click the **Start writing** bullet or press
  Enter at the end of the title to add the first note below the fields.

## [0.18.0] - 2026-12-05

### Added

- Open a tagged block to see its supertag chips and editable fields
  beneath the title. Its supertag results open the original block.
- Trash in the app lists deleted notes and supports restore, restore
  under a different name, and permanent deletion. The CLI adds
  `grove purge`.
- Rename a supertag field in its definition or across notes and live
  queries. The CLI adds `grove rename-field`.

### Fixed

- Card previews trim shared boilerplate at sentence or label boundaries
  and keep distinct dates, version numbers, headings, and prose.
- Closed backtick and tilde code fences protect their contents from
  tag scanning and field renames.
- Trash checks that the selected file still matches before restoring or
  deleting it. Restore preserves the file's permissions and modification
  time and keeps newer edits to the destination if the operation rolls back.

## [0.17.0] - 2026-12-05

### Added

- A colour for each tag: eight colours and "none". A tag with no colour
  set takes one from its name, the same everywhere. The colour shows on
  the tag's icon in the sidebar, breadcrumb, picker and page-header chips.
  Set it in "Change icon and colour…" or with `grove tag-color <graph>
  <tag> <color|none|default>`; it is stored as one hidden line,
  `supertag-color::`, on the tag's definition. `grove tags` reports it.

### Changed

- Cards are calmer: a title at text size, up to five lines of plain
  preview with one ellipsis, and a single line of fields at the foot.
  Previews read as a reader would (a link is its label, a bare address its
  host, no Markdown or HTML marks) and include a note's text before its
  first bullet.
- The icon picker offers a curated 159 icons in groups instead of the
  whole pack. An icon already set that is no longer offered stays on the
  tag's page and shows `#`.
- A tag or page name containing `%XX` or `___` now keeps its name when
  read back; the app and `grove` read page names from file names the same
  way.

### Fixed

- A note whose save was queued, running or failed is no longer taken for
  deleted or replaced by an outside version without a copy in `grove/bak`,
  and the text shown always matches the file once saves settle.
- The picker writes only what you chose: changing the colour keeps the
  icon and the reverse, and searching never removes an icon.
- `grove tag-color` and `grove tag-icon` refuse a blank value.
- When two files read as the same page (`A B.md` and `A%20B.md`), commands
  that write refuse and name both instead of picking one.
- Card measurements follow a change of font.

## [0.16.0] - 2026-12-05

### Added

- Delete a tag: from its row in the sidebar, the "…" menu in its view, the
  Supertags list or `⌘K`. A confirmation states how many pages and blocks
  it is removed from; the tag's fields stay on the notes as text unless
  you choose to remove them. The tag's page goes to `grove/.recycle` only
  if it holds nothing but the definition. Every file is kept in
  `grove/bak` first, and a file that changed since the confirmation is
  skipped and reported. `grove tag-delete <tag> [--dry-run]
  [--remove-fields]` does the same.
- A tag's view filters its notes by text (the search button in its
  toolbar; Esc clears).
- Fields and a choice's options can be deleted and moved up or down in
  Configure supertag; a tag's "…" menu has Reset view.
- `grove recycled` lists deleted pages and `grove restore <file> [--as
  <page>]` puts one back, never over an existing page. `grove favorites`
  lists, adds and removes favorites. `grove rename-option` renames a
  choice's option in the notes and the definition.
- A live query value may be quoted to hold a pipe: `Status = "A | B"`.

### Changed

- A tag's view opens on a toolbar, without the `#` and the title: New on
  the left; the cards/list switch, Sort, Group, search and the tag's menu
  on the right. Cards are the default view; a tag you set to List stays a
  list. Every card is the same height and previews the note as it reads
  (checkboxes, bullets, bold, links, headings), with its fields at the
  foot: as many as fit two lines, then "+N".
- Editing a block rewrites only the lines that changed. Its other lines
  keep their bytes and their place, line endings and indentation included,
  and a `key:: value` line in the middle of a block's text stays where it
  is.
- Grove saves over a file only if it still holds what Grove last read or
  wrote. A version from another program is kept in `grove/bak` first; if
  it cannot be kept, nothing is written and Grove says so.
- Renaming an option checks every note before it writes the definition,
  and puts the notes back if it stops part-way.
- Before delete tag, option rename, tag conversion or page rename, Grove
  commits what you are typing and leaves edit mode.
- Undo and redo work while All pages, Untagged or the Supertags list is
  showing. Undoing an icon change leaves zoom, the sidebar and other
  editors as they were.
- A tag's view collects its notes once per change, not every frame, which
  makes it much faster in very large graphs.
- `grove pages` and the other commands name journals in the graph's own
  date format; `grove delete` and `grove rename` take `today` or a date.
  A name that two days share is refused, listing the dates, and Settings
  warns under a date format without a day, month and year.
- Nothing under a tag's definition counts as a use of a tag.

### Fixed

- After another program changes a note, the block being edited is found
  again by its `id::`, or only at the same place with the same text;
  otherwise edit mode ends, so typing never lands in another block.
- Moving a graph's `logseq/` housekeeping says when a read-only folder
  left copies behind, no longer reports files that did move, and says at
  open when `grove/config.json` cannot be read.
- The icon picker keeps a bounded number of icons in memory.

## [0.15.0] - 2026-12-05

### Added

- The left sidebar lists tags in place of pages: a Notes section with All
  pages and Untagged (each opens a list of pages in the main pane), then
  every tag with its icon and how many pages and blocks have it. The Tags
  heading opens the Supertags list.
- A tag's view has a List / Cards switch. A card shows the title, up to
  three lines of the note, up to six of the tag's fields that have values
  (then "+N"), and the page for a block. Cards follow the view's sort and
  group and are read-only: a click opens the note.
- A tag can have an icon from the Reicon outline set, chosen in a
  searchable picker (right-click a tag, or click the icon by its title).
  It is one hidden line, `supertag-icon:: <name>`, on the tag's page, and
  one undo step. `grove tags` lists it and `grove tag-icon <tag>
  <icon|none>` sets it.
- Supertag fields can have a type: text (the default), choice, date,
  number or checkbox, declared under the field's line in the tag's
  definition (`- type: choice`, `- options: Draft, In review, Published`).
  The app offers a choice's options (arrows, type to filter, Enter), the
  calendar for a date, and a box for a checkbox; a number takes only a
  number. Values that don't fit are shown as written with a quiet mark,
  never changed on their own. Configure supertag sets each field's type
  and edits a choice's options; renaming an option offers to update the
  notes that use it, each file kept in `grove/bak` first.
- A tag's results table sorts by a column (click its heading: ascending,
  descending, then not), by the field's type (days, numbers, options in
  their order, text; empty values last), and groups by a field, one
  section a value with its count, "No <field>" last. Grove keeps each
  tag's sort and group in its settings, never in the notes.
- A live query sorts and groups the same way, kept in its own text:
  `#Tag | Status = Draft | sort Published desc | group Status`. Clicking
  a heading or choosing a group writes only the query's block.
- `grove tags` lists each field's type and options; `grove set` refuses a
  value that does not fit, saying what the field takes; `grove tagged`
  filters and live queries match a choice whatever its case, and a date
  however it is written.

### Changed

- The Supertags entry and the page list are gone from the sidebar; pages
  are under All pages, and the Supertags list is behind the Tags heading.
- In a tag's table and in query results, a date shows as its day in the
  journal format and links show without brackets.
- Grove keeps its housekeeping in the graph's `grove/` folder, not
  `logseq/`: backups in `grove/bak`, deleted pages in `grove/.recycle`,
  and the journal title format and favorites in `grove/config.json`. A
  fresh graph never gets a `logseq/` folder.
- Opening a graph with a `logseq/` folder (and the first `grove` command
  that writes to it) moves `logseq/bak` and `logseq/.recycle` to `grove/`
  and copies the journal title format and favorites from
  `logseq/config.edn` once (where `grove/config.json` has none; it records
  `"carriedFromLogseq": true`), so
  journal titles stay as they were. Nothing is overwritten: a file that
  differs from one in `grove/` moves beside it as `name.1.md`; what can't
  move stays where it was and Grove says so. Other files in `logseq/`
  stay, and the folder goes only if it is left empty (never a `logseq`
  link). Until then, and while `grove/config.json` is unreadable, journal
  titles follow `logseq/config.edn`, also through a link.

## [0.14.0] - 2026-12-05

### Added

- Pages carry supertags. Add one from the page's More menu, the sidebar's
  right-click menu or `⌘K`; it shows as a chip under the title, with its
  fields beneath, each edited in place. In the file it is a line of tags
  before the first bullet, then one `Name: value` line per field.
- Settings › Library › Page tags moves tags from a first block that repeats
  the page's title onto the page, after a preview of what changes and what
  stays and why. Each file is kept in `logseq/bak` first; running it again
  changes nothing. Convert writes exactly the pages previewed, skips any
  changed since, refuses while an edit could not be saved, and lists what
  it converted, skipped and could not. `grove migrate-tags` previews;
  `--apply <plan>` converts the saved preview. Apply makes each conversion again from
  the file and converts only what the preview showed; the plan is only
  the list of files agreed to.
- Adding a tag that defines a field named X makes an existing header line
  `X: …` on that page its field, as the rule says; `grove tag` reports
  such lines as `became_fields`.
- `grove tags`, `grove tagged <tag> [Field=value…]`, `grove tag`/`untag
  <page> <tag>` and `grove set <page> <field> <value>`, for agents.
- The Supertags list shows each tag's fields and how many pages and blocks
  have it.

### Changed

- Closing the window, quitting or switching graphs stops while a page
  can't be saved, and the notice names it; the edit stays in the window.

- A live query's results read once: a page by its title, a block by its
  text without the queried tag, its page beside it only when that says
  more. The tag's other fields line up in columns under one heading, and
  long titles wrap within their column instead of running into them.
- Tag chips keep their words on one line.
- Page properties show and edit as fields: a name and a value, no `::`.
  The supertag results table names pages by title.
- The Grove skill teaches supertags as the way to classify pages, in place
  of `type::` properties.

## [0.13.0] - 2026-12-04

### Added

- Settings › Agent lets Claude Code (or any agent that runs commands)
  manage your notes. Install puts the `grove` command in `~/.local/bin`,
  and the Grove skill in Claude Code's skills folder. The command gains
  `where`, `read`, `write`, `append`, `delete` and `help`; `today` or a
  date names a journal day.
- `grove write` keeps the page it replaces in `logseq/bak`, and `grove
  rename` every file it rewrites, as the app keeps a page before writing
  over it; both print where.
- Right-click (or Control-click) a page in the left sidebar for Open, Open
  in sidebar, Add to or Remove from favorites, Rename, Copy page as
  Markdown and Delete page. Delete asks first.

## [0.12.1] - 2026-12-04

### Added

- Typing `[` or `(` over selected text wraps it and keeps it selected, so
  `[` twice turns the words into a `[[page link]]`.
- Settings › Appearance › Show link brackets: turned off, `[[Page]]` shows
  as just Page in the link colour, except in the block you are editing.
  Your files are unchanged.

### Changed

- The journal shows today's notes alone, not a feed of earlier days. The
  arrows beside the date, `g p` and `g n`, and the calendar open other days.
- Links, tags and block references are told apart by their colour only:
  they draw at the weight of the text around them, so a link no longer
  looks bold. Inside `**bold**` they are bold.
- Grove checks for updates twice a day instead of once, and soon after
  the Mac wakes if a check fell due while it slept. A check that could not
  reach GitHub is tried again an hour later.

### Fixed

- Undoing the tick of a task Today carries keeps you on Today.

## [0.12.0] - 2026-12-04

Grove is a pure outliner again. Your notes are unchanged: everything an
earlier version wrote is plain Markdown and still opens.

### Added

- **Themes.** Classic (the default), Moon haze, Ink and Reading, each light
  and dark, with a live preview under the picker. Interface and note fonts
  and sizes are separate settings, with animation on or off and a choice of
  start page.
- **Settings as a page.** Settings opens inside the window with General,
  Appearance, Shortcuts, Library and About, and a back arrow to the note.
- **Shortcuts.** A searchable list of every command (Cmd-/). Rebind or clear
  a key; a conflict moves the key and says so. Restore the defaults at any
  time.
- **Menu bar.** File, Edit, Format, Block, View, Go, Window and Help. Menus,
  keys, the Cmd-K palette and the Shortcuts page share one command table.
  Cmd-K also lists and runs commands.
- **Find and replace.** Cmd-F finds in the page; Opt-Cmd-F replaces, with a
  regular-expression option. Replace all is one step of undo per page.
- **Writing modes.** Focus mode, typewriter mode, block focus, and text zoom
  (Cmd-=, Cmd-−, Cmd-0).
- New commands: Toggle dark mode, Copy as Markdown, Turn into, bold, italic
  and inline code.

### Changed

- Faster on large graphs: saving or undoing on a 100,000-block page takes
  under a fifth of the time, a 100,000-block graph opens about a third
  sooner, backlinks on a much-linked page build about three times faster,
  and typing no longer rescans the page for tags or spelling.
- A new page invites writing instead of showing a lone bullet. Settings
  writes the graph folder under your home as `~/…`.
- A settings file that cannot be read is kept aside as
  `settings.json.unreadable`, never silently reset.

### Removed

- **Agents.** `@agent`, Codex and Claude runs, the Board, catch-up on Today,
  connected task sources (MCP) and changing Grove from inside Grove are
  gone. Blocks they wrote stay in your notes as plain Markdown.
- **Tables and pasted images** from 0.10.3 are not in this version. A
  Markdown table or image link written by 0.10.3 or 0.11.0 stays in the
  file and shows as text.

### Fixed

- Undo history could grow without bound on a large page.
- A page unreadable at launch could be overwritten once readable; its
  version is now backed up first.
- A failed save is retried without another edit.
- The view kept memory for deleted blocks, and the file watcher had a data
  race.
- `grove rename` could overwrite an existing page.

## [0.11.0] - 2026-12-02

### Added

- **Agents that work on this Mac.** Each agent has a "Works on" level:
  Notes only, One folder, or This Mac. At This Mac an agent runs commands
  in your terminal, opens any file and uses the web, as you. `@agent` and
  new Codex agents start at This Mac; agents you already made stay at
  Notes only until you change them. The choice is kept per Mac.
- **Agents read and write notes directly.** A running agent can search
  notes, read pages and blocks, add and edit blocks, and create pages and
  tasks. Each finished run says what it did and offers "Undo note changes".
- **Live runs.** A run shows its current step, the time it has taken and
  Stop. When an agent needs an answer it asks in the outline, shows as
  "Waiting for you" on Today and the Board, and carries on once you answer.
- **Change Grove from inside Grove.** Write `@grove …` on any page to
  change Grove's own code. The change is saved, not published; say
  "push to prod" to confirm, build and publish a new version.

### Security

- An agent at This Mac can change or delete any file your account can, and
  it follows what it reads in notes, files and web pages. Undo covers note
  changes only. Use Notes only or One folder for anything you don't trust.

## [0.10.3] - 2026-12-01

### Added

- **Catch up on Today.** Today's journal opens with a short, collapsible
  Catch up section above the outline: failed runs, work ready for review,
  overdue and due-today tasks, then finished agent work, with a link to
  the rest on the Board. The day's outline below is unchanged.
- **Tables.** A Markdown table in a block draws as a quiet table. Click a
  cell to edit the Markdown. Agent replies keep a table in one block, and
  tables from older replies, saved a row per block, draw as one table.
- **Paste images.** Pasting a screenshot, a copied image file or an image
  path attaches the image under the block and sends it with an agent
  request. WebP and GIF are accepted.
- **Agent settings.** Every agent, including the built-in `@agent`, can
  have its name, description, avatar (an emoji or an image) and reasoning
  level changed. The built-in agent can also choose its model.

### Changed

- An agent asked to change Grove itself now says plainly that it cannot,
  instead of asking for more material.
- **New agent** is an outlined button.

## [0.10.2] - 2026-12-01

### Changed

- The Board opens on **Needs you**, now a flat inbox: source, title with a
  one-line preview, and the status on the right, failed runs first. The
  four lanes stay under **All tasks** and are wider.
- **New task** is a quiet outlined button with a one-line entry. Press
  Enter to create, Escape to cancel.
- The Board task pane has one close control and one visible action. Open
  in outline, Open work note and Task settings are in its ··· menu.
- Board statuses use one set of words everywhere: To do, Queued, Waiting,
  Running, In progress, On hold, Ready for review, Run failed, Done,
  Canceled.
- Agent turns are quieter. The "To" and "Reply ·" labels are gone, a
  finished turn shows no status row, and usage moved to a tooltip.
- Completed objectives link to their work note without brackets, and work
  notes no longer appear under All pages. They remain reachable from the
  objective, the task pane and search.
- Supertags can use six colours: teal, blue, purple, rose, amber and
  slate. Existing teal tags are unchanged.

### Fixed

- Pressing Enter to send an agent mention no longer leaves an empty bullet
  under the reply.
- Board filters no longer run past the Board's edge while the task pane is
  open.

## [0.10.1] - 2026-12-01

### Fixed

- Board tasks open in the editable outline sidebar, including their linked
  work notes, so you can continue agent conversations beside the Board.
- New Board tasks are saved directly to Today’s journal.

## [0.10.0] - 2026-12-01

### Added

- The Board shows outline tasks as cards grouped by status. Filter by page,
  status, or agent. Select a card to view its outline and manage the task
  in a side pane. **Needs you** is the first tab and surfaces agent results
  ready for review and failed runs.
- Attach images, documents, and other files by picker or drag-and-drop.
  Ordinary Codex note runs receive image and document context. Coding
  runs can also open read-only copies of selected files.
- Named agents taking over an objective get its latest outline and
  shared references, including the prior agent's finished reply.

## [0.9.0] - 2026-12-01

### Added

- Agent mentions turn their parent block into a checkable objective.
  Checking it off keeps a short outcome at the bottom of the source
  outline and archives the branch in a linked work note. A new mention in
  that note reopens the same objective.
- Explicitly delegate completion for a linked checkout by naming a command
  that must pass. Grove verifies the recorded command and exit status.

### Changed

- Agent requests and replies share an outline level, with distinct
  **To** and **Reply** labels.

## [0.8.0] - 2026-12-01

### Added

- Link a Grove page to a local Git checkout. A Codex mention can edit the
  checkout and run headless checks. Send a follow-up beneath the result to
  continue the thread, or use a separate outline item for a new feature.
- Pick Teal in a Supertag definition to color that tag's chips. Default
  restores the original color.

### Changed

- Coding results appear in a single attributed outline block. Successful
  results replace the temporary status row.
- Press Enter to send a typed agent mention. Send a saved or pasted mention
  with Shift+Cmd+Enter or its row menu. Replies show the agent's @handle.

## [0.7.1] - 2026-12-01

### Fixed

- Saved agent mentions have a **Run agent** action. It submits the selected
  child block once and shows its status or explains why it cannot run.
  Pasting a mention on its own leaves it idle.

## [0.7.0] - 2026-12-01

### Added

- An Agents directory and editable agent notes with instructions, memory,
  skills, and links to their threads. Start or continue work with an
  `@agent-name` mention in a note, and review proposed edits before applying.
- Three shared supertags with an Agent column. Live outline queries such as
  `#memories | Agent = @editor` show the original blocks. Agents can
  explicitly read another agent’s approved entries for one turn.
- Live Codex model discovery, a Claude API option, and per-agent access to saved
  read-only app operations.

### Changed

- Add agent entries with Enter, open a result from its bullet or source link,
  and approve external entries from the outline. The Supertag table groups
  definition and field controls around its title and columns.

## [0.6.0] - 2026-12-01

### Added

- A searchable Supertags directory and a results table for each tag. Inline
  chips open the same table. The table scrolls horizontally as needed.
- A definition panel beside the results for setting field defaults. Add
  fields from the table or definition, and edit each block’s field values
  directly in the table with Undo support.
- **Create new** opens a tagged block in Today with the current field
  defaults. Existing blocks keep their values when defaults change.

## [0.5.0] - 2026-12-01

### Changed

- Add MCP sources by URL, local command, or existing connection name.
- Review source context with Codex and create editable action items with
  a reason, preparation options, and questions for the user.

## [0.4.0] - 2026-12-01

### Added

- **Supertags.** Type `#` to choose or create a supertag. A template can add
  editable child fields to a block. Filled fields align their labels and values
  inside the outline, and clicking a supertag opens its page and references.
- **Daily actions.** Today gathers eligible open tasks under `[[Action Item]]`
  while keeping each task on its original page. Due dates drive carryover,
  and changing a carried checkbox edits the original task with Undo support.
- **Connected task sources.** Settings discovers enabled MCP servers from
  Codex. Check a JSON resource or read-only tool before connecting it to import
  open tasks. Custom field mapping supports different response formats.
- **Codex preparation.** Type `@agent` in a child block and press Enter to ask
  Codex to prepare a draft. Replies and review questions appear under the
  instruction. See [Daily actions with Codex](docs/daily-actions.md).

### Changed

- **Settings** uses five tabs with keyboard navigation, clearer selections,
  and an explicit close button. `⌘,` opens Settings and `⌥⌘,` zooms out.
- Existing `#` tags display as supertags. Settings uses connected sources for
  task imports in place of local JSON files.

## [0.3.1] - 2026-12-01

### Changed

- Stone light and Graphite dark themes improve contrast for selections, search
  matches, calendar dates, and task states.
- The left sidebar shows Journals, Favorites, and All pages. Recent pages remain
  available in the search palette.
- Reicon supplies the interface icons. Favorited pages keep their document icon
  and show a separate star.

### Fixed

- The right sidebar has a fixed Close sidebar button and a visible close button
  on each entry. Closing the sidebar preserves edits.

## [0.3.0] - 2026-12-01

### Added

- **In-app updates.** Grove checks GitHub for a newer release a few seconds
  after launch, at most once a day, and from Settings. A quiet row at the
  foot of the sidebar offers "Update to X"; one click saves your notes,
  downloads the release, checks it against its published SHA-256, swaps the
  app in place and offers a restart. Nothing about you or your notes is
  sent, the automatic check can be turned off in Settings, and nothing is
  installed without a click. Where Grove cannot replace itself it opens the
  release page instead.

### Changed

- Day titles no longer carry the weekday.
- Four type sizes only: title, two heading sizes, and one for everything
  else; inline code sits on a chip.
- The right sidebar is drawn and edited by the same code as the page.
- A fenced code block is one panel; its fences show only while editing.

## [0.2.0] - 2026-11-30

### Added

- **Getting started page.** A new, empty folder gets an ordinary page of
  tasks that teach the basics; it opens on the launch that created it. It is
  never written into a folder that already has pages, and a deleted copy
  never comes back.
- **Font settings.** A text weight from 100 to 800 that moves all of Grove's
  text together, and six options with live samples: coding ligatures,
  duospace, narrow spaces, small arrows, single-story a and slashed zero.

### Changed

- **Paper Mono is the only typeface**, for interface, notes and code,
  replacing Inter and JetBrains Mono. Body text is 15/24 and headings are
  tracked slightly tighter.
- Search, menus, settings, shortcuts and completion lists are drawn in the
  same typeface as the rest of the app (they had used the system font).

## [0.1.1] - 2026-11-30

### Changed

- The window has no title bar and no app name: the page runs to the top
  edge, and the close, minimise and zoom buttons sit inside the sidebar.
- Dark theme: the sidebar is now lighter than the page (`#242525` on
  `#1D1D1D`) instead of darker.
- The line between the sidebar and the page is gone in both themes.
- The header row is 52 points tall so its controls line up with the window
  buttons.

## [0.1.0] - 2026-11-30

First public release.

### Added

- **Outline editing:** new block, indent and outdent, move up and down, merge,
  delete, collapse and expand, zoom into a block with a breadcrumb, choosing
  several blocks, undo and redo.
- **Clipboard:** copy, cut and paste blocks as Markdown.
- **Links:** `[[page]]`, `#tag`, `#[[two words]]` and `((block))` references;
  completion for pages, tags and blocks; open by click, Cmd+click or Cmd+O;
  back and forward history.
- **References:** linked and unlinked references under each page, editable in
  place and drawn like the outline.
- **Pages:** rename from the title with every reference rewritten, favourites,
  recent pages, delete to the graph's recycle folder, copy a page as Markdown,
  open a second page in a side pane.
- **Journal:** daily notes, a feed of days, previous and next day (`g p`,
  `g n`), Today, and a calendar marking days that have notes. An empty day is
  written to disk only once something is typed in it.
- **Tasks:** TODO, DOING, DONE (LATER, NOW, WAITING, CANCELED are read),
  priorities, Cmd+Enter to cycle.
- **Search:** a centred Cmd+K palette over pages and blocks, with recent pages
  when empty.
- **Slash menu** for common block types.
- **Storage:** Logseq-compatible Markdown folders (`journals/`, `pages/`,
  namespaces as `___`). Unedited files are never rewritten and round-trip byte
  for byte; atomic writes; files changed by another app are reloaded; a
  conflict backup is kept.
- **Saving:** edits reach disk about 0.4 s after typing stops, and at once on
  page switch, minimise, hide, window close and quit.
- **Design:** one type scale, a centred 820-point column, light and dark
  themes, a keyboard shortcuts panel and settings.
- **Command-line tool** (`cmd/grove`): parse, format, apply operations,
  journal names, pages, backlinks, unlinked references, block lookup, search,
  rename and stats, all as JSON.
- **Tests:** unit and randomized tests for the core, headless interface
  tests, real-window tests, and 49 black-box checks in `verify/`.

### Known limitations

- Built and tested on macOS on Apple silicon only. Other platforms MyGo
  supports are untried.
- The app is not signed or notarized; the icon is a placeholder.
- Inline code has a background but no outline (a toolkit limit).
- No sync, plugins, queries, whiteboards, flashcards, PDF annotation or
  Org-mode files.
- Reloading after an outside change waits until the window next draws.

[0.7.1]: https://github.com/suhasdarsi/grove/releases/tag/v0.7.1
[0.7.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.7.0
[0.6.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.6.0
[0.5.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.5.0
[0.4.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.4.0
[0.3.1]: https://github.com/suhasdarsi/grove/releases/tag/v0.3.1
[0.3.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.3.0
[0.2.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.2.0
[0.1.1]: https://github.com/suhasdarsi/grove/releases/tag/v0.1.1
[0.1.0]: https://github.com/suhasdarsi/grove/releases/tag/v0.1.0
