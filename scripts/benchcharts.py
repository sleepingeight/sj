#!/usr/bin/env python3
"""Generate the benchmark charts in docs/img from RESULTS.md.

Usage: python3 scripts/benchcharts.py

The script reads the jsonbench tables in RESULTS.md and writes the SVG charts
that README.md and RESULTS.md show. Each chart has a light and a dark version.
The charts use two colours only: blue for sj, grey for every other library.
Run the script again after RESULTS.md changes.
"""

import html
import math
import os
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
RESULTS_MD = os.path.join(ROOT, "RESULTS.md")
OUT_DIR = os.path.join(ROOT, "docs", "img")

FONT = "ui-sans-serif, -apple-system, 'Segoe UI', Helvetica, Arial, sans-serif"

W = 1400
PLOT_X0 = 360
PLOT_X1 = 1250
PAD = 40

LIGHT = {
    "suffix": "",
    "bg": "#ffffff",
    "ink": "#111418",
    "muted": "#5d646d",
    "grid": "#e6e9ed",
    "axis": "#c2c8cf",
    "sj": "#2f6fde",
    "other": "#c9ccd1",
    "win_bg": "#2f6fde",
    "win_fg": "#ffffff",
    "lose_bg": "#dfe3e8",
    "lose_fg": "#111418",
}

DARK = {
    "suffix": "-dark",
    "bg": "#0e1116",
    "ink": "#e8eef5",
    "muted": "#8b949e",
    "grid": "#232932",
    "axis": "#3a424c",
    "sj": "#58a6f7",
    "other": "#3c444e",
    "win_bg": "#2f6fde",
    "win_fg": "#ffffff",
    "lose_bg": "#343d47",
    "lose_fg": "#e8eef5",
}


def esc(s):
    return html.escape(str(s), quote=False)


def tw(s, size):
    w = 0.0
    for ch in str(s):
        if ch in "\u00b7 ":
            w += 0.30
        elif ch in "=0123456789/_-":
            w += 0.60
        elif ch.isupper():
            w += 0.68
        else:
            w += 0.53
    return w * size


def text(x, y, s, theme, size=22, fill=None, anchor="start", weight="400"):
    color = fill or theme["ink"]
    return (
        f'<text x="{x:.1f}" y="{y:.1f}" font-family="{FONT}" font-size="{size}" '
        f'fill="{color}" text-anchor="{anchor}" font-weight="{weight}">'
        f"{esc(s)}</text>\n"
    )


def rect(x, y, w, h, fill, rx=0):
    r = f' rx="{rx}"' if rx else ""
    return f'<rect x="{x:.1f}" y="{y:.1f}" width="{max(w, 0):.1f}" height="{h:.1f}"{r} fill="{fill}"/>\n'


def line(x1, y1, x2, y2, stroke, width=1.0):
    return (
        f'<line x1="{x1:.1f}" y1="{y1:.1f}" x2="{x2:.1f}" y2="{y2:.1f}" '
        f'stroke="{stroke}" stroke-width="{width}"/>\n'
    )


def svg_doc(width, height, body, theme):
    return (
        f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" '
        f'height="{height}" viewBox="0 0 {width} {height}" role="img">\n'
        f'<rect width="{width}" height="{height}" fill="{theme["bg"]}"/>\n'
        + body
        + "</svg>\n"
    )


def header(body, theme, title, subtitle=None, meta=None):
    """Draw the title block. meta is a list of ("t", text) or ("chip", colour, text).

    Returns the y where content can start.
    """
    body.append(text(PAD, 66, title, theme, size=40))
    y = 66
    if subtitle:
        y += 40
        body.append(text(PAD, y, subtitle, theme, size=24, fill=theme["muted"]))
    if meta:
        y += 32
        cx = PAD
        first = True
        for item in meta:
            if not first:
                cx += 16
                body.append(text(cx, y - 1, "\u2022", theme, size=15, fill=theme["muted"]))
                cx += 22
            first = False
            if item[0] == "chip":
                body.append(rect(cx, y - 14, 15, 15, item[1], rx=2))
                body.append(text(cx + 24, y, item[2], theme, size=20, fill=theme["muted"]))
                cx += 24 + tw(item[2], 20)
            else:
                body.append(text(cx, y, item[1], theme, size=20, fill=theme["muted"]))
                cx += tw(item[1], 20)
    return y + 58


def caption(body, theme, text_s, y):
    body.append(text((PLOT_X0 + PLOT_X1) / 2, y, text_s, theme, size=22,
                     fill=theme["muted"], anchor="middle"))


