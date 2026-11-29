module github.com/xiongnemo/nemosh

go 1.26

require (
	github.com/BurntSushi/toml v1.6.0
	golang.org/x/term v0.45.0
	golang.org/x/text v0.41.0
)

require (
	github.com/dsnet/compress v0.0.1
	github.com/gdamore/tcell/v2 v2.13.11-0.20260811013828-33f7a8cf7a95
	github.com/rivo/tview v0.42.0
	github.com/rivo/uniseg v0.4.7
	github.com/ulikunitz/xz v0.5.17
	golang.org/x/sys v0.47.0
)

require (
	github.com/gdamore/encoding v1.0.1 // indirect
	github.com/lucasb-eyer/go-colorful v1.3.0 // indirect
)

replace github.com/gdamore/encoding => ./third_party/gdamore-encoding

replace github.com/lucasb-eyer/go-colorful => ./third_party/lucasb-eyer-go-colorful

replace github.com/ulikunitz/xz => ./third_party/ulikunitz-xz

replace golang.org/x/sys => ./third_party/x-sys
