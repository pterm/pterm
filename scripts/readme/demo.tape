# The hero recording of README.md: _examples/demo/demo in a 100 by 30
# terminal. scripts/readme-assets.sh puts the Output and the Set Theme line of
# each theme in front of this tape and writes run.sh, which starts the demo
# in a clean environment.
Set Shell bash
Set FontFamily "DejaVu Sans Mono"
Set FontSize 16
Set LineHeight 1.2
Set Padding 20
# 100 cells of 10 pixels and 30 of 22, and the same margin on both sides.
# The demo centers on this grid, so another size here moves every scene.
Set Width 1070
Set Height 724
Set Framerate 24
Set CursorBlink false
# A concealed prompt and, in run.sh, a hidden cursor: the last frames show
# what the demo left and not a shell that waits for input.
Hide
Type "PS1='\[\e[8m\]>\[\e[28m\]'"
Enter
Type "./run.sh"
Enter
Show
# The show runs for about three minutes and ends on the card that names the
# coffee; the timeout leaves room for a slow machine.
Wait+Screen@300s /Enjoy your coffee/
# GitHub loops the recording, so the last card stays long enough to read.
Sleep 10s
