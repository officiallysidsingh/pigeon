# A VHS script that records a short pigeon session: start on a temporary
# workspace, create a collection and a request, send it, look at the
# response headers and the help screen.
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

# Settings must come first: any other command ends them. Ask for 24-bit
# colour, so the recording shows the theme's exact colours and not their
# nearest 256-colour matches.
Env COLORTERM "truecolor"

# Setup, off camera: a throwaway workspace, bin/pigeon on the path, and a
# local server for the request to call.
Hide
Type "export PIGEON_HOME=$(mktemp -d) DEMO_SITE=$(mktemp -d) PATH=$PWD/bin:$PATH"
Enter
Type `printf '{"orders":[{"id":"ord_81f2","item":"book","qty":2,"status":"pending"},{"id":"ord_93c7","item":"lamp","qty":1,"status":"shipped"}]}' > $DEMO_SITE/orders.json`
Enter
Type "python3 -m http.server 8000 --bind 127.0.0.1 --directory $DEMO_SITE >/dev/null 2>&1 &"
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
Type "List orders"
Enter
Sleep 500ms

# Edit the URL, then send.
Tab
Down
Enter
Type "http://127.0.0.1:8000/orders.json"
Enter
Sleep 500ms
Ctrl+S
Sleep 3s

# Look at the response headers and back, then the help screen.
Tab
Sleep 500ms
Type "]"
Sleep 2s
Type "["
Sleep 1s
Type "?"
Sleep 3s
Escape
Sleep 500ms

# Quit, and clean up off camera.
Type "q"
Sleep 500ms
Hide
Type "kill %1; rm -rf $PIGEON_HOME $DEMO_SITE"
Enter
Show
