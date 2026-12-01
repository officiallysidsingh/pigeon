# A VHS script that records a short pigeon session: start on a temporary
# workspace, create a collection and a request, send it.
#
# Run it from the repository root with `make demo`, which builds bin/pigeon
# first. It needs vhs, ttyd and ffmpeg, and python3 for the local server.
# It writes docs/demo.gif.

Output docs/demo.gif

Require python3

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 16
Set Width 1400
Set Height 800
Set Padding 16
Set TypingSpeed 70ms

# Setup, off camera: a throwaway workspace, bin/pigeon on the path, and a
# local server for the request to call.
Hide
Type "export PIGEON_HOME=$(mktemp -d) PATH=$PWD/bin:$PATH"
Enter
Type "python3 -m http.server 8000 --bind 127.0.0.1 >/dev/null 2>&1 &"
Enter
Type "clear"
Enter
Show

Type "pigeon"
Enter
Sleep 1s

# A collection, then a REST request in it.
Type "N"
Sleep 300ms
Type "demo"
Enter
Sleep 500ms
Type "n"
Sleep 300ms
Enter
Type "hello"
Enter
Sleep 500ms

# Edit the URL, then send.
Tab
Down
Enter
Type "http://127.0.0.1:8000/"
Enter
Sleep 500ms
Ctrl+S
Sleep 3s

# Quit, and clean up off camera.
Type "q"
Sleep 500ms
Hide
Type "kill %1; rm -rf $PIGEON_HOME"
Enter
Show
