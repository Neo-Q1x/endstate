// Copyright 2026 Substrate Systems OÜ
// SPDX-License-Identifier: Apache-2.0

package safepath

import "testing"

// A drive without a letter lies on this computer, and a share does not, in each form of a place.
func TestDeviceNames(t *testing.T) {
	for _, test := range []struct {
		device, place string
		share         bool
	}{
		{`\Device\RamDisk0\app\a`, `\\?\GLOBALROOT\Device\RamDisk0\app\a`, false},
		{`\Device\HarddiskVolume3\a`, `\\?\GLOBALROOT\Device\HarddiskVolume3\a`, false},
		{`\Device\Mup\server\share\a`, `\\server\share\a`, true},
		{`\Device\Mup\;Redirector\;Z:0001\server\share\a`, `\\server\share\a`, true},
		{`\Device\DavRedirector\server\share\a`, `\\?\GLOBALROOT\Device\DavRedirector\server\share\a`, true},
	} {
		if place := deviceName(test.device); place != test.place || LiesOnShare(place) != test.share {
			t.Errorf("%s is %s, on a share: %v", test.device, place, LiesOnShare(place))
		}
	}
	for place, share := range map[string]bool{
		`C:\a`: false, `\\?\Volume{0-1}\a`: false, `\\server\share\a`: true, `\\?\GLOBALROOT\Device\Mup\server\share`: true, "/home/a": false,
	} {
		if LiesOnShare(place) != share {
			t.Errorf("%s: want on a share %v", place, share)
		}
	}
	for index, tells := range map[uint64]bool{0: false, 1: true, ^uint64(0): false, ^uint64(0) - 1: true} {
		if TellsFiles(index) != tells {
			t.Errorf("the number %d", index)
		}
	}
}
