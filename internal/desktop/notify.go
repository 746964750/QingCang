package desktop

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"

	"github.com/egoist/mygo"
)

// OpenFund is sent to the page when the user clicks a decision notification:
// the detail drawer opens on the fund the advice is about.
var OpenFund = mygo.NewEvent[string]("openFund")

// Notify shows a desktop notification. Showing a second alert for the same
// rule and fund replaces the first one instead of stacking duplicates.
func (d *Desktop) Notify(title, body, fundCode string) error {
	if d == nil {
		return nil
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    notificationID(fundCode, title),
		Title: title,
		Body:  body,
		Group: "jijin-advice",
	})
	n.OnClick(func() {
		d.Show()
		if d.win != nil && fundCode != "" && fundCode != "portfolio" {
			_ = OpenFund.Emit(d.win, fundCode)
		}
	})
	if err := n.Show(); err != nil {
		return fmt.Errorf("desktop: notify: %w", err)
	}
	return nil
}

func notificationID(fundCode, title string) string {
	sum := sha1.Sum([]byte(title))
	return "jijin-" + fundCode + "-" + hex.EncodeToString(sum[:4])
}