class LinScale:
    def __init__(self, xmax):
        self.xmax = xmax

    def __call__(self, v):
        return PLOT_X0 + (v / self.xmax) * (PLOT_X1 - PLOT_X0)


class LogScale:
    def __init__(self, xmin, xmax):
        self.lmin = math.log10(xmin)
        self.lmax = math.log10(xmax)

    def __call__(self, v):
        v = max(v, 10 ** self.lmin)
        return PLOT_X0 + (math.log10(v) - self.lmin) / (self.lmax - self.lmin) * (PLOT_X1 - PLOT_X0)


def draw_panel(body, theme, y, rows, xmap, ticks, fmt, tick_fmt=None,
               title=None, bar_h=30, row_gap=18, tag=None):
    """Draw one horizontal bar panel. rows: list of (name, value).

    Returns the y below the tick labels.
    """
    if title:
        body.append(text(PLOT_X0, y + 20, title, theme, size=22, weight="600"))
        y += 36

    tick_fmt = tick_fmt or (lambda v: f"{v:g}")
    n = len(rows)
    axis_y = y + n * bar_h + (n - 1) * row_gap + 16

    for t in ticks:
        tx = xmap(t)
        body.append(line(tx, y - 8, tx, axis_y, theme["grid"]))
        body.append(text(tx, axis_y + 30, tick_fmt(t), theme, size=17,
                         fill=theme["muted"], anchor="middle"))
    body.append(line(PLOT_X0, axis_y, PLOT_X1, axis_y, theme["axis"]))

    ry = y
    for name, value in rows:
        mid = ry + bar_h / 2
        if tag:
            body.append(text(PLOT_X0 - 24, mid - 2, name, theme, size=23, anchor="end"))
            body.append(text(PLOT_X0 - 24, mid + 16, tag.get(name, ""), theme, size=15,
                             fill=theme["muted"], anchor="end"))
        else:
            body.append(text(PLOT_X0 - 24, mid + 8, name, theme, size=23, anchor="end"))
        sj = name == "sj"
        fill = theme["sj"] if sj else theme["other"]
        x2 = xmap(value)
        body.append(rect(PLOT_X0, ry, x2 - PLOT_X0, bar_h, fill))
        body.append(text(x2 + 14, mid + 8, fmt(value), theme, size=23,
                         weight="500" if sj else "400"))
        ry += bar_h + row_gap
    return axis_y + 30


def bar_figure(path, theme, title, subtitle, meta, panels, cap,
               tick_fmt=None, tag_map=None):
    body = []
    y = header(body, theme, title, subtitle, meta)
    for i, p in enumerate(panels):
        y = draw_panel(body, theme, y, p["rows"], p["xmap"], p["ticks"], p["fmt"],
                       tick_fmt=tick_fmt, title=p.get("title"),
                       bar_h=p.get("bar_h", 30), row_gap=p.get("row_gap", 18),
                       tag=tag_map if p.get("tag") else None)
        y += 44 if i != len(panels) - 1 else 46
    caption(body, theme, cap, y)
    height = int(y + 28)
    with open(path, "w", encoding="utf-8") as f:
        f.write(svg_doc(W, height, "".join(body), theme))


def find_table(lines, heading):
    """Return the rows (list of cell lists) of the first table after a heading."""
    start = None
    for i, line in enumerate(lines):
        if line.startswith(heading):
            start = i
            break
    if start is None:
        raise SystemExit(f"heading not found in RESULTS.md: {heading}")
    i = start + 2
    rows = []
    while i < len(lines) and lines[i].lstrip().startswith("|"):
        cells = [c.strip() for c in lines[i].strip().strip("|").split("|")]
        rows.append(cells)
        i += 1
    return rows


def clean(cell):
    return cell.replace("**", "").strip().replace("`", "").strip()


def ratio(cell):
    return float(clean(cell).rstrip("x×"))


def plain(cell):
    return float(clean(cell).replace(",", ""))


DISPLAY = {
    "SJ": "sj",
    "SJ (pure Go)": "sj",
    "JSONv1": "encoding/json",
    "JSONv2": "encoding/json/v2",
    "JSONv1in2": "encoding/json (v1-in-v2)",
}

KIND = {
    "sj": "pure Go",
    "SonicJSON": "assembly",
    "JSONIterator": "pure Go",
    "SonnetJSON": "pure Go",
    "GoJSON": "pure Go",
    "encoding/json/v2": "stdlib experiment",
    "encoding/json": "stdlib",
    "encoding/json (v1-in-v2)": "stdlib experiment",
    "SegmentJSON": "pure Go",
}


