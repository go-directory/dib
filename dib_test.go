package dib

import (
	//"fmt"
	"strconv"
	"testing"

	"github.com/go-directory/common"
	"github.com/go-directory/config"
)

// work-in-progress
func TestDIB(t *testing.T) {
	rollbackIfErr := func(tx Tx, err error) {
		if err != nil {
			tx.Rollback()
			t.Fatalf("%s failed: %v", t.Name(), err)
		}
	}

	var n1234 = []byte(`1234`)

	staticVal := append([]byte{0x0}, n1234...)

	statName := append([]byte{0x0}, []byte(`staticValue`)...)
	dynName := append([]byte{0x2}, []byte(`dynamicValue`)...)

	dIB := New(testConfigE)
	for _, treeCfg := range testConfigE.DIB.DITs {
		dIT := dIB.CreateOrOpenDIT(treeCfg.Suffix, false)
		if dIT == nil {
			t.Fatalf("%s failed [%q]: failed to CreateOrOpen",
				t.Name(), treeCfg.Suffix)
		}

		tx, err := dIT.Db().Begin(true)
		if err != nil {
			rollbackIfErr(tx, err)
		}

		if string(treeCfg.Suffix) == `cn=state` {

			var ctr = &common.Counter{}
			ctr.Increment(1234)
			var dynVal StoredProcedure = func() []byte {
				return []byte(strconv.FormatUint(ctr.Count(), 10))
			}

			err = tx.Bucket(canonK).Put(statName, staticVal)
			rollbackIfErr(tx, err)
			tx.Bucket(canonK).PutDynamic(dynName, dynVal)
		}

		tx.Commit()
	}

	tx, err := dIB.DITs[`cn=state`].Db().Begin(false)
	if err != nil {
		t.Fatalf("%s failed: %v", t.Name(), err)
	}

	static := tx.Bucket(canonK).Get(statName)
	sp := tx.Bucket(canonK).Get(dynName)

	if !beq(static, staticVal) {
		t.Errorf("%s failed [static]:\n\twant: %q\n\tgot:  %q",
			t.Name(), staticVal, static)
	}
	if !beq(sp, n1234) {
		t.Errorf("%s failed [dynamic]:\n\twant: %q\n\tgot:  %q",
			t.Name(), n1234, sp)
	}
}

