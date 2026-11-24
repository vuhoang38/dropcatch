package alert

import "testing"

func TestTarget(t *testing.T) {
	cases := []struct {
		name         string
		current      *int64
		complete     bool
		alerted      bool
		send, stored bool
	}{
		{"under the target", ptr(118000), true, false, true, true},
		{"at the target counts", ptr(120000), true, false, true, true},
		{"above the target", ptr(120001), true, false, false, false},
		{"still under after the email", ptr(105000), true, true, false, true},
		{"back above starts a new dip", ptr(125000), true, true, false, false},
		// A listing that failed might be the one still under the target.
		{"above but some listings failed", ptr(125000), false, true, false, true},
		{"under even though some listings failed", ptr(119000), false, false, true, true},
		{"no price this check", nil, false, true, false, true},
		{"no price and not alerted", nil, false, false, false, false},
	}
	for _, c := range cases {
		send, stored := Target(c.current, c.complete, 120000, c.alerted)
		if send != c.send || stored != c.stored {
			t.Errorf("%s: Target = %v, %v; want %v, %v", c.name, send, stored, c.send, c.stored)
		}
	}
}
