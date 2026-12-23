package faults

import (
	"reflect"
	"testing"

	"github.com/page-fault-in-nonpaged-area/p2p/proof/lab"
)

func TestQuickDataSetsAreTheOnesOfP2P(t *testing.T) {
	n := newNodeSystem(t, lab.New(t), newHistory(), 12345, lab.Settings{})
	for _, roles := range []int64{1, 2, 10, 987654} {
		if !reflect.DeepEqual(n.rolesOf(roles), n.builtByP2P(roles)) {
			t.Errorf("the quick data set %d differs from the one that p2p writes", roles)
		}
	}
}
