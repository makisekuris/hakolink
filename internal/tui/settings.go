package tui

import (
	"hakolink/internal/cli"
	"hakolink/internal/share"
)

type openedMsg struct {
	space    share.ReceiveSpace
	settings cli.LinkSettings
	err      error
}

func openLink(server *share.Server, directory string, settings cli.LinkSettings) openedMsg {
	_, space, err := settings.Open(server, directory, false)
	return openedMsg{space: space, settings: settings, err: err}
}
