# Third-Party Notices

Nemosh is distributed under the Apache License 2.0 (see `LICENSE`). It also
incorporates the third-party software listed here. Each entry reproduces the
copyright notice and license text that redistribution of that component
requires.

The **binary** ships the Go standard library, `golang.org/x/term`,
`golang.org/x/sys/windows`, `golang.org/x/text`'s encoding and a table of wide
characters generated from its `width` package, the bzip2 writer of
`github.com/dsnet/compress`, and `github.com/ulikunitz/xz`, all 3-Clause BSD; the maths library `bc -l` loads, from
`gavinhoward/bc`, 2-Clause BSD; and
the terminal user interface behind `top` -- `github.com/rivo/tview`,
`github.com/gdamore/tcell/v2`, `github.com/gdamore/encoding`,
`github.com/lucasb-eyer/go-colorful` and `github.com/rivo/uniseg` -- which are MIT
and Apache-2.0. Neither Apache-2.0 dependency ships a NOTICE file, so section 4(d)
obliges nothing beyond the attribution below. `mdcat`'s layout is ported from OpenAI
Codex's terminal interface, Apache-2.0, whose NOTICE `NOTICE` carries, and its colours
are Catppuccin's, MIT; the names it reads for characters, as in `&amp;`, are a table
generated from the HTML Standard's list, CC BY 4.0. `github.com/BurntSushi/toml`
is used only by the behavior-test harness under `internal/testutil` and is not
linked into `nemosh`; it is listed anyway so the module's full dependency set is
accounted for.

BusyBox and busybox-w32 are **not** included in this product and no BusyBox code
was copied. They are consulted as behavior references only; see `AGENTS.md`.
That acknowledgement is recorded in `README.md` rather than here, because this
file is limited to notices that redistribution obligates.

---

## The Go Authors — Go standard library, `golang.org/x/term`, `golang.org/x/sys`, `golang.org/x/text`

3-Clause BSD License.

```text
Copyright 2009 The Go Authors.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## TOML authors — `github.com/BurntSushi/toml`

MIT License. Test harness only; not linked into the `nemosh` binary.

```text
The MIT License (MIT)

Copyright (c) 2013 TOML authors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in
all copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
THE SOFTWARE.
```

---

## Joe Tsai and The Go Authors — `github.com/dsnet/compress`

3-Clause BSD License. Its `bzip2` package, v0.0.1, is linked into the binary as the
writer behind `bzip2` and `tar -cj`; the standard library reads bzip2 and cannot
write it.

```text
Copyright © 2015, Joe Tsai and The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
list of conditions and the following disclaimer.
* Redistributions in binary form must reproduce the above copyright notice,
this list of conditions and the following disclaimer in the documentation and/or
other materials provided with the distribution.
* Neither the copyright holder nor the names of its contributors may be used to
endorse or promote products derived from this software without specific prior
written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER BE LIABLE FOR ANY
DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND
ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## Ulrich Kunitz — `github.com/ulikunitz/xz`

3-Clause BSD License. Its `xz` and `lzma` packages, v0.5.17, are linked into the binary as
the decoders behind `unxz`, `xzcat`, `unlzma`, `lzcat`, `zcat` of an xz file and `tar -J`
and `--lzma`, and as the encoders behind `tar -cJ` and `tar -c --lzma`.

```text
Copyright (c) 2014-2022  Ulrich Kunitz
All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice,
  this list of conditions and the following disclaimer in the documentation
  and/or other materials provided with the distribution.

* My name, Ulrich Kunitz, may not be used to endorse or promote products
  derived from this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## Gavin D. Howard and contributors — `gavinhoward/bc` math library

BSD 2-Clause License. `bc -l` loads upstream's math library, `gen/lib.bc` from
commit `5c6a41b`, 2026-02-11, embedded in the binary unmodified as
`internal/applets/bc_lib.bc`, its notice with it, and run by this bc's own
interpreter. No other code from the project is included. busybox's bc is a port of
the same project, which is why the two answer alike to the last digit.

```text
Copyright (c) 2018-2026 Gavin D. Howard and contributors.

Redistribution and use in source and binary forms, with or without modification,
are permitted provided that the following conditions are met:

* Redistributions of source code must retain the above copyright notice, this
  list of conditions and the following disclaimer.

