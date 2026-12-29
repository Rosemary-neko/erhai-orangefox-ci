#!/usr/bin/env python3
"""Scale the 3360x2100 landscape theme canvas to erhai's native 3392x2400.

The panel is 3392x2400 (aspect 1.4133), not 16:10, so the theme must be
re-authored at the panel aspect rather than relying on OrangeFox's uniform
scale. This rewrites every literal x/y/w/h attribute in the layout XML.
"""
import os
import re
import sys

THEME = sys.argv[1] if len(sys.argv) > 1 else "theme/landscape_hdpi"
SRC_W, SRC_H = 3360.0, 2100.0
DST_W, DST_H = 3392.0, 2400.0
SX, SY = DST_W / SRC_W, DST_H / SRC_H

def scale_attr(m):
    attr, val = m.group(1), int(m.group(2))
    f = SX if attr in ("x", "w") else SY
    return '%s="%d"' % (attr, round(val * f))

for root, _dirs, files in os.walk(THEME):
    for name in files:
        if not name.endswith(".xml") or name in ("ui.xml", "splash.xml"):
            continue
        path = os.path.join(root, name)
        with open(path, encoding="utf-8") as fh:
            text = fh.read()
        text = re.sub(r'\b(x|y|w|h)="(\d+)"', scale_attr, text)
        with open(path, "w", encoding="utf-8") as fh:
            fh.write(text)

ui = os.path.join(THEME, "ui.xml")
text = open(ui, encoding="utf-8").read()
text = text.replace('<resolution width="3360" height="2100" />',
                    '<resolution width="%d" height="%d" />' % (DST_W, DST_H))
open(ui, "w", encoding="utf-8").write(text)

sp = os.path.join(THEME, "splash.xml")
text = open(sp, encoding="utf-8").read()
text = text.replace('<resolution width="3360" h="2100"/>',
                    '<resolution width="%d" h="%d"/>' % (DST_W, DST_H))
text = text.replace('value="3360"', 'value="%d"' % DST_W)
text = text.replace('value="2100"', 'value="%d"' % DST_H)
open(sp, "w", encoding="utf-8").write(text)

print("theme scaled to %dx%d" % (DST_W, DST_H))
