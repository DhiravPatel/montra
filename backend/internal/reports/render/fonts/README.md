# PDF fonts

The PDF renderer (`../pdf.go`, ADR-068 in `docs/DECISIONS.md`) draws all
text with these fonts. They are compiled into the binary with `go:embed`
(`../fonts.go`), so the renderer never fetches anything at run time. Each
PDF embeds a subset holding only the glyphs it draws (`../subset.go`).

| File | Family, version | Covers | Size |
|---|---|---|---|
| `NotoSans-Regular.ttf` | Noto Sans 2.015 | Latin, Greek, Cyrillic, ₹, € | 431,364 bytes |
| `NotoSans-Bold.ttf` | Noto Sans 2.015 | same | 432,376 bytes |
| `NotoSansDevanagari-Regular.ttf` | Noto Sans Devanagari 2.007 | Devanagari (Hindi, Marathi, Nepali, ...), ₹, digits, punctuation | 184,228 bytes |
| `NotoSansDevanagari-Bold.ttf` | Noto Sans Devanagari 2.007 | same | 183,412 bytes |

Together they add about 1.2 MB to the API and worker binaries.

## License

SIL Open Font License 1.1: free to use, embed and redistribute, including
in PDFs; the fonts may not be sold on their own. The license texts that
came with each release are `OFL-NotoSans.txt` and
`OFL-NotoSansDevanagari.txt`. Copyright 2022 The Noto Project Authors.

## Source

The unhinted TrueType files (`*/unhinted/ttf/`) from the official Noto
releases on GitHub, downloaded once on 2026-11-19:

| Release archive | SHA-256 of the archive |
|---|---|
| https://github.com/notofonts/latin-greek-cyrillic/releases/download/NotoSans-v2.015/NotoSans-v2.015.zip | `0c34df072a3fa7efbb7cbf34950e1f971a4447cffe365d3a359e2d4089b958f5` |
| https://github.com/notofonts/devanagari/releases/download/NotoSansDevanagari-v2.007/NotoSansDevanagari-v2.007.zip | `820c7da45b1e63562cb41c0a8cac5d9a4202312043a3a040ed1325857ef469b1` |

| File (path in the archive) | SHA-256 |
|---|---|
| `NotoSans-Regular.ttf` (`NotoSans/unhinted/ttf/`) | `f3961a9cde016d41a4879aecda1474d3a36d6bf54fa0e4643de029cc2248b0e8` |
| `NotoSans-Bold.ttf` (`NotoSans/unhinted/ttf/`) | `87cb2d84472a7d66da659ee47b6cdb9552326e8c128245231f191b6ac72529d9` |
| `NotoSansDevanagari-Regular.ttf` (`NotoSansDevanagari/unhinted/ttf/`) | `9c7d935139ea6a1e6ad9dbac4f6d27ece1e04bca8123c8888d00a0f9df4724cd` |
| `NotoSansDevanagari-Bold.ttf` (`NotoSansDevanagari/unhinted/ttf/`) | `ff2f76a23aad41e0608c2d7dbc4bacd247ff3bec78f0ec2a8fb106b561636e58` |
| `OFL-NotoSans.txt` (`OFL.txt`) | `cee9892f9f0cc8fe882c9e9537ee6a89621d86ee7ceaf70b02e2b2b1c25c061a` |
| `OFL-NotoSansDevanagari.txt` (`OFL.txt`) | `a216f6f8d85c7228093e0ee5e258d9d377e6671f68acb4db1930b29583d0f331` |

To update: download a newer release from the same pages, replace the files,
update this table, and run `go test ./internal/reports/...` (the tests
check shaping, extraction and subsetting).
