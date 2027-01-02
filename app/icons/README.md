# Reicon in Twig

Source: [dqev/reicon at 71ce077cbc785579900be977b1322569217f5cac](https://github.com/dqev/reicon/tree/71ce077cbc785579900be977b1322569217f5cac).
Each SVG wraps the named entry from `data/icon-data.json` in the upstream
24 × 24, `fill="none"` SVG element. The paths and their attributes are
unchanged. Twig supplies the size and `currentColor` when it draws.
Only the trailing star for a favorited page uses Filled.

Reicon is © 2025 REICON, under the [MIT License](LICENSE). Reicon credits
[Solar Icons](https://solar-icons.vercel.app/) by 480 Design
([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/);
[package maintained by Saoudi H.](https://github.com/saoudi-h/solar-icons))
and [Zappicon](https://zappicon.com/) ([license](https://zappicon.com/license))
for base icon elements. Upstream credits both sets for the collection.

| Twig SVG | Reicon category / name | Weight |
| --- | --- | --- |
| `arrow-left.svg` | `arrows/arrow-left` | Outline |
| `arrow-right.svg` | `arrows/arrow-right` | Outline |
| `calendar.svg` | `time/calendar` | Outline |
| `calendar-days.svg` | `time/calendar-days` | Outline |
| `calendar-minus.svg` | `time/calendar-minus` | Outline |
| `calendar-plus.svg` | `time/calendar-plus` | Outline |
| `check.svg` | `ui/check` | Outline |
| `chevron-down.svg` | `arrows/chevron-down` | Outline |
| `chevron-left.svg` | `arrows/chevron-left` | Outline |
| `chevron-right.svg` | `arrows/chevron-right` | Outline |
| `circle-arrow-down.svg` | `arrows/circle-arrow-down` | Outline |
| `code.svg` | `it/code` | Outline |
| `copy.svg` | `ui/copy` | Outline |
| `ellipsis.svg` | `ui/more-h` | Outline |
| `file-text.svg` | `files/file-text` | Outline |
| `flag.svg` | `ui/flag` | Outline |
| `hashtag.svg` | `it/hashtag` | Outline |
| `heading.svg` | `text-formatting/bold` | Outline |
| `hourglass.svg` | `time/hourglass` | Outline |
| `keyboard.svg` | `devices/keyboard` | Outline |
| `link.svg` | `text-formatting/link` | Outline |
| `menu.svg` | `ui/menu` (at d18d154) | Outline |
| `panel-left.svg` | `newicons/sidebar-left` | Outline |
| `panel-right.svg` | `newicons/sidebar-right` | Outline |
| `pencil.svg` | `text-formatting/pen-line` | Outline |
| `plus.svg` | `ui/plus` | Outline |
| `quote.svg` | `newicons/quote-up` | Outline |
| `rotate-cw.svg` | `arrows/refresh` | Outline |
| `search.svg` | `search/search` | Outline |
| `settings.svg` | `settings/settings` | Outline |
| `square.svg` | `newicons/stop3` | Outline |
| `square-check-big.svg` | `ui/check-square` | Outline |
| `star.svg` | `like/star` | Outline |
| `star-filled.svg` | `like/star` | Filled |
| `text.svg` | `list/list3` | Outline |
| `trash-2.svg` | `ui/trash` | Outline |
| `x.svg` | `ui/x` | Outline |

Drawn for Twig (not from Reicon), same 24px grid and 1.5 stroke:
`info.svg`, `folder.svg`, `palette.svg`, `terminal.svg`, and with a 1.8 stroke, as it is
drawn small, `arrow-up-right.svg`. `missed.svg`, the cross of a missed day, fills its grid and is
2 thick at the 10.5 it is drawn at.
