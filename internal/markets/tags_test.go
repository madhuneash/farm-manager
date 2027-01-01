package markets

import "testing"

func TestTagsKeepTheirOwnLine(t *testing.T) {
	if _, got := Honest("Oil", "Comes in a bottle. 100% pure!\n#coconutoil #farm", ""); got != "Comes in a bottle.\n#coconutoil #farm" && got != "Comes in a bottle. \n#coconutoil #farm" {
		t.Errorf("%q", got)
	}
}
