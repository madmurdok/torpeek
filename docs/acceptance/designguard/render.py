#!/usr/bin/env python3
"""TOR-265's render driver: TOR-256's census, on top of cdp233.py's stdlib WebSocket.

  render.py nav <url> [settle_ms]
  render.py js <file.js>                 file body runs inside an async function
  render.py measure <root-selector> <out.json> [pseudo-states-json]
      runs measure.js over every element under the root; with pseudo states
      ({"hover": [sel, ...], "focus-visible": [sel, ...]}) each matching
      element is forced into the state with CSS.forcePseudoState (hover on its
      ancestors too, as a pointer does) and its subtree measured again.
  render.py origins <root-selector> <out.json>
      for every element under the root, the declaration that wins each
      property in props.json: stylesheet URL, line, selector, declaration.

CDP_PORT selects the browser's debugging port. Only the standard library.
"""
import base64, json, os, sys, time, types

HERE = os.path.dirname(os.path.abspath(__file__))
if "CDP_PORT" not in os.environ:
    raise SystemExit("set CDP_PORT to the debugging port of the Chrome you started for this")
# cdp233.py runs main() at import; load its classes without running it.
_src = open(os.path.join(HERE, "..", "cdp233.py")).read()
assert _src.rstrip().endswith("main()")
cdp233 = types.ModuleType("cdp233")
exec(compile(_src.rstrip()[:-len("main()")], "cdp233.py", "exec"), cdp233.__dict__)


def ev(ws, expr):
    r = ws.call("Runtime.evaluate", {"expression": expr, "awaitPromise": True,
                                     "returnByValue": True, "timeout": 100000})
    if r.get("exceptionDetails"):
        raise RuntimeError(json.dumps(r["exceptionDetails"])[:3000])
    return r.get("result", {}).get("value")


def run_js(ws, path, arg=None):
    return ev(ws, "(async (ARG) => { %s })(%s)" % (open(path).read(), json.dumps(arg)))


INHERITED = {"color", "font-family", "font-size", "font-weight", "font-style", "letter-spacing", "text-transform",
             "line-height", "text-align", "white-space", "cursor", "visibility", "fill", "stroke", "text-shadow",
             "accent-color"}


def candidates(prop):
    c = [prop]
    parts = prop.split("-")
    if prop.startswith("border-") and len(parts) == 3:
        c += ["border-" + parts[2], "border-" + parts[1], "border"]
    if prop.startswith("border-") and prop.endswith("-radius"):
        c += ["border-radius"]
    if parts[0] in ("padding", "margin") and len(parts) == 2:
        c += [parts[0], parts[0] + ("-inline" if parts[1] in ("left", "right") else "-block")]
    if prop.startswith("outline-"):
        c += ["outline"]
    if prop.startswith("background-"):
        c += ["background"]
    if prop in ("font-family", "font-size", "font-weight", "font-style", "line-height"):
        c += ["font"]
    if prop in ("row-gap", "column-gap"):
        c += ["gap"]
    if prop in ("text-decoration-line", "text-decoration-color"):
        c += ["text-decoration"]
    return c


def winner(sheets, rules, prop, inline=None):
    best = None
    names = candidates(prop)
    seq = list(rules)
    if inline:
        seq.append({"rule": {"origin": "inline", "selectorList": {"text": "style=\"\""}, "style": inline}})
    for rm in seq:
        rule = rm["rule"]
        st = rule.get("style") or {}
        for cp in st.get("cssProperties", []):
            if cp.get("name") not in names or not cp.get("parsedOk", True) or cp.get("disabled"):
                continue
            imp = bool(cp.get("important"))
            if best is None or imp or not best["important"]:
                rng = cp.get("range")
                if not rng:
                    for sh in st.get("cssProperties", []):
                        if sh.get("range") and sh.get("name") in names:
                            rng, cp = sh["range"], sh
                            break
                rng = rng or st.get("range") or {}
                best = {"important": imp, "origin": rule.get("origin"),
                        "sheet": sheets.get(st.get("styleSheetId"), rule.get("origin")),
                        "line": (rng.get("startLine", -1) + 1) if rng else None,
                        "endLine": (rng.get("endLine", -1) + 1) if rng else None,
                        "selector": rule.get("selectorList", {}).get("text"),
                        "decl": cp.get("name") + ": " + cp.get("value", "")}
    return best


