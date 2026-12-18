package filesystem

import "testing"

func TestLeaderboardLimit(t *testing.T) {
	cases := []struct {
		params []string
		want   int
	}{
		{nil, 10},
		{[]string{"5"}, 5},
		{[]string{"50"}, 50},
		{[]string{"51"}, 50},
		{[]string{"100000"}, 50},
		{[]string{"0"}, 10},
		{[]string{"-1"}, 10},
		{[]string{"abc"}, 10},
	}
	for _, c := range cases {
		if got := leaderboardLimit(c.params); got != c.want {
			t.Errorf("leaderboardLimit(%v) = %d, want %d", c.params, got, c.want)
		}
	}
}
