#!/bin/bash
# TOR-265: lay out the two design roots the templates are rendered from, the
# way Claude Design's "torpeek ui" project lays them out: the stylesheets and
# modules at the project root, the templates under templates/<folder>/, whose
# ds-base.js loads ../../tokens.css, base.css, styles.css, framepanel.css and
# _ds_bundle.js.
#
#   design-root.sh <out-dir> <support.js>
#
#   design-A  torpeek's assets and export styles.css at ace183e - the commit
#             the templates landed in, the stylesheets they were drawn on
#   design-B  the same at a117202 - the stylesheets Claude Design serves today
#
# <support.js> is Claude Design's dc runtime (69150 bytes, sha1
# 2e38395c4a4ac9dd45b360554b9b99ba5a509250), which the repo does not carry:
# read it from the Claude Design project (templates/<folder>/support.js) or a
# checkout's untracked copy. It loads React from unpkg, so the render needs
# the network for that one fetch.
set -euo pipefail
out=$1; support=$2
repo="$(git -C "$(dirname "$0")" rev-parse --show-toplevel)"
[ "$(shasum "$support" | cut -d' ' -f1)" = 2e38395c4a4ac9dd45b360554b9b99ba5a509250 ] ||
  { echo "support.js is not the runtime the templates were rendered with" >&2; exit 1; }
for pair in A:ace183e B:a117202; do
  n=${pair%%:*}; c=${pair#*:}
  d="$out/design-$n"
  rm -rf "$d"; mkdir -p "$d/templates"
  git -C "$repo" archive "$c" internal/web/assets | tar -x -C "$d" --strip-components 3
  git -C "$repo" show "$c:.design-sync/export/styles.css" > "$d/styles.css"
  # Claude Design's generated bundle is not in the repo either. The accepted
  # cards mount one element from it, <frame-panel>; this stand-in registers
  # that element from the same module the bundle compiles.
  echo "import('./frame-panel.js').catch(e => console.error('bundle stand-in', e));" > "$d/_ds_bundle.js"
  for folder in accordion-scale framepanel-hud-a compare-hud-a filelist-c filedetail-plate runtable-a1 rundetail-b2; do
    cp -R "$repo/docs/templates/$folder" "$d/templates/$folder"
    cp "$support" "$d/templates/$folder/support.js"
  done
done
echo "laid out $out/design-A and $out/design-B"
