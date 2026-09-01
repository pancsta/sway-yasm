package usrCmds

import "github.com/pancsta/gosway/ipc"

func init() {
	register("resize-toggle", ResizeToggle)
}

// ResizeToggle toggles the size of the top-most split parent of the focused
// window, between 10-50-90% of the screen. Vertical main splits toggle the
// height, all the other ones toggle the width.
func ResizeToggle(d DaemonAPI, _ map[string]string) (string, error) {
	path, err := d.GetWinTreePath(d.FocusedWindow().ID)
	if err != nil {
		return "", err
	}

	space := path[0]
	// the main split's orientation decides the resized dimension
	vertical := space.Layout == "splitv"
	axis := "width"
	size := func(node *ipc.Node) int { return node.Rect.Width }
	if vertical {
		axis = "height"
		size = func(node *ipc.Node) int { return node.Rect.Height }
	}

	split := path[1]
	// skip non-split splits
	for i := 2; size(split) == size(space) && i < len(path); i++ {
		split = path[i]
	}

	halfSize := size(space) / 2
	maxSize := size(space)
	targetSize := int(0.9 * float32(maxSize))

	var ppt string
	if size(split) == halfSize {
		ppt = "90ppt"
	} else if size(split) < targetSize {
		ppt = "50ppt"
	} else {
		ppt = "10ppt"
	}

	return ppt, d.SwayMsg(`[con_id=%d] resize set %s %s`, split.ID, axis, ppt)
}
