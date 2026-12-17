package resource

import (
	"fmt"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Write-only values never reach state. A null raw configuration means the plan
// was built without one, so the attribute is unset.
func readWriteOnlyString(d interface {
	GetRawConfig() cty.Value
	GetRawConfigAt(cty.Path) (cty.Value, diag.Diagnostics)
}, attr string,
) (value string, configured, unknown bool, err error) {
	if d.GetRawConfig().IsNull() {
		return "", false, false, nil
	}
	v, diags := d.GetRawConfigAt(cty.GetAttrPath(attr))
	if diags.HasError() {
		return "", false, false, fmt.Errorf("failed to get %s: %v", attr, diags)
	}
	if v.IsNull() {
		return "", false, false, nil
	}
	if !v.IsKnown() {
		return "", false, true, nil
	}
	if v.Type() != cty.String {
		return "", false, false, fmt.Errorf("%s must be a known string", attr)
	}
	return v.AsString(), true, false, nil
}

// The version attribute is writeOnly + "_version". The write-only secret wins,
// and is only required when the version is set and new.
func resolveWriteOnlySecret(d *schema.ResourceData, plain, writeOnly string) (secret string, changed bool, err error) {
	version := writeOnly + "_version"
	create := d.Id() == ""
	if !create && !d.HasChanges(plain, version) {
		return "", false, nil
	}

	value, configured, unknown, err := readWriteOnlyString(d, writeOnly)
	if err != nil {
		return "", false, err
	}
	if unknown {
		return "", false, fmt.Errorf("%s must be a known string", writeOnly)
	}
	if configured {
		return value, true, nil
	}

	if !d.GetRawConfig().IsNull() && (create || d.HasChange(version)) {
		v, diags := d.GetRawConfigAt(cty.GetAttrPath(version))
		if diags.HasError() {
			return "", false, fmt.Errorf("failed to get %s: %v", version, diags)
		}
		if !v.IsNull() {
			return "", false, fmt.Errorf("%s requires %s", version, writeOnly)
		}
	}
	return d.Get(plain).(string), true, nil
}