def origins(ws, root, out):
    n = ev(ws, """(() => { let n = 0; const roots = [...document.querySelectorAll(%s)];
      for (const r of roots) for (const el of [r, ...r.querySelectorAll('*')]) {
        if (['SCRIPT','STYLE','TEMPLATE','OPTION','BR'].includes(el.tagName)) continue;
        el.setAttribute('data-t256-q', String(n++)); }
      return n; })()""" % json.dumps(root))
    ws.call("DOM.enable")
    ws.next_id += 1
    mid = ws.next_id
    ws.send({"id": mid, "method": "CSS.enable", "params": {}})
    sheets = {}

    def note(msg):
        if msg.get("method") == "CSS.styleSheetAdded":
            h = msg["params"]["header"]
            sheets[h["styleSheetId"]] = h.get("sourceURL") or ("inline:" + h.get("origin", ""))

    while True:
        msg = ws.recv()
        note(msg)
        if msg.get("id") == mid:
            break
    t_end = time.time() + 1.0
    ws.sock.settimeout(0.3)
    try:
        while time.time() < t_end:
            note(ws.recv())
    except Exception:
        pass
    ws.sock.settimeout(120)
    doc = ws.call("DOM.getDocument", {"depth": 0})
    nids = ws.call("DOM.querySelectorAll", {"nodeId": doc["root"]["nodeId"], "selector": "[data-t256-q]"})["nodeIds"]
    props = json.load(open(os.path.join(HERE, "props.json")))
    result = {}
    for nid in nids:
        attrs = ws.call("DOM.getAttributes", {"nodeId": nid})["attributes"]
        q = dict(zip(attrs[0::2], attrs[1::2])).get("data-t256-q")
        try:
            ms = ws.call("CSS.getMatchedStylesForNode", {"nodeId": nid})
        except Exception as e:
            result[q] = {"error": str(e)}
            continue
        rec = {}
        for prop in props:
            w = winner(sheets, ms.get("matchedCSSRules", []), prop, ms.get("inlineStyle"))
            if w is None and prop in INHERITED:
                for depth, inh in enumerate(ms.get("inherited", []), 1):
                    w = winner(sheets, inh.get("matchedCSSRules", []), prop, inh.get("inlineStyle"))
                    if w:
                        w["inheritedFrom"] = depth
                        break
            if w:
                rec[prop] = w
        result[q] = rec
    ev(ws, "document.querySelectorAll('[data-t256-q]').forEach(e => e.removeAttribute('data-t256-q'))")
    json.dump({"sheets": sheets, "count": n, "els": result}, open(out, "w"), indent=0)
    print("wrote", out, n, "elements")


def measure(ws, root, out, pseudo):
    mjs = os.path.join(HERE, "measure.js")
    res = {"base": run_js(ws, mjs, {"root": root}), "forced": []}
    if pseudo:
        ws.call("DOM.enable")
        ws.call("CSS.enable")
    for state, sels in pseudo.items():
        for sel in sels:
            count = ev(ws, "document.querySelectorAll(%s).length" % json.dumps(sel))
            for i in range(count):
                ok = ev(ws, """(() => { const el = document.querySelectorAll(%s)[%d]; if (!el) return false;
                  el.setAttribute('data-t256-forced', '1');
                  if (%s) for (let p = el.parentElement; p; p = p.parentElement) p.setAttribute('data-t256-anc', '1');
                  return true; })()""" % (json.dumps(sel), i, "true" if state == "hover" else "false"))
                if not ok:
                    continue
                doc = ws.call("DOM.getDocument", {"depth": 0})
                nids = ws.call("DOM.querySelectorAll", {"nodeId": doc["root"]["nodeId"],
                                                        "selector": "[data-t256-forced],[data-t256-anc]"})["nodeIds"]
                for nid in nids:
                    ws.call("CSS.forcePseudoState", {"nodeId": nid, "forcedPseudoClasses": [state]})
                time.sleep(0.6)
                m = run_js(ws, mjs, {"root": "[data-t256-forced]", "ctxRoot": root, "state": state})
                for nid in nids:
                    ws.call("CSS.forcePseudoState", {"nodeId": nid, "forcedPseudoClasses": []})
                ev(ws, "document.querySelectorAll('[data-t256-forced],[data-t256-anc]').forEach(e => "
                       "{ e.removeAttribute('data-t256-forced'); e.removeAttribute('data-t256-anc'); })")
                res["forced"].append({"state": state, "selector": sel, "index": i, "m": m})
    json.dump(res, open(out, "w"), indent=1, ensure_ascii=False)
    print("wrote", out, len(res["base"]["els"]), "elements,", len(res["forced"]), "forced")


def main():
    cmd = sys.argv[1]
    ws = cdp233.page_ws()
    if cmd == "nav":
        ws.call("Page.enable")
        ws.call("Page.navigate", {"url": sys.argv[2]})
        time.sleep(int(sys.argv[3]) / 1000 if len(sys.argv) > 3 else 3)
        print(ev(ws, "document.readyState + ' ' + location.href"))
    elif cmd == "js":
        v = run_js(ws, sys.argv[2])
        print(v if isinstance(v, str) else json.dumps(v, ensure_ascii=False))
    elif cmd == "measure":
        measure(ws, sys.argv[2], sys.argv[3], json.loads(sys.argv[4]) if len(sys.argv) > 4 else {})
    elif cmd == "origins":
        origins(ws, sys.argv[2], sys.argv[3])
    else:
        raise SystemExit("unknown command " + cmd)


if __name__ == "__main__":
    main()
