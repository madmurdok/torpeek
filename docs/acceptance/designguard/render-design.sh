#!/bin/bash
# TOR-265: render every accepted template twice - on the stylesheets it was
# drawn on (A) and on the ones Claude Design serves today (B) - and write the
# censuses gen_inherited.py reads. See docs/acceptance/DESIGNGUARD.md.
#
#   render-design.sh <design-root> <data-out-dir>
#
# <design-root> is laid out by design-root.sh and served over HTTP on
# $DESIGN_HTTP (e.g. 127.0.0.1:18391); a dedicated headless Chrome listens on
# $CDP_PORT. Both are started and stopped by hand (docs/acceptance/DESIGNGUARD.md).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
data=$2
mkdir -p "$data"
: "${DESIGN_HTTP:?set DESIGN_HTTP to host:port of the static server over <design-root>}"
: "${CDP_PORT:?set CDP_PORT}"

PSRT='{"hover":[".run-row",".run-cancel",".run-priority",".run-grid-head",".col-resizer"],"focus-visible":[".run-cancel",".run-priority",".run-grid-head",".run-row-main"]}'
PSFL='{"hover":[".picker-all",".picker-clear",".picker-open",".picker-file"],"focus-visible":[".picker-all",".picker-open","input[type=checkbox]",".picker-clear"]}'
PSFD='{"hover":[".thumb",".thumb-delete",".file-regen-go",".file-compare",".meta-toggle",".file-links a"],"focus-visible":[".thumb",".meta-toggle",".file-regen-count",".file-regen-go",".file-compare"]}'
PSRD='{"hover":[".run-again-toggle",".run-again-go",".run-detail-cancel",".torrent-send",".torrent-save",".picker-open"],"focus-visible":[".run-again-toggle",".run-again-go",".run-detail-cancel",".torrent-send",".torrent-save"]}'
PSFP='{"hover":[".lightbox-close",".lightbox-view"],"focus-visible":[".lightbox-close",".lightbox-view"]}'
PSCO='{"hover":[".compare-step",".compare-flip",".lightbox-close",".compare-pick",".compare-stage"],"focus-visible":[".compare-pick",".compare-stage",".compare-flip",".compare-step",".lightbox-close"]}'

one() { # name template root pseudo [prep]
  local name=$1 tpl=$2 root=$3 ps=$4 prep=${5:-}
  for n in A B; do
    python3 "$here/render.py" nav "http://$DESIGN_HTTP/design-$n/templates/$tpl" 6000
    if [ -n "$prep" ]; then python3 "$here/render.py" js "$here/$prep"; fi
    python3 "$here/render.py" measure "$root" "$data/design-$n-$name.json" "$ps"
    python3 "$here/render.py" origins "$root" "$data/design-$n-$name.origins.json"
  done
}
one runtable runtable-a1/RunTableA1.dc.html .runs "$PSRT"
one filelist filelist-c/FileListC.dc.html .picker "$PSFL"
one filedetail filedetail-plate/FileDetailPlate.dc.html .file-detail "$PSFD"
one rundetail rundetail-b2/RunDetailB2.dc.html .run-detail "$PSRD"
one framepanel framepanel-hud-a/FramePanelHudA.dc.html dialog.lightbox "$PSFP" open-framepanel.js
one compare compare-hud-a/CompareHudA.dc.html dialog.compare "$PSCO"
