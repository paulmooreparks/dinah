Noto Sans 2.015 is the font the PDF export draws text in (DESIGN.md decision 222). It is subset from the release NotoSans-v2.015 of https://github.com/notofonts/latin-greek-cyrillic, published 2024-11-20 as NotoSans-v2.015.zip.

The four styles are the unhinted TrueType files in that archive, NotoSans/unhinted/ttf/NotoSans-Regular.ttf, -Bold.ttf, -Italic.ttf and -BoldItalic.ttf, since a PDF does not use hinting. Each is subset by subset.py in this folder with fontTools 4.66.0:

    python -P subset.py <NotoSans/unhinted/ttf> ../pdfmake-0.2.23 <output folder>

The subset keeps every character that the bundled Roboto had, so that a document that exported before is not refused, and adds Basic Latin through Latin Extended-B (U+0000 to U+024F), IPA and spacing modifier letters (U+0250 to U+02FF), combining diacritical marks (U+0300 to U+036F) and Latin Extended Additional (U+1E00 to U+1EFF). It keeps all layout features, including mark positioning, and all name records, including the licence. Sixteen symbols Roboto had and Noto Sans has not, such as ≤, ≥, ≠, √ and ●, are drawn in Roboto, which the export falls back to character by character.

Download the archive into an empty folder of its own and run subset.py from another folder, so that nothing in the download is run. The fonts are under the SIL Open Font License 1.1, in OFL.txt, copied from OFL.txt in the same repository. They load only when a PDF is exported; nothing is fetched from a CDN.
