package drivertest

import (
	"reflect"
	"strings"
	"testing"

	"dev.atomyx/internal/driver"
)

const conditionCapabilityPrefix = "CanSet"

func TestEveryConditionCapabilityHasACase(t *testing.T) {
	capsType := reflect.TypeOf(driver.Capabilities{})
	declared := map[string]bool{}
	for i := 0; i < capsType.NumField(); i++ {
		field := capsType.Field(i)
		if !strings.HasPrefix(field.Name, conditionCapabilityPrefix) {
			continue
		}
		declared[field.Name] = true
		c, ok := conditionCases[field.Name]
		if !ok {
			t.Errorf("driver.Capabilities.%s has no condition case in conditionCases", field.Name)
			continue
		}
		if c.name == "" || c.run == nil {
			t.Errorf("condition case for %s must set both name and run", field.Name)
		}
	}
	for field := range conditionCases {
		if !declared[field] {
			t.Errorf("conditionCases has an entry for %s, which is not a CanSet field of driver.Capabilities", field)
		}
	}
}
