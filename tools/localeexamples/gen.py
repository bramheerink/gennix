"""What every glibc locale does to dates, numbers, money, …, made by glibc.

gennix's region screen lets a user choose outcomes (24-hour clock, euro, no
Buddhist-era year, …) and finds the locales that give them; it also shows
examples of locales the machine has not built. Run (maintainer step):

    tools/localeexamples/run.sh

It reads internal/optindex/choices/locales.txt and writes
internal/optindex/choices/locale-examples.tsv.
"""
import datetime
import locale
import os
import re
import subprocess
import sys
import time

LIST, OUT = sys.argv[1], sys.argv[2]
# Saturday 7 March 2026, 14:05: day and month differ, afternoon
MOMENT = time.struct_time((2026, 3, 7, 14, 5, 0, 5, 66, 0))
DAYS = ["Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"]
PAPER = {(297, 210): "A4", (279, 216): "Letter", (356, 216): "Legal"}
COLUMNS = ["locale", "date", "time", "day, month", "clock", "order", "era",
           "week starts", "number", "decimal", "thousands", "money", "currency",
           "paper", "units", "country", "language", "phone", "title"]


def keywords(name):
    env = dict(os.environ, LC_ALL=name)
    out = subprocess.run(
        ["locale", "-k", "LC_TIME", "LC_NUMERIC", "LC_MONETARY", "LC_PAPER",
         "LC_MEASUREMENT", "LC_ADDRESS", "LC_TELEPHONE", "LC_NAME",
         "LC_IDENTIFICATION"],
        env=env, capture_output=True, check=True).stdout.decode("utf-8", "replace")
    kw = {}
    for line in out.splitlines():
        k, _, v = line.partition("=")
        kw[k] = v.strip('"')
    return kw


def clean(s):
    return " ".join(str(s).split())


def order(fmt):
    """DMY, MDY or YMD from a strftime date format."""
    pos = {}
    for kind, pat in (("D", r"%[-_0^#]?O?[de]"), ("M", r"%[-_0^#]?O?[mbBh]"), ("Y", r"%[-_0^#]?E?[yYC]")):
        m = re.search(pat, fmt)
        if m:
            pos[kind] = m.start()
    if len(pos) < 3:
        return ""
    return "".join(sorted(pos, key=pos.get))


def example(name):
    locale.setlocale(locale.LC_ALL, name)
    kw = keywords(name)
    first = kw.get("week-1stday", "19971130")
    base = datetime.date(int(first[:4]), int(first[4:6]), int(first[6:]))
    t_fmt = kw.get("t_fmt", "")
    try:
        money = locale.currency(1234.5, grouping=True)
    except ValueError:
        money = ""
    h, w = int(kw.get("height", 0) or 0), int(kw.get("width", 0) or 0)
    return [clean(x) for x in (
        name,
        time.strftime("%x", MOMENT),
        time.strftime("%X", MOMENT),
        time.strftime("%A, %B", MOMENT),
        "12" if re.search(r"%[-_0^#]?[IlrpP]", t_fmt) else "24",
        order(kw.get("d_fmt", "")),
        "era" if "%E" in kw.get("d_fmt", "") and kw.get("era", "") else "",
        DAYS[(base.weekday() + int(kw.get("first_weekday", "1") or 1) - 1) % 7],
        locale.format_string("%.2f", 1234567.89, grouping=True),
        kw.get("decimal_point", ""),
        kw.get("thousands_sep", "") or "none",
        money,
        kw.get("int_curr_symbol", "").strip(),
        PAPER.get((h, w), f"{w}×{h} mm"),
        {"1": "metric", "2": "US"}.get(kw.get("measurement"), ""),
        kw.get("country_name", ""),
        kw.get("lang_name", ""),
        "+" + kw["int_prefix"] if kw.get("int_prefix") else "",
        kw.get("name_mr", ""),
    )]


rows = []
for line in open(LIST):
    line = line.strip()
    if not line or line.startswith("#"):
        continue
    name, _, charset = line.partition("/")
    if charset != "UTF-8":
        continue  # a non-UTF-8 locale shares its UTF-8 sibling's formats
    try:
        rows.append(example(name))
    except (locale.Error, subprocess.CalledProcessError, ValueError) as e:
        print("skip", name, e, file=sys.stderr)

glibc = subprocess.run(["ldd", "--version"], capture_output=True, text=True).stdout.split("\n")[0].split()[-1]
with open(OUT, "w") as f:
    f.write(f"# made by tools/localeexamples from glibc {glibc}; example: Saturday 7 March 2026, 14:05; 1234567.89; 1234.50\n")
    f.write("# " + "\t".join(COLUMNS) + "\n")
    for r in rows:
        f.write("\t".join(r) + "\n")
print(len(rows), "locales", file=sys.stderr)
