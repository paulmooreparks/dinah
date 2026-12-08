# Subset Noto Sans for yavc.app's PDF export: every character the bundled Roboto had, so no document that exported before is refused,
# plus Latin Extended-A and -B, IPA and spacing modifier letters, combining diacritical marks and Latin Extended Additional.
# Run: python -I subset.py <unzipped NotoSans/unhinted/ttf> <roboto dir> <output dir>
import sys, os
from fontTools.ttLib import TTFont
from fontTools import subset

src, roboto, out = sys.argv[1], sys.argv[2], sys.argv[3]
codes = set()
for name in ['Roboto-Regular.ttf', 'Roboto-Medium.ttf', 'Roboto-Italic.ttf', 'Roboto-MediumItalic.ttf']:
    codes |= set(TTFont(os.path.join(roboto, name)).getBestCmap().keys())
ranges = [(0x0000, 0x024F), (0x0250, 0x02FF), (0x0300, 0x036F), (0x1E00, 0x1EFF)]
for lo, hi in ranges:
    codes |= set(range(lo, hi + 1))
os.makedirs(out, exist_ok=True)
for style in ['Regular', 'Bold', 'Italic', 'BoldItalic']:
    font = TTFont(os.path.join(src, 'NotoSans-' + style + '.ttf'))
    have = set(font.getBestCmap().keys())
    options = subset.Options()
    options.layout_features = ['*']
    options.name_IDs = ['*']
    options.name_languages = ['*']
    options.notdef_outline = True
    options.glyph_names = False
    options.hinting = False
    sub = subset.Subsetter(options)
    sub.populate(unicodes=sorted(codes & have))
    sub.subset(font)
    path = os.path.join(out, 'NotoSans-' + style + '.ttf')
    font.save(path)
    missing = sorted(c for c in codes if c not in have and c >= 0x20 and not (0x7F <= c <= 0x9F))
    print(style, os.path.getsize(path), 'bytes;', len(codes & have), 'characters;', len(missing), 'asked for but not in Noto Sans:', ' '.join('%04X' % c for c in missing[:40]))
