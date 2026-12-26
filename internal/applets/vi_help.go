package applets

// viFeatures is `vi -H`, as busybox's -H lists what its build has: here, what this vi has so
// far, so a key that is missing is a known one.
const viFeatures = `vi: busybox-w32's vi, with vim's ways where the two differ; this build has

	counts        a number before a command, 0 among its digits once one has begun
	moving        h j k l, the arrows, Backspace and Space, ^J ^N ^P, Enter + -
	in a line     0 ^ $ | Home End, f F t T ; ,
	by words      w b e W B E, { } by paragraphs, % to a bracket's pair
	to a line     G gg, H M L on the screen
	searching     / ? n N with a basic regular expression, * # for the word at the cursor
	the screen    ^F ^B ^D ^U ^E ^Y, Page Up and Down, z. z- z<Enter>, ^G ^L
	operators     d c y < > over a motion, doubled for lines: dd cc yy << >>, with counts
	objects       after an operator or in visual mode, i for the inside and a for all of it:
	              iw iW, i" i' and the backtick, i( i[ i{ i< and ib iB, ip a paragraph
	changing      x X s S D C Y, r R ~ J, p P, o O
	visual        v V, ^V or ^Q for a block, o O gv, and d x y c s > < ~ u U J r p on the selection,
	              X D Y C S R on its lines, I and A, which a block puts on each of its lines, :
	registers     "a to "z, "A to "Z to append; marks m, ', the backtick, two quotes back
	macros        qa to q records, @a runs, @@ the last again, @: the last ex command, with counts
	undoing       u ^R as often as there were changes, U for a line, and . to repeat one
	inserting     i a I A, the Insert key; Escape or ^C to leave; Enter, Backspace, the arrows,
	              ^V ^D ^W ^U, Tab; autoindent, expandtab and showmatch; R, Backspace putting back
	addresses     . $ N 'a /pat/ ?pat?, +N -N, % , ;
	ex commands   :N :d :y :s (g i I c) :& :&& & :p :l :m :t :co :j :> :< :u :redo := | between two,
	              :g/PAT/CMD :g! :v :normal, :set (ai bin et ff ffs fl ic nu sm ts)
	mappings      :map :nmap :vmap :omap :imap :cmap, nore in each, :unmap, :mapclear, <CR> <Esc>
	              <C-x> <F5>; :ab and :una
	writing       :w :w! :w FILE :wq :x ZZ
	quitting      :q :q! ZQ
	files         :e[!] [FILE | #] :f [NAME] :r FILE :0r :n :N :prev :rew :wn, :ve
	commands      :!COMMAND and :r !COMMAND through sh -c, % and # for the file names
	starting      vi [-R] [-b] [-c COMMAND]... [+COMMAND]... [FILE]..., $EXINIT or ~/.exrc first

Anything else says it is not implemented. A file whose every line ends in CRLF is written
back with CRLF; a new one with LF.
`
