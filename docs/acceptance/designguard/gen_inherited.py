#!/usr/bin/env python3
"""TOR-265: write docs/templates/inherited/ from a render of the accepted templates.

A template writes the declarations it CHANGES. Everything else it draws in
the stylesheets of the day it was drawn on - runtable-a1 says of its badges
"every state's colours are left exactly as table.css sets them" - so that
part of the design lives in the render, not in its CSS. This script makes it
explicit: for every element a template draws, every compared property whose
winning declaration came from a repo stylesheet (not the template's own
patch, not the card's inline scaffolding, not the user agent) is written out
as a rule, with the file and line it came from.

Inputs (see docs/acceptance/DESIGNGUARD.md for how to produce them):

  --data DIR   the render's censuses, named as TOR-256's rig names them:
               design-A-<component>.json          computed values (measure.js),
                                                  base state and forced states
               design-A-<component>.origins.json  the winning declaration per
                                                  element and property (render.py
                                                  origins), base state
               design-B-<component>.json / .origins.json, the same template
                                                  rendered on the stylesheets
                                                  Claude Design serves today
  --baseline   the commit whose stylesheets the templates were drawn on
               (ace183e; docs/acceptance/DESIGNGUARD.md says how that was established)
  --out DIR    docs/templates/inherited

Only Python's standard library and git are used.
"""
import argparse
import collections
import json
import os
import re
import subprocess

# Component census name -> accepted template folder. accordion-scale is not
# here: its card is a report drawn in inline styles, on no torpeek class, so
# there is nothing it inherits from a stylesheet (docs/acceptance/DESIGNGUARD.md).
COMPONENTS = [
    ("runtable", "runtable-a1"),
    ("rundetail", "rundetail-b2"),
    ("filelist", "filelist-c"),
    ("filedetail", "filedetail-plate"),
    ("framepanel", "framepanel-hud-a"),
    ("compare", "compare-hud-a"),
]

# The computed properties whose winning declarations are recorded. The Go
# guard decides which DECLARED properties it compares; this list only has to
# be a superset of what those declarations can set.
COMPUTED = [
    "color", "background-color", "background-image",
    "border-top-color", "border-right-color", "border-bottom-color", "border-left-color",
    "outline-color", "text-decoration-color", "box-shadow", "text-shadow", "fill", "stroke",
    "font-family", "font-size", "font-weight", "font-style", "letter-spacing", "text-transform",
    "border-top-left-radius", "border-top-right-radius", "border-bottom-right-radius",
    "border-bottom-left-radius", "clip-path", "outline-offset",
]
STATES = (":hover", ":focus-visible", ":focus", ":active")
SHEETS = ["tokens.css", "base.css", "intake.css", "table.css", "detail.css",
          "filelist.css", "framepanel.css", "compare.css"]


def norm(v):
    return " ".join(v.split())


def split_compounds(sel):
    sel = norm(sel)
    for c in (">", "+", "~"):
        sel = sel.replace(c, " %s " % c)
    return [p for p in sel.split() if p not in (">", "+", "~")]


def last_compound_matches(sel, el):
    """Does the selector's own target compound fit the element? Classes,
    tag and attribute equalities are checked; pseudo-classes are not (a
    base-state census cannot tell them apart, and the rule already won)."""
    last = split_compounds(sel)[-1]
    last = re.sub(r"::?[a-z-]+(\([^)]*\))?", "", last)
    tag, classes = el["cls"].split(".")[0], set(el["cls"].split(".")[1:])
    m = re.match(r"^([a-zA-Z][a-zA-Z0-9-]*)?", last)
    if m.group(1) and m.group(1).lower() != tag:
        return False
    if not set(re.findall(r"\.([A-Za-z0-9_-]+)", last)) <= classes:
        return False
    for name, val in re.findall(r"\[([a-z-]+)=\"?([^\]\"]*)\"?\]", last):
        if el["attrs"].get(name) != val:
            return False
    return True


def parse_flat(text):
    """(selector, [(prop, value)]) for every rule, at-rule bodies included."""
    text = re.sub(r"/\*.*?\*/", lambda m: re.sub(r"[^\n]", " ", m.group(0)), text, flags=re.S)
    out, pos = [], 0
    while True:
        o = text.find("{", pos)
        if o < 0:
            break
        c = text.find("}", pos)
        if 0 <= c < o:
            pos = c + 1
            continue
        pre = text[pos:o].strip()
        if pre.startswith("@"):
            pos = o + 1
            continue
        e = text.find("}", o)
        body = text[o + 1:e]
        decls = []
        for d in body.split(";"):
            if ":" in d:
                p, v = d.split(":", 1)
                if p.strip() and v.strip():
                    decls.append((p.strip(), norm(v)))
        for s in pre.split(","):
            if s.strip():
                out.append((norm(s), decls))
        pos = e + 1
    return out