* Redistributions in binary form must reproduce the above copyright notice, this
  list of conditions and the following disclaimer in the documentation and/or
  other materials provided with the distribution.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS" AND
ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE IMPLIED
WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE FOR
ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES
(INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES;
LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON
ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE OF THIS
SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

---

## uutils developers — `uutils/coreutils` behavior test cases

MIT License. No code from this project is included in the `nemosh` binary and
none is compiled: what is derived from it is *test cases*, translated from
`tests/by-util/test_*.rs` into this repository's TOML corpus format under
`tests/behavior/`. Commit `e275cd5`, read 2026-08-20.

A translated case is still a derivative work of the case it was translated from,
which is why this entry exists; see `docs/design/reference-methodology.md`. Cases
merely *measured* against a reference carry no such obligation and are not
credited here. Every file that owes this entry names `uutils` in its `references`
list, so the set is greppable rather than remembered.

```text
Copyright (c) uutils developers

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS
FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR
COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER
IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN
CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
```

---

## Andy Chu and the Oils contributors — `oils-for-unix/oils` spec tests

Apache License 2.0, the same licence as Nemosh itself; see `LICENSE` for the full
text, and `tests/oils/LICENSE.txt` for upstream's copy. No code from this project is
included in the `nemosh` binary and none is compiled. What the source tree carries is
test files: `spec/*.test.sh` and the `spec/testdata` they use, vendored unmodified
under `tests/oils/` from commit `15de8fd`, 2026-05-30, and run to measure how far
nemosh is from bash; see `tests/oils/README.md`. The project ships no NOTICE file,
so section 4(d) obliges nothing beyond this attribution.

```text
Copyright 2016 Andy Chu and the Oils contributors

Licensed under the Apache License, Version 2.0 (the "License"); you may not use
these files except in compliance with the License. You may obtain a copy of the
License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software distributed
under the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR
CONDITIONS OF ANY KIND, either express or implied. See the License for the
specific language governing permissions and limitations under the License.
```

---

## OpenAI — Codex's terminal interface, the layout `mdcat` draws Markdown in

Apache License 2.0, the same licence as Nemosh itself; see `LICENSE` for the full text.
`mdcat`'s layout, `internal/applets/mdcat_*.go`, is ported to Go from the Rust of
`codex-rs/tui/src/markdown_render.rs`, `markdown_render/table_key_value.rs` and
`wrapping.rs` of `openai/codex` at commit `254fb6369c0e`, 2026-12-23: how each block is
prefixed and set apart, the list markers, the table's column widths and records, and the
rules a line is wrapped by. The parser it draws from is this project's own, and the
streaming, file links, images and copying that are most of those files were not ported.
Upstream's NOTICE reads as below, and `NOTICE` carries it; its further note about Ratatui
concerns code that was not ported.

```text
OpenAI Codex
Copyright 2025 OpenAI
```

---

## Catppuccin — the Mocha and Latte palettes

MIT License. `mdcat`'s colours are Catppuccin Mocha's and Latte's, as Codex's default
syntax themes give them to each Markdown element, from `catppuccin/bat`.

```text
Copyright (c) 2021 Catppuccin

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## John MacFarlane — the CommonMark spec and the GitHub Flavored Markdown spec, with cmark-gfm's extension tests

Creative Commons Attribution-ShareAlike 4.0 International
(<https://creativecommons.org/licenses/by-sa/4.0/>). No code from any of them is included in
the `nemosh` binary and none is compiled. What the source tree carries is their examples,
which `internal/markdown`'s tests measure the parser against; see `tests/commonmark/README.md`.
`tests/commonmark/spec.json` is the CommonMark spec 0.31.2's examples, unmodified.
`tests/commonmark/gfm-extensions.json` is adapted from the GitHub Flavored Markdown spec
0.29-gfm, `test/spec.txt` of `github/cmark-gfm` at commit `7fe8904ee31f`: its 24 extension
examples, extracted into JSON with `→` written as the tab it stands for. That file is
offered under the same licence. `tests/commonmark/cmark-gfm-extensions.json` is adapted from
`test/extensions.txt` of `github/cmark-gfm` at the same commit, "Extensions test" by Yuki
Izumi, which declares itself CC-BY-SA 4.0: its 30 examples, extracted the same way, and
offered under the same licence. `tests/commonmark/LICENSE` is the CommonMark spec's own
licence file.

```text
The CommonMark spec (spec.txt) and DTD (CommonMark.dtd) are

Copyright (C) 2014-16 John MacFarlane

Released under the Creative Commons CC-BY-SA 4.0 license:
<https://creativecommons.org/licenses/by-sa/4.0/>.
```

The GitHub Flavored Markdown spec is that spec with GitHub's extensions added to it,
released by GitHub under the same licence.

---

## WHATWG — the HTML Standard's named character references

Creative Commons Attribution 4.0 International
(<https://creativecommons.org/licenses/by/4.0/>). `internal/markdown/entity_table.go`, which
the binary carries, is generated by `tools/entitytable` from the HTML Standard's
`entities.json`, <https://html.spec.whatwg.org/entities.json>: the 2125 of its names that end
with a semicolon, each with the characters it stands for, rearranged as one string that
`mdcat`'s parser looks a name up in. The names without a semicolon, which Markdown does not
read, were left out.

```text
Copyright © WHATWG (Apple, Google, Mozilla, Microsoft).
This work is licensed under a Creative Commons Attribution 4.0 International License.
```

---

## Oliver Kuederle — `github.com/rivo/tview`, `github.com/rivo/uniseg`

MIT License. tview draws the `top` applet; uniseg is its grapheme segmentation.

```text
Copyright (c) 2018 Oliver Kuederle (tview)
Copyright (c) 2019 Oliver Kuederle (uniseg)

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

---

## Garrett D'Amore and the tcell authors — `github.com/gdamore/tcell/v2`, `github.com/gdamore/encoding`

Apache License 2.0, the same licence as Nemosh itself; see `LICENSE` for the full
text. tcell is the terminal screen and input layer under tview; gdamore/encoding
supplies the character-set tables tcell registers.

```text
Copyright the tcell authors, listed in that project's AUTHORS file, among them
Garrett D'Amore, Zachary Yedidia, Junegunn Choi and Staysail Systems, Inc.

Licensed under the Apache License, Version 2.0 (the "License"); you may not use
these files except in compliance with the License. You may obtain a copy of the
License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software distributed
under the License is distributed on an "AS IS" BASIS, WITHOUT WARRANTIES OR
CONDITIONS OF ANY KIND, either express or implied. See the License for the
specific language governing permissions and limitations under the License.
```

---

## Lucas Beyer — `github.com/lucasb-eyer/go-colorful`

MIT License. tcell uses it for colour space conversion. nemosh carries v1.3.0 in
`third_party/lucasb-eyer-go-colorful` without its `HexColor`; that directory's README says
what was left out.

```text
Copyright (c) 2013 Lucas Beyer

Permission is hereby granted, free of charge, to any person obtaining a copy of
this software and associated documentation files (the "Software"), to deal in
the Software without restriction, including without limitation the rights to
use, copy, modify, merge, publish, distribute, sublicense, and/or sell copies of
the Software, and to permit persons to whom the Software is furnished to do so,
subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
