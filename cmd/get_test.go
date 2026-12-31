package cmd

import "testing"

func TestGetThreads(t *testing.T) {
	for _, tc := range []struct {
		threads int
		wantErr bool
	}{
		{-2, true},
		{-1, false},
		{0, true},
		{1, false},
		{2, false},
	} {
		saved := *getOpts
		getOpts.depth = 1
		getOpts.threads = tc.threads
		err := getCmd.ValidateArgs([]string{"https://example.com/"})
		*getOpts = saved

		if (err != nil) != tc.wantErr {
			t.Errorf("--threads %d: error = %v, wantErr %v", tc.threads, err, tc.wantErr)
		}
	}
}