def display_name(cell):
    n = clean(cell)
    return DISPLAY.get(n, n)


def parse_duration(cell):
    """Parse a duration cell such as '296 µs' or '1.31 ms' into microseconds."""
    c = clean(cell)
    if c.endswith("µs"):
        return float(c[:-2].strip())
    if c.endswith("ms"):
        return float(c[:-2].strip()) * 1000.0
    raise ValueError("unexpected duration: " + cell)


def fastmode_figure(path, theme, rows):
    data = []
    for row in rows:
        label = clean(row[0])
        if " to " in row[1] or " to " in row[2] or not row[1] or not row[2]:
            continue
        data.append((label, parse_duration(row[1]), parse_duration(row[2])))

    body = []
    meta = [
        ("chip", theme["other"], "compatible default (1.00x)"),
        ("chip", theme["sj"], "opt-in fast mode"),
    ]
    y = header(body, theme, "Fast mode against the compatible default",
               "Time of the fast entry point as a share of the default time.", meta)
    y += 14
    bar_h = 22
    pair_gap = 6
    group_gap = 26
    ticks = [0, 0.25, 0.5, 0.75, 1.0]
    x0, x1 = 520, W - 130
    xmap = lambda v: x0 + v * (x1 - x0)
    axis_y = y + len(data) * (2 * bar_h + pair_gap + group_gap) - group_gap + 16
    for t in ticks:
        tx = xmap(t)
        body.append(line(tx, y - 8, tx, axis_y, theme["grid"]))
        body.append(text(tx, axis_y + 30, f"{t:g}", theme, size=17,
                         fill=theme["muted"], anchor="middle"))
    body.append(line(x0, axis_y, x1, axis_y, theme["axis"]))

    ry = y
    for label, default, fast in data:
        share = fast / default
        mid = ry + bar_h + pair_gap / 2
        body.append(text(x0 - 24, mid + 8, label, theme, size=23, anchor="end"))
        body.append(rect(x0, ry, x1 - x0, bar_h, theme["other"]))
        body.append(text(x1 + 14, ry + bar_h - 5, "1.00x", theme, size=21,
                         fill=theme["muted"]))
        fy = ry + bar_h + pair_gap
        fx = xmap(share)
        body.append(rect(x0, fy, fx - x0, bar_h, theme["sj"]))
        body.append(text(fx + 14, fy + bar_h - 5,
                         f"{share:.2f}x  ({share * 100 - 100:+.0f}%)", theme,
                         size=21, weight="500"))
        ry += 2 * bar_h + pair_gap + group_gap
    y = axis_y + 30 + 46
    caption(body, theme, "Time as a share of the compatible default (lower is better)", y)
    height = int(y + 28)
    with open(path, "w", encoding="utf-8") as f:
        f.write(svg_doc(W, height, "".join(body), theme))


