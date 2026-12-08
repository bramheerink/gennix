# gennix texts

Everything gennix explains to people lives here as Markdown, one file per
text, so you can improve or translate one without knowing Go.

```
texts/
  en/                 English: every text exists here
    options/          what a NixOS option is for, one file per option
    ui/               help in the TUI's detail panel
  nl/                 a translation: only the files you translated;
    options/          everything else falls back to English
    ui/
```

gennix picks the language from `GENNIX_LANG`, else `LC_ALL`, `LC_MESSAGES` or
`LANG` (`nl_NL.UTF-8` → `nl`), else English.

## An option explanation

`texts/en/options/services.openssh.enable.md`:

````markdown
---
option: services.openssh.enable
related: services.openssh.settings.PasswordAuthentication, services.openssh.ports
rank: 3
---

Runs the SSH server, which lets you log in to this machine from another
computer and copy files with `scp` or `rsync`. …

```nix
services.openssh.enable = true;
```
````

- `option` is the exact option name (`<name>` for per-item ones:
  `users.users.<name>.extraGroups`). The file name only has to be unique;
  write `<name>` as `NAME` there.
- `related` (optional): options to look at next, comma-separated. They are
  shown numbered under "see also" and can be followed with `alt+1`, `alt+2`, ….
- `rank` (optional): how common the option is; it orders suggestions.
- The text: 30 to 140 words, for someone new to NixOS: what it is for, when
  you would change it, and what can go wrong. No "this option allows you to".
- One ```` ```nix ```` block: a small, valid example. It is shown apart as
  "example"; the tests parse it.

## A help text

`texts/en/ui/add-user.md`: a `title` in the front matter and the text.
`{placeholders}` such as `{app}` or `{count}` are filled in by gennix; keep
them as they are when translating.

## Markup

Write normal Markdown. Each mark has one meaning, and gennix gives it a color
from the theme (see `../themes`), so you never pick colors yourself:

| write                   | for                                   | looks like          |
|-------------------------|---------------------------------------|---------------------|
| `` `code` ``            | a NixOS name, file, command or value  | peach               |
| `**strong**`            | the thing that matters most           | blue, bold          |
| `*emphasis*`            | a term or concept                     | mauve, italic       |
| `> text`                | a warning                             | yellow, with a bar  |
| `- item`                | a list                                | • item              |

## Links

Links lead to other places in gennix. They get a small number (`SSH¹`); the
reader presses `alt+1` (or `1` when not typing a search) to go there.

| write                                    | goes to                  |
|------------------------------------------|--------------------------|
| `[SSH](option:services.openssh.enable)`  | that option              |
| `[Firefox](pkg:firefox)`                 | that package             |
| `[NixOS manual](https://nixos.org/manual)` | shown as a web address |

## Checking your change

`go test ./texts ./internal/optindex` checks every file: the front matter,
that the option exists (with the catalogue cached by one gennix run), that
related options exist, that the example is valid Nix, the length, and the
link kinds. A file with a mistake is left out rather than shown broken.
