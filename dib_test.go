package dib

import (
	//"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/go-directory/common"
	"github.com/go-directory/config"
)

func TestKeyCodecs(t *testing.T) {
	for _, try := range []struct {
		RawValue  []byte
		Label     string
		ExpectAT  bool
		ExpectVal bool
		ID        uint64
		AT        []byte
		Val       []byte
	}{
		{
			RawValue: []byte(`cn=Some,ou=Kind,ou=Of,dc=Distinguished,dc=Name`),
			Label:    "inappropriate key",
		},
		{
			RawValue: []byte(`fe80abcd34f6782393eeeeeffffffff`),
			Label:    "bogus",
		},
		{
			RawValue: nil,
			Label:    "nil",
		},
		{
			RawValue: []byte{},
			Label:    "zero",
		},
		{
			ID:        uint64(12345),
			AT:        []byte(`2.5.4.3`),
			Val:       []byte(`Test`),
			Label:     "key/value combo",
			ExpectAT:  true,
			ExpectVal: true,
		},
		{
			ID:       uint64(12345),
			AT:       []byte(`2.5.4.3`),
			ExpectAT: true,
			Label:    "valueless key",
		},
		{
			ID:        uint64(12345),
			AT:        []byte{0x2}, // literally any distinct single byte would be fine.
			Val:       []byte("Test"),
			ExpectAT:  true,
			ExpectVal: true,
			Label:     "Fake attr, real val",
		},
	} {
		var (
			gotAT, gotVal bool
			//id            uint64
			at, val []byte
		)

		if try.RawValue != nil {
			_, at, val = DecodeKey(try.RawValue)
		} else {
			k := EncodeKey(try.ID, try.AT, try.Val)
			_, at, val = DecodeKey(k)
		}

		gotAT = len(at) > 0
		gotVal = len(val) > 0

		if gotAT != try.ExpectAT {
			t.Errorf("%s [%s encoding] failed:\n\twant: %t\n\tgot:  %t",
				t.Name(), try.Label, try.ExpectAT, gotAT)
		}

		if gotVal != try.ExpectVal {
			t.Errorf("%s [%s encoding] failed:\n\twant: %t\n\tgot:  %t",
				t.Name(), try.Label, try.ExpectVal, gotVal)
		}

		//t.Logf("%s [%s encoding] id=%d at=%q val=%q",
		//	t.Name(), try.Label, id, at, val)
	}
}

// work-in-progress
func TestDIB(t *testing.T) {
	rollbackIfErr := func(tx Tx, err error) {
		if err != nil {
			tx.Rollback()
			t.Fatalf("%s failed: %v", t.Name(), err)
		}
	}

	var (
		n1234         = []byte(`1234`)
		staticVal     = n1234
		statName      = []byte(`staticValue`)
		dIB           = New(testConfig)
		stateDynSeq   uint64
		exampleDynSeq uint64
	)

	for _, treeCfg := range testConfig.DIB.DITs {
		dIT := dIB.CreateOrOpenDIT(treeCfg.Suffix, false)
		if dIT == nil {
			t.Fatalf("%s failed [%q]: failed to CreateOrOpen",
				t.Name(), treeCfg.Suffix)
		}

		tx, err := dIT.DB().Begin(true)
		if err != nil {
			rollbackIfErr(tx, err)
		}

		var (
			id2dn  = tx.Bucket(id2dnK)
			dn2id  = tx.Bucket(dn2idK)
			nml2id = tx.Bucket(nml2idK)
			id2nml = tx.Bucket(id2nmlK)
			canon  = tx.Bucket(canonK)
			sfx    = string(treeCfg.Suffix)
			ctr    = &common.Counter{}
		)

		ctr.Increment(1234)

		switch sfx {
		case `cn=state`:

			rollbackIfErr(tx, canon.Put(statName, staticVal))

			stateDynSeq = 0
			dynKey := EncodeKey(stateDynSeq, []byte(`1.3.6.1.4.1.56521.999.1234`), nil)
			canon.PutDynamic(dynKey, func() []byte { // actual SP func
				return []byte(strconv.FormatUint(ctr.Count(), 10))
			})

		case `dc=example,dc=com`:

			n := id2dn.Sequence()
			exampleDynSeq = n
			seq := itob(n)
			id2dn.PutMirror(seq, treeCfg.Suffix, dn2id)
			id2nml.PutMirror(seq, treeCfg.Suffix, nml2id)

			canon.PutKey(EncodeKey(n, []byte(`0.9.2342.19200300.100.1.25`), []byte(`example`)))
			canon.PutKey(EncodeKey(n, []byte(`0.9.2342.19200300.100.1.25`), []byte(`com`)))
			canon.PutKey(EncodeKey(n, []byte(`2.5.4.13`), []byte(`example.com`)))
			canon.PutKey(EncodeKey(n, []byte(`1.3.6.1.1.20`), treeCfg.Suffix))

			dynKey := EncodeKey(n, []byte(`1.3.6.1.4.1.56521.999.1234`), nil)
			canon.PutDynamic(dynKey, func() []byte {
				return []byte(strconv.FormatUint(ctr.Count(), 10))
			})
			id2dn.NextSequence()

		}

		if err = tx.Commit(); err != nil {
			t.Fatalf("%s (%s) commit failed: %v",
				t.Name(), sfx, err)
		}
	}

	{
		sfx := `cn=state`
		tx, err := dIB.DITs[sfx].DB().Begin(false)
		label := llabel(tx.Type())
		if err != nil {
			t.Fatalf("%s %s failed: suffix=%q err=%v",
				t.Name(), label, sfx, err)
		}

		static := tx.Bucket(canonK).Get(statName)

		dynKey := EncodeKey(stateDynSeq, []byte(`1.3.6.1.4.1.56521.999.1234`), nil)
		sp := tx.Bucket(canonK).Get(dynKey)

		if !beq(static, staticVal) {
			t.Errorf("%s %s failed [static]:\n\twant: %q\n\tgot:  %q",
				t.Name(), label, staticVal, static)
		}
		if !beq(sp, n1234) {
			t.Errorf("%s %s failed [dynamic]:\n\twant: %q\n\tgot:  %q",
				t.Name(), label, n1234, sp)
		}
	}

	{
		sfx := `dc=example,dc=com`
		tx, err := dIB.DITs[sfx].DB().Begin(false)
		label := llabel(tx.Type())
		if err != nil {
			t.Fatalf("%s %s failed: suffix=%q err=%v",
				t.Name(), label, sfx, err)
		}

		dynKey := EncodeKey(exampleDynSeq, []byte(`1.3.6.1.4.1.56521.999.1234`), nil)
		sp := tx.Bucket(canonK).Get(dynKey)

		if !beq(sp, n1234) {
			t.Errorf("%s %s failed [dynamic]:\n\twant: %q\n\tgot:  %q",
				label, t.Name(), n1234, sp)
		}

		// TODO: improve me
		os.RemoveAll(string(testConfig.DIB.DITs[5].DataDir) + `/example`)
	}
}

/*
testConfig is a manually assembled instance of [config.Config]
for generalized testing. This is a big var, so we want to keep
it at the bottom of this file.
*/
var testConfig = &config.Config{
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
		SizeLimit: 0x1f4, // 500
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
			{
				DN:      []uint8(`cn=example,cn=dib,cn=config`),
				Name:    []uint8(`example`),
				Suffix:  []uint8(`dc=example,dc=com`),
				Mode:    0660,
				Type:    2,
				DataDir: []byte(os.TempDir()),
			},
		},
	},
}
