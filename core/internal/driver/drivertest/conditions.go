package drivertest

import (
	"sort"
	"testing"
)

// conditionCase is the shared contract case for one device condition.
type conditionCase struct {
	// name is the sub-test name Run reports for the case.
	name string
	// run asserts that the driver's capability flag and the code its
	// setter fails with agree.
	run func(t *testing.T, newDriver Factory)
}

// conditionCases registers one case per condition capability, keyed by
// the name of the driver.Capabilities field that gates it. A new CanSet
// field must add an entry here, which the registry test enforces, so a
// platform that cannot apply a condition is proven to fail with a coded
// error instead of doing nothing.
var conditionCases = map[string]conditionCase{
	"CanSetLocation":    {name: "set location matches capability", run: testSetLocationMatchesCapability},
	"CanSetOrientation": {name: "set orientation matches capability", run: testSetOrientationMatchesCapability},
	"CanSetPermissions": {name: "set permissions matches capability", run: testSetPermissionsMatchesCapability},
}

// runConditionCases runs every registered condition case as a sub-test,
// in capability name order so the report is stable.
func runConditionCases(t *testing.T, newDriver Factory) {
	t.Helper()
	fields := make([]string, 0, len(conditionCases))
	for field := range conditionCases {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	for _, field := range fields {
		c := conditionCases[field]
		t.Run(c.name, func(t *testing.T) { c.run(t, tracked(t, newDriver)) })
	}
}