def state_base(sel):
    base = sel
    for s in STATES:
        base = base.replace(s, "")
    base = re.sub(r":not\(:disabled\)", "", base)
    return norm(base), base != sel


def load(path):
    with open(path) as f:
        return json.load(f)


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--data", required=True)
    ap.add_argument("--baseline", default="ace183e")
    ap.add_argument("--today", default="a117202")
    ap.add_argument("--out", required=True)
    args = ap.parse_args()

    sheets = {}
    for name in SHEETS:
        sheets[name] = subprocess.run(
            ["git", "show", "%s:internal/web/assets/%s" % (args.baseline, name)],
            check=True, capture_output=True, text=True).stdout

    os.makedirs(args.out, exist_ok=True)
    summary = []
    for comp, folder in COMPONENTS:
        ma = load(os.path.join(args.data, "design-A-%s.json" % comp))
        oa = load(os.path.join(args.data, "design-A-%s.origins.json" % comp))["els"]
        mb = load(os.path.join(args.data, "design-B-%s.json" % comp))
        ob = load(os.path.join(args.data, "design-B-%s.origins.json" % comp))["els"]
        els_a, els_b = ma["base"]["els"], mb["base"]["els"]

        # (sheet, line, selector, prop, value) -> {elements, today}
        rules = collections.OrderedDict()
        two = collections.OrderedDict()
        for q, rec in oa.items():
            i = int(q)
            el = els_a[i]
            elb = els_b[i] if i < len(els_b) and els_b[i]["key"] == el["key"] else None
            for cp in COMPUTED:
                w = rec.get(cp)
                if not w or "inheritedFrom" in w or not (w.get("sheet") or "").startswith("http"):
                    continue
                if "/templates/" in w["sheet"]:
                    continue
                sheet = w["sheet"].rsplit("/", 1)[-1]
                prop, value = w["decl"].split(":", 1)
                prop, value = prop.strip(), norm(value)
                sels = [s for s in (norm(x) for x in w["selector"].split(",")) if last_compound_matches(s, el)]
                if not sels:
                    raise SystemExit("%s: no selector of %r fits %s" % (comp, w["selector"], el["cls"]))
                wb = ob.get(q, {}).get(cp) if elb else None
                today = None
                if wb and "inheritedFrom" not in wb:
                    pb, vb = wb["decl"].split(":", 1)
                    today = "%s: %s" % (pb.strip(), norm(vb))
                label = el["cls"] + el.get("sattrs", "")
                for s in sels:
                    key = (sheet, w["line"], s, prop, value)
                    same = today == "%s: %s" % (prop, value)
                    bucket = rules if same else two
                    r = bucket.setdefault(key, {"els": collections.Counter(), "today": set()})
                    r["els"][label] += 1
                    if not same:
                        r["today"].add(today or "(no declaration of its own)")

        # States a base-state census cannot see: a baseline rule that is the
        # SAME selector as a recorded one plus :hover/:focus-visible, kept only
        # where the forced-state census of this render agrees with it.
        recorded = {(k[2]) for k in rules}
        forced = collections.defaultdict(list)
        for f in ma["forced"]:
            forced[f["state"]].extend(f["m"]["els"])
        states = collections.OrderedDict()
        unverified = []
        for sheet, text in sheets.items():
            for sel, decls in parse_flat(text):
                base, is_state = state_base(sel)
                if not is_state or base not in recorded:
                    continue
                state = next(s for s in STATES if s in sel)[1:]
                hits = [e for e in forced.get(state, []) if last_compound_matches(base, e)]
                for prop, value in decls:
                    if prop not in ("outline", "outline-offset", "outline-color", "background", "background-color",
                                    "color", "border-color", "box-shadow", "text-decoration-color"):
                        continue
                    ok = bool(hits) and all(state_value_agrees(prop, value, e, text_tokens(sheets)) for e in hits)
                    if ok:
                        states.setdefault((sheet, sel, prop, value), len(hits))
                    else:
                        unverified.append((sheet, sel, prop, value, len(hits)))

        path = os.path.join(args.out, folder + ".css")
        with open(path, "w") as f:
            f.write(HEADER % {"folder": folder, "comp": comp, "baseline": args.baseline, "today": args.today})
            for (sheet, line, sel, prop, value), r in rules.items():
                els = ", ".join("%s x%d" % (k, n) if n > 1 else k for k, n in sorted(r["els"].items()))
                f.write("/* %s:%s at %s - drawn on %s */\n%s { %s: %s; }\n" % (sheet, line, args.baseline, els, sel, prop, value))
            if states:
                f.write("\n/* STATES, from the baseline sheets, each confirmed by the render's forced-state census. */\n")
                for (sheet, sel, prop, value), n in states.items():
                    f.write("/* %s at %s - forced on %d element(s) */\n%s { %s: %s; }\n" % (sheet, args.baseline, n, sel, prop, value))
            if two or unverified:
                f.write(TWO_HEADER)
                for (sheet, line, sel, prop, value), r in two.items():
                    f.write("   %s { %s: %s; }   (%s:%s)\n       Claude Design today: %s\n" % (
                        sel, prop, value, sheet, line, "; ".join(sorted(r["today"]))))
                for sheet, sel, prop, value, n in unverified:
                    f.write("   %s { %s: %s; }   (%s, a state the render did not confirm on %d element(s))\n" % (
                        sel, prop, value, sheet, n))
                f.write("*/\n")
        summary.append((folder, len(rules), len(states), len(two), len(unverified)))
    for row in summary:
        print("%-18s rules %3d  states %2d  two-readings %2d  unverified-states %2d" % row)


