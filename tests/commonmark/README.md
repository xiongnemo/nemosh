# The CommonMark and GitHub Flavored Markdown spec examples

`internal/markdown` is the Markdown parser behind `mdcat`, and these are what it is measured
against: the examples of the two specs it follows, each a piece of Markdown and the HTML the
spec says it is. The parser renders no HTML of its own; `internal/markdown/html_test.go` is
an HTML renderer written to the reference implementations' rules for this purpose alone, so
a test can compare the tree the parser builds with what the spec says, example by example.

## What was copied

- `spec.json`: every example of the CommonMark spec 0.31.2, 652 of them, exactly as
  <https://spec.commonmark.org/0.31.2/spec.json> serves it (sha256 `D431B29D...2A20`).
- `gfm-extensions.json`: the 24 examples the GitHub Flavored Markdown spec adds for its
  extensions -- tables, task list items, strikethrough, extended autolinks and the tag
  filter -- taken from `test/spec.txt` of
  [cmark-gfm](https://github.com/github/cmark-gfm) at commit `7fe8904ee31f` (sha256
  `7D8E5814...871C`). That file has no JSON of its own; the examples were extracted with its
  own rule, `→` read as a tab, into the same fields as `spec.json`, plus `extension`. The
  rest of that spec is CommonMark 0.29, which `spec.json` covers in its later form.
- `cmark-gfm-extensions.json`: the 30 examples of cmark-gfm's own extension tests,
  `test/extensions.txt` at the same commit (sha256 `A2A45E98...2A3A`), extracted by the same
  rule. They go further than the spec's 24, and they are where footnotes are measured, as the
  spec has none.
- `LICENSE`: the CommonMark spec repository's licence. Both specs are CC-BY-SA 4.0, the
  GitHub one being the CommonMark spec with GitHub's extensions written into it, and the
  notice is in `THIRD-PARTY-NOTICES.md`.

## How it measures

`TestSpecExamples` parses each example, renders it, and compares it with the spec's HTML
byte for byte. It parses the CommonMark examples with the GitHub extensions off and the GFM
examples with them on, as cmark-gfm's own test runner does: with them on, eleven CommonMark
examples come out otherwise, because the tag filter escapes `<style>` and `<script>` and a
bare `www.` or `http:` becomes a link.

cmark-gfm's tests are read with the extensions on too. Two things in them are cmark-gfm's runner's
rather than its parser's: an example whose HTML is `<IGNORE>` is only not to crash, and a
checkbox is written `<input type="checkbox" disabled="" />`, the same element as the GFM spec's
`<input disabled="" type="checkbox">`, its attributes in another order; the test reads the
one as the other.

`known-failures.txt` lists the examples the parser does not yet render as the spec says, one a
line with the reason. The test fails on a failure that is not listed and on a listed example
that passes, so the file is the count. Today it lists one, and the parser is right about it:
`cmark-gfm-25` expects a footnote whose label has raw HTML in it to be one, as cmark-gfm read
labels until its PR 403, merged in the commit these were taken at, made a label the
reference's text, which the `<script>` ends. The test was not changed with it: cmark-gfm's own
CI fails it at that commit, `29 passed, 1 failed` and the one Example 25 (its "CI tests" run
of 2026-11-18), and GitHub drew that example as text on 2026-12-23, as this parser does.

## What no file here measures

GitHub's alerts, `> [!NOTE]` and its four siblings, are not cmark-gfm's: GitHub finds them in
what cmark-gfm made of the page. Their rules are what GitHub's own renderer (`POST /markdown`,
mode `gfm`) did with 22 cases on 2026-12-23, and `TestAlerts` in
`internal/markdown/markdown_test.go` holds those answers: only a blockquote at the top of the
document, the marker the whole of its first line, and something after it. `TestFootnotes`
holds eleven footnote cases measured the same way where cmark-gfm's tests do not go.

## Where the parser departs from the spec on purpose

One place, and no example of either spec reaches it. A run of `*`, `_` or `~` beside a
Chinese, Japanese or Korean character counts that character as the space or punctuation the
flanking rules ask for on the side away from the emphasis, so `**需要你决定：**后面` is bold.
CommonMark reads the closing `**` there as not right-flanking -- punctuation before it, a
letter after -- and prints the asterisks; text written without spaces between words is where
that rule fails. commonmark-spec issue 650 is the discussion of it, and has left the spec as it
is; this is in the spirit of the opt-in "CJK-friendly emphasis" several implementations have
taken up since, though simpler than theirs.
`internal/markdown/markdown_test.go` holds it, and holds that the spec's own cases of the
rule, which have no CJK character in them, are where they were.