/*
testConfigE is a manually assembled instance of [config.Config]
for ephemeral testing. This is a big var, so we want to keep it
at the bottom of this file.
*/
var testConfigE = &config.Config{
	DN: []uint8(`cn=config`),
	Schemata: config.Schemata{
		Schema: []config.Schema{
			{
				DN:            []uint8(`cn=schema,cn=schemata,cn=config`),
				Name:          []uint8(`schema`),
				Authoritative: true,
				Meta:          true,
			},
			{
				DN:   []uint8(`cn=alt-schema,cn=schemata,cn=config`),
				Name: []uint8(`alt-schema`),
			},
		},
	},
	Indices: config.Indices{
		DN: []uint8(`cn=indices,cn=config`),
		Index: []config.Index{
			{
				DN:        []uint8(`cn=cn,cn=indices,cn=config`),
				Equality:  true,
				Substring: true,
				Presence:  true,
				Approx:    true,
			},
		},
	},
	Limits: config.Limits{
		DN:        []uint8(`cn=limits,cn=config`),
		SizeLimit: 0x1f4,
		TimeLimit: 0x00,
	},
	Controls: config.Controls{
		DN: []uint8(`cn=controls,cn=config`),
		Control: []config.Control{
			{
				DN:       []uint8(`cn=1.2.840.113556.1.4.319,cn=controls,cn=config`),
				Type:     []uint8(`1.2.840.113556.1.4.319`),
				Desc:     []uint8(`Paged Results Control`),
				Disabled: true,
			},
			{
				DN:   []uint8(`cn=1.2.840.113556.1.4.805,cn=controls,cn=config`),
				Type: []uint8(`1.2.840.113556.1.4.805`),
				Desc: []uint8(`Subtree Delete Request Control`),
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.4203.1.10.1,cn=controls,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.4203.1.10.1`),
				Desc: []uint8(`RFC 3671 Subentries Control`),
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.12,cn=controls,cn=config`),
				Type:     []uint8(`1.3.6.1.1.12`),
				Desc:     []uint8(`RFC 4528 Assertion Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.4203.1.9.1.1,cn=controls,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.4203.1.9.1.1`),
				Desc:     []uint8(`RFC 4533 Content Synchronization Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=2.16.840.1.113730.3.4.18,cn=controls,cn=config`),
				Type:     []uint8(`2.16.840.1.113730.3.4.18`),
				Desc:     []uint8(`draft-weltman-ldapv3-proxy Proxy Authorization v2`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.22,cn=controls,cn=config`),
				Type:     []uint8(`1.3.6.1.1.22`),
				Desc:     []uint8(`RFC 6171 Don't Use Copy Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.2.826.0.1.3344810.2.3,cn=controls,cn=config`),
				Type:     []uint8(`1.2.826.0.1.3344810.2.3`),
				Desc:     []uint8(`RFC 6171 Matched Values Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.13.1,cn=controls,cn=config`),
				Type:     []uint8(`1.3.6.1.1.13.1`),
				Desc:     []uint8(`RFC 4527 Pre-read Request and Response Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.13.2,cn=controls,cn=config`),
				Type:     []uint8(`1.3.6.1.1.13.2`),
				Desc:     []uint8(`RFC 4527 Post-read Request and Response Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=2.16.840.1.113730.3.4.2,cn=controls,cn=config`),
				Type:     []uint8(`2.16.840.1.113730.3.4.2`),
				Desc:     []uint8(`RFC 3296 Manage DSA IT Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.2.840.113556.1.4.473,cn=controls,cn=config`),
				Type:     []uint8(`1.2.840.113556.1.4.473`),
				Desc:     []uint8(`Server Side Sorting Control`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.2.840.113556.1.4.474,cn=controls,cn=config`),
				Type:     []uint8(`1.2.840.113556.1.4.474`),
				Desc:     []uint8(`Server Side Sorting Result Control`),
				Disabled: true,
			},
		},
	},
	Features: config.Features{
		DN: []byte(`cn=features,cn=config`),
		Feature: []config.Feature{
			{
				DN:   []uint8(`cn=1.3.6.1.1.14,cn=features,cn=config`),
				Type: []uint8(`1.3.6.1.1.14`),
				Desc: []uint8(`RFC 4525 Modify-Increment Operation`),
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.4203.1.5.1,cn=features,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.4203.1.5.1`),
				Desc: []uint8(`RFC 3673 All Op Attrs`),
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.4203.1.5.2,cn=features,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.4203.1.5.2`),
				Desc: []uint8(`RFC 4529 Attributes By ObjectClass`),
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.1466.20036,cn=features,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.1466.20036`),
				Desc: []uint8(`RFC 4511 Notice of Disconnection`),
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.4203.1.5.3,cn=features,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.4203.1.5.3`),
				Desc:     []uint8(`RFC 4526 Absolute True and False Filters`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.4203.1.5.4,cn=features,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.4203.1.5.4`),
				Desc:     []uint8(`RFC 3866 Language Tags`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.4203.1.5.5,cn=features,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.4203.1.5.5`),
				Desc:     []uint8(`RFC 3866 Language Range Options`),
				Disabled: true,
			},
		},
	},
	Extensions: config.Extensions{
		DN: []uint8(`cn=extensions,cn=config`),
		Extension: []config.Extension{
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.4203.1.11.1,cn=extensions,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.4203.1.11.1`),
				Desc:     []uint8(`RFC 3062 Password Modify Extension`),
				Disabled: true,
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.4203.1.11.3,cn=extensions,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.4203.1.11.3`),
				Desc: []uint8(`RFC 4532 Who Am I? Extension`),
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.1466.20037,cn=extensions,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.1466.20037`),
				Desc:     []uint8(`RFC 2830 StartTLS`),
				Disabled: true,
			},
			{
				DN:   []uint8(`cn=1.3.6.1.1.8,cn=extensions,cn=config`),
				Type: []uint8(`1.3.6.1.1.8`),
				Desc: []uint8(`RFC 3909 Cancel Operation`),
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.21.1,cn=extensions,cn=config`),
				Type:     []uint8(`1.3.6.1.1.21.1`),
				Desc:     []uint8(`RFC 5805 Transaction Start Request`),
				Disabled: true,
			},
			{
				DN:       []uint8(`cn=1.3.6.1.1.21.3,cn=extensions,cn=config`),
				Type:     []uint8(`1.3.6.1.1.21.3`),
				Desc:     []uint8(`RFC 5805 Transaction End Request`),
				Disabled: true,
			},
			{
				DN:   []uint8(`cn=1.3.6.1.4.1.4203.1.11.3,cn=extensions,cn=config`),
				Type: []uint8(`1.3.6.1.4.1.4203.1.11.3`),
				Desc: []uint8(`The LDAP "Who am I?" Extended Operation`),
			},
			{
				DN:       []uint8(`cn=1.3.6.1.4.1.1466.20037,cn=extensions,cn=config`),
				Type:     []uint8(`1.3.6.1.4.1.1466.20037`),
				Desc:     []uint8(`StartTLS`),
				Disabled: true,
			},
		},
	},
	ListenerTLS: config.ListenerTLS{
		DN:     []uint8(`cn=tls,cn=config`),
		Cert:   []uint8(`path/to/go-directory/etc/tls/dsa.pem`),
		Key:    []uint8(`/path/to/go-directory/etc/tls/dsa.key`),
		Issuer: nil,
	},
	DIB: config.DIB{
		DN:         []uint8(`cn=dib,cn=config`),
		OpRoutePfx: []uint8(`9184a152-1330-4363-80ab-2b39ec17917b`),
		DITs: []config.DIT{
			{
				DN:   []uint8(`cn=frontend,cn=dib,cn=config`),
				Name: []uint8(`frontend`),
				Mode: 0444,
				Type: 1,
			},
			{
				DN:           []uint8(`cn=schema,cn=dib,cn=config`),
				Name:         []uint8(`schema`),
				Suffix:       []uint8(`cn=schema`),
				SchemaParams: []uint8(`cn=schema,cn=schemata,cn=config`),
				Mode:         0664,
				Type:         1,
				Prohibited:   13,
			},
			{
				DN:           []uint8(`cn=meta-schema,cn=dib,cn=config`),
				Name:         []uint8(`meta-schema`),
				Suffix:       []uint8(`ou=schema`),
				SchemaParams: []uint8(`cn=schema,cn=schemata,cn=config`),
				SubPol:       1,
				Mode:         0444,
				Type:         1,
			},
			{
				DN:         []uint8(`cn=config,cn=dib,cn=config`),
				Name:       []uint8(`config`),
				Suffix:     []uint8(`cn=config`),
				Mode:       0660,
				Type:       1,
				Prohibited: 4,
			},
			{
				DN:         []uint8(`cn=state,cn=dib,cn=config`),
				Name:       []uint8(`state`),
				Suffix:     []uint8(`cn=state`),
				Mode:       0660,
				Type:       1,
				Prohibited: 13,
			},
		},
	},
}