_TOKENS = {}


def text_tokens(sheets):
    if not _TOKENS:
        for m in re.finditer(r"(--[a-z0-9-]+):\s*([^;]+);", sheets["tokens.css"]):
            _TOKENS.setdefault(m.group(1), norm(m.group(2)))
    return _TOKENS


def hex_rgb(h):
    h = h.lstrip("#")
    if len(h) == 3:
        h = "".join(c * 2 for c in h)
    return "rgb(%d, %d, %d)" % (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16))


def state_value_agrees(prop, value, el, tokens):
    """Does the forced census show this declaration's value? Only the parts
    that can be read back without a CSS engine are checked: an outline
    offset, and a colour given as one var() of a hex token."""
    p = el["p"]
    if prop in ("outline", "outline-offset"):
        off = value if prop == "outline-offset" else None
        if off is None:
            col = re.search(r"var\((--[a-z0-9-]+)\)", value)
            if not col or not tokens.get(col.group(1), "").startswith("#"):
                return False
            return p["outline-style"] != "none" and p["outline-color"] == hex_rgb(tokens[col.group(1)])
        return p["outline-offset"] == off
    col = re.fullmatch(r"var\((--[a-z0-9-]+)\)", value)
    if not col or not tokens.get(col.group(1), "").startswith("#"):
        return False
    want = hex_rgb(tokens[col.group(1)])
    field = {"background": "background-color", "border-color": "border-top-color"}.get(prop, prop)
    return p.get(field) == want


HEADER = """/* GENERATED - docs/acceptance/designguard/gen_inherited.py; do not edit by hand.

   What %(folder)s draws and does not write: the declarations its render took
   from torpeek's own stylesheets at %(baseline)s, the commit the templates
   were drawn on. The template's own patch is the specification for what it
   writes; this file is the specification for what it left to the stylesheet
   of its day (TOR-265, owner 2026-09-14: the accepted design is the
   specification of appearance). Census: %(comp)s.

   Only declarations that read the same when the template is rendered on the
   stylesheets Claude Design serves today (%(today)s) are rules here; the ones
   that read two ways are listed at the end, not guarded, because the design
   itself does not say which reading it means.

   internal/web/designadherence_test.go reads these rules as design rules
   BELOW every accepted template: a template that writes the same selector
   and property wins over this file. */

"""

TWO_HEADER = """
/* NOT GUARDED, and listed so the gap is visible.

   First, declarations that READ TWO WAYS: the template renders them one way
   on the stylesheets it was drawn on and another on the ones Claude Design
   serves today. The design does not say which reading it means; the owner
   decides. Then state rules the render did NOT CONFIRM: a template rule or
   another stylesheet rule wins in that state, or the state was not forced.

"""

if __name__ == "__main__":
    main()