def scorecard(path, theme, datasets, cols, values, rivals, wins):
    body = []
    meta = [
        ("chip", theme["win_bg"], "sj is fastest: ratio only"),
        ("chip", theme["lose_bg"], "the named rival is faster"),
        ("t", f"sj fastest in {wins} of {len(datasets) * len(cols[0])} cells"),
    ]
    y = header(body, theme, "Per-dataset results",
               "sj time divided by the fastest rival time in each cell. "
               "A blue cell means sj is fastest in that cell.", meta)

    left = 230
    col_w = 168
    gap = 6
    cell_h = 66
    y0 = y + 40
    group_w = 2 * (col_w + gap) - gap

    type_names = []
    for t in cols[0]:
        if not type_names or type_names[-1] != t:
            type_names.append(t)
    for k, tname in enumerate(type_names):
        cx = left + k * (group_w + gap) + group_w / 2
        body.append(text(cx, y0 - 26, tname, theme, size=22, weight="600", anchor="middle"))
    for i, op in enumerate(cols[1]):
        cx = left + i * (col_w + gap) + col_w / 2
        body.append(text(cx, y0, op, theme, size=17, fill=theme["muted"], anchor="middle"))

    cell_y0 = y0 + 16
    for r, ds in enumerate(datasets):
        cy = cell_y0 + r * (cell_h + gap)
        body.append(text(left - 20, cy + cell_h / 2 + 8, ds, theme, size=23, anchor="end"))
        for c in range(len(cols[0])):
            v = values[r][c]
            won = v < 1.0
            if won:
                fill, fg = theme["win_bg"], theme["win_fg"]
            else:
                fill, fg = theme["lose_bg"], theme["lose_fg"]
            cx = left + c * (col_w + gap)
            body.append(rect(cx, cy, col_w, cell_h, fill, rx=3))
            if won:
                body.append(text(cx + col_w / 2, cy + cell_h / 2 + 8,
                                 f"{v:.2f}\u00d7", theme, size=26,
                                 fill=fg, anchor="middle", weight="600"))
            else:
                body.append(text(cx + col_w / 2, cy + 30, f"{v:.2f}\u00d7", theme,
                                 size=24, fill=fg, anchor="middle", weight="600"))
                body.append(text(cx + col_w / 2, cy + 52, rivals[r][c], theme, size=15,
                                 fill=fg, anchor="middle"))
    fy = cell_y0 + len(datasets) * (cell_h + gap) - gap + 46
    body.append(line(left, fy - 14, W - 40, fy - 14, theme["grid"]))
    body.append(text(left, fy + 20, "Note on the 6 RawValue Marshal cells (JSONIterator):",
                     theme, size=21, weight="600"))
    notes = [
        "The value is a pre-encoded JSON blob: a jsontext.Value or a json.RawMessage. There is no struct reflection and no map ordering in this cell.",
        "JSONIterator copies the bytes back and runs no checks, so its time is close to a plain memcpy.",
        "sj validates the JSON grammar, compacts whitespace, HTML-escapes <, >, &, U+2028 and U+2029, and",
        "returns MarshalerError on invalid output. encoding/json requires all of this work. The audits in",
        "section 3 of RESULTS.md depend on it: go-openapi and slack-go expect an error for invalid raw output.",
        "sj does all five steps in one pass at 2.2 to 4.1 GB/s and is 1.5 to 5.4x faster than encoding/json",
        "in these cells. json.MarshalFast skips the check and lands within 1 to 9% of JSONIterator.",
    ]
    ny = fy + 52
    for i, note in enumerate(notes):
        body.append(text(left, ny, note, theme, size=17.5, fill=theme["muted"]))
        ny += 26
    height = int(ny + 10)
    with open(path, "w", encoding="utf-8") as f:
        f.write(svg_doc(W, height, "".join(body), theme))


