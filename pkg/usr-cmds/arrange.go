package usrCmds

import (
	"log"
	"strings"
)

func init() {
	register("arrange", ArrangeWindows)
}

var disableFloating = `[con_id=%d] floating disable`

// ArrangeWindows arranges the windows into desired workspaces.
func ArrangeWindows(d DaemonAPI, _ map[string]string) (string, error) {
	// firefox on dev, dev2, blogic, and priv
	firefox := 0
	// goland on dev and demo
	goland := 0

	spaces := struct{ dev, blogic, priv, dev2, sidecar1, sidecar2, demo string }{
		"1:dev", "2:blogic", "3:priv", "4:dev2", "5:sidecar1", "6:sidecar2",
		"8:demo",
	}

	for _, win := range d.ListWindows() {
		log.Printf(`Arrange: #%d:%s "%s"`, win.ID, win.App, win.Title)
		var err error

		// firefox on dev (2), dev2, blogic, and priv
		if d.WinMatchApp(win, "firefox") {
			if win.Workspace != spaces.dev && win.Workspace != spaces.dev2 &&
				win.Workspace != spaces.blogic && win.Workspace != spaces.priv {

				switch firefox {
				case 0, 1:
					err = d.MoveWinToSpace(win.ID, spaces.dev)
				case 2:
					err = d.MoveWinToSpace(win.ID, spaces.dev2)
				case 3:
					err = d.MoveWinToSpace(win.ID, spaces.blogic)
				default:
					err = d.MoveWinToSpace(win.ID, spaces.priv)
				}
			}
			firefox++
		}

		// goland on dev and demo
		if d.WinMatchApp(win, "jetbrains-goland") &&
			strings.HasSuffix(win.Title, "]") {

			if win.Workspace != spaces.dev {
				if goland == 0 {
					err = d.MoveWinToSpace(win.ID, spaces.dev)
				}
			}
			goland++
		}

		// 1:dev
		space := spaces.dev
		if d.WinMatchApp(win, "dbgate") ||
			d.WinMatchApp(win, "jetbrains-goland") &&
				(d.WinMatchTitle(win, "Find") ||
					d.WinMatchTitle(win, "Services") ||
					d.WinMatchTitle(win, "Run")) {

			err = d.MoveWinToSpace(win.ID, space)
		}

		// 2:blogic
		space = spaces.blogic
		if d.WinMatchApp(win, "jetbrains-idea") ||
			d.WinMatchApp(win, "krusader") ||
			d.WinMatchMark(win, "chromium-default") {

			err = d.MoveWinToSpace(win.ID, space)
		}

		// 3:priv
		space = spaces.priv
		if d.WinMatchApp(win, "obsidian") ||
			d.WinMatchApp(win, "telegram") ||
			d.WinMatchApp(win, "thunderbird") ||
			d.WinMatchApp(win, "deltachat") ||
			d.WinMatchTitle(win, "Gmail") {

			err = d.MoveWinToSpace(win.ID, space)
		}

		// 5:sidecar1
		space = spaces.sidecar1
		if d.WinMatchTitle(win, "gemini") {
			err = d.MoveWinToSpace(win.ID, space)
		}

		// 6:sidecar2
		// space = spaces.sidecar2
		// if d.WinMatchApp(win, "chromium") &&
		// 	d.WinMatchTitle(win, "pancsta") {
		//
		// 	err = d.MoveWinToSpace(win.ID, space)
		// }

		// jetbrains dialogs: move to the sidecar
		if d.WinMatchApp(win, "jetbrains-goland") &&
			strings.HasPrefix(win.Title, "Debug") {

			err = d.MoveWinToSpace(win.ID, spaces.sidecar1)
		}

		// err
		if err != nil {
			return "", err
		}
	}

	// ok
	return "", nil
}
