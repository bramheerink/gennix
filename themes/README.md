# gennix color themes

The TUI's colors come from a theme. Press `ctrl+t` in gennix to switch
themes; your choice is kept in `~/.config/gennix/theme`. `GENNIX_THEME=nord`
picks one for a single run.

## Make your own

Copy a `.theme` file to `~/.config/gennix/themes/<name>.theme` and change the
colors; it shows up in `ctrl+t` next to the built-in ones (a file with the
same name as a built-in theme replaces it). To share it, add it to this
folder in a pull request.

Each line is `key: light dark`: the first color is used on a light terminal
background, the second on a dark one. A single color is used on both. Lines
starting with `#` are comments.

| key           | used for                                                     |
|---------------|--------------------------------------------------------------|
| `name`        | the name shown when you switch                               |
| `accent`      | titles, the selection bar, **important** words, links         |
| `accent-deep` | the border of the panel that has the focus                   |
| `mauve`       | *terms* in help texts, types, Home Manager                    |
| `green`       | what is set, installed, done                                 |
| `yellow`      | pending changes, warnings (`>` blocks in help texts)         |
| `red`         | errors, things that block a deploy                           |
| `peach`       | `code` in help texts, examples, the software store           |
| `text`        | normal text                                                  |
| `subtle`      | less important text, hints                                   |
| `border`      | panel borders                                                |
| `surface`     | the background of key caps and small labels                  |
| `selection`   | the background of the selected row                           |
| `on-color`    | text on a colored label                                      |
| `code`        | the [Chroma style](https://xyproto.github.io/splash/docs/) for code blocks |
| `flag`        | optional: colors of a small flag next to the logo that waves (Pride), e.g. `flag: #E40303 #FF8C00 #FFED00 #008026 #004DFF #750787`; it stands still when animations are off |

You can also change every color in gennix itself: Settings (`,`) › Colors of this theme. That saves your own version of the theme here.

A theme needs every key except `flag`; the tests check the built-in ones, and gennix tells
you what is wrong with your own instead of starting with broken colors.