def render_all(theme, lines, tables):
    sfx = theme["suffix"]

    def out(name):
        return os.path.join(OUT_DIR, name + sfx + ".svg")

    overall, op_rows, type_rows, stream, cell_rows, fast_rows = tables
    meta = [
        ("t", "Apple M5 Pro"),
        ("t", "Go 1.27.4"),
        ("t", "GOMAXPROCS=1"),
        ("t", "CGO_ENABLED=0"),
        ("t", "jsonbench harness"),
    ]

    overall_data = []
    for row in overall:
        overall_data.append((display_name(row[0]), ratio(row[1]), ratio(row[2]), ratio(row[3])))
    order = [n for n, _, _, _ in sorted(overall_data, key=lambda x: x[1])]
    by_name = {n: (ns, mem, alloc) for n, ns, mem, alloc in overall_data}
    ticks = [0, 0.25, 0.5, 0.75, 1.0, 1.25]

    rows = [(n, by_name[n][0]) for n in order]
    bar_figure(
        out("bench-overall"), theme,
        "Speed relative to encoding/json",
        "Geomean ns/op over 324 jsonbench cells: 6 datasets, 3 value types and 2 operations.",
        meta,
        [{"rows": rows, "xmap": LinScale(1.25), "ticks": ticks,
          "fmt": lambda v: f"{v:.2f}\u00d7", "tag": True}],
        "Time relative to encoding/json (lower is better)",
        tag_map=KIND,
    )

    alloc_order = sorted(order, key=lambda n: by_name[n][2])
    rows = [(n, by_name[n][2]) for n in alloc_order]
    bar_figure(
        out("bench-alloc"), theme,
        "Allocations relative to encoding/json",
        "Geomean allocations per operation over the same 324 cells.",
        meta,
        [{"rows": rows, "xmap": LogScale(0.1, 20),
          "ticks": [0.1, 0.2, 0.5, 1, 2, 5, 10, 20],
          "fmt": lambda v: f"{v:.2f}\u00d7"}],
        "Allocations relative to encoding/json, log scale (lower is better)",
    )

    op_map = {display_name(r[0]): (ratio(r[1]), ratio(r[2])) for r in op_rows}
    panels = []
    for i, op in enumerate(("Marshal", "Unmarshal")):
        rows = [(n, op_map[n][i]) for n in order if n in op_map]
        panels.append({"title": op, "rows": rows, "xmap": LinScale(1.3),
                       "ticks": ticks, "fmt": lambda v: f"{v:.2f}\u00d7",
                       "bar_h": 24, "row_gap": 13})
    bar_figure(
        out("bench-operation"), theme,
        "Geomean by operation",
        "ns/op relative to encoding/json, for each operation.",
        meta, panels,
        "Time relative to encoding/json (lower is better)",
    )

    type_map = {display_name(r[0]): (ratio(r[1]), ratio(r[2]), ratio(r[3])) for r in type_rows}
    panels = []
    for i, typ in enumerate(("Concrete", "Interface", "RawValue")):
        rows = [(n, type_map[n][i]) for n in order if n in type_map]
        panels.append({"title": typ, "rows": rows, "xmap": LinScale(1.6),
                       "ticks": [0, 0.25, 0.5, 0.75, 1.0, 1.25, 1.5],
                       "fmt": lambda v: f"{v:.2f}\u00d7", "bar_h": 24, "row_gap": 13})
    bar_figure(
        out("bench-type"), theme,
        "Geomean by value type",
        "ns/op relative to encoding/json, for each value type.",
        meta, panels,
        "Time relative to encoding/json (lower is better)",
    )

    stream_data = []
    for row in stream:
        stream_data.append((display_name(row[0]), plain(row[1]), plain(row[4])))
    stream_order = [n for n, _, _ in sorted(stream_data, key=lambda x: -x[1])]
    smap = {n: (enc, dec) for n, enc, dec in stream_data}
    panels = []
    for i, op in enumerate(("Encode", "Decode")):
        rows = [(n, smap[n][i]) for n in stream_order]
        panels.append({"title": op, "rows": rows, "xmap": LinScale(3600),
                       "ticks": [0, 1000, 2000, 3000],
                       "fmt": lambda v: f"{v:,.0f}", "bar_h": 24, "row_gap": 13})
    bar_figure(
        out("bench-streaming"), theme,
        "Streaming throughput",
        "BenchmarkStreaming: 100k small objects, about 6.47 MB per operation.",
        meta, panels,
        "Throughput in MB/s (higher is better)",
    )

    datasets = []
    cols = ([], [])
    lookup = {}
    for row in cell_rows:
        ds, typ, op = clean(row[0]), clean(row[1]), clean(row[2])
        rival = clean(row[6]).split()[0]
        val = clean(row[7]).rstrip("*")
        if ds not in datasets:
            datasets.append(ds)
        cols[0].append(typ)
        cols[1].append(op)
        lookup[(ds, typ, op)] = (float(val), rival)
    values = []
    rivals = []
    for ds in datasets:
        vrow, rrow = [], []
        for typ in ("Concrete", "Interface", "RawValue"):
            for op in ("Marshal", "Unmarshal"):
                v, rival = lookup[(ds, typ, op)]
                vrow.append(v)
                rrow.append(rival)
        values.append(vrow)
        rivals.append(rrow)
    wins = sum(1 for v, _ in lookup.values() if v < 1.0)
    scorecard(out("bench-cells"), theme, datasets,
              (cols[0][:6], cols[1][:6]), values, rivals, wins)

    fastmode_figure(out("bench-fastmode"), theme, fast_rows)


def main():
    if not os.path.exists(RESULTS_MD):
        sys.exit(f"missing {RESULTS_MD}")
    os.makedirs(OUT_DIR, exist_ok=True)
    lines = open(RESULTS_MD, encoding="utf-8").read().splitlines()

    tables = (
        find_table(lines, "| Implementation | ns/op | B/op | allocs/op |"),
        find_table(lines, "| Implementation | Marshal | Unmarshal |"),
        find_table(lines, "| Implementation | Concrete | Interface | RawValue |"),
        find_table(lines, "| Implementation | Encode MB/s |"),
        find_table(lines, "| Dataset | Type | Op | SJ | vs v1 | allocs | Best rival | SJ/rival |"),
        find_table(lines, "| Cell | Default | Fast | Delta | Rival after fast mode |"),
    )

    render_all(LIGHT, lines, tables)
    render_all(DARK, lines, tables)

    print("wrote charts to", OUT_DIR)


if __name__ == "__main__":
    main()
