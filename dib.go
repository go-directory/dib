package dib

/*
dib.go contains types and methods pertaining to the
X.501 Directory Information Base.
*/

import (
	"bytes"

	"github.com/go-directory/config"
)

/*
DirectoryInformationBase implements the directory information base, or "DIB",
defined in [ITU-T Rec. X.501 cl. 7].

Instances of this type are intended to store one or more parallel (sibling)
instances, i.e.: 'o=example' or 'cn=Monitor', of [DirectoryInformationTree]
which exist on a single DSA. New root trees can be created using the
[DirectoryInformationBase.CreateOrOpenDIT] method.

Glue contexts -- for the purpose of partitioning a certain "branch" of a DIT
to its own dedicated backend while remaining logically subordinate to its
parent -- are supported. New glue contexts can be created using the
[DirectoryInformationTree.CreateOrOpenGlueContext] method.

A DSA is expected to only operate a single instance of this type.

[ITU-T Rec. X.501 cl. 7]: https://www.itu.int/rec/T-REC-X.501
*/
type DirectoryInformationBase struct {
	DITs     map[string]*DirectoryInformationTree
	BuiltIns map[string]*DirectoryInformationTree
	Config   *config.Config
	ord      []string
}

/*
New returns a freshly initialized instance of *[DirectoryInformationBase].
*/
func New(cfg *config.Config) *DirectoryInformationBase {
	d := &DirectoryInformationBase{
		BuiltIns: make(map[string]*DirectoryInformationTree),
		DITs:     make(map[string]*DirectoryInformationTree),
		Config:   cfg,
	}

	emitT("[BASE] New: alloc=map[string]*DirectoryInformationTree")
	emitT("[BASE] CreateOrOpenDIT: alloc=map[string]*DirectoryInformationTree")

	if err := verifyRuntimeConfig(cfg); err != nil {
		emitE("[BASE] New: cfg_valid=false, err=%v", err)
		panic(err)
	}
	emitI("[BASE] New: cfg_valid=true")

	return d
}

/*
CreateOrOpenDIT registers and returns a root instance of *[DirectoryInformationTree].

To extend the return value to include glued subordinate contexts, see the
[DirectoryInformationTree.CreateOrOpenGlueContext] method.
*/
func (r *DirectoryInformationBase) CreateOrOpenDIT(suffix LDAPDN, builtin ...bool) (dit *DirectoryInformationTree) {
	ssfx := string(blc(suffix))
	if _, found := r.BuiltIns[ssfx]; found {
		emitE("[BASE] [?] CreateOrOpenDIT: suffix=%q err=already exists", suffix)
		return
	}

	entry, ok := r.Config.DIB.DIT(suffix)
	if !ok {
		emitE("[BASE] [?] CreateOrOpenDIT: suffix=%q "+
			"err=not found within cn=dib,cn=config",
			suffix)
		return
	}

	label := llabel(entry.Type)

	isBuiltin := len(builtin) > 0 && builtin[0]

	var base Database
	var err error
	if base, err = NewDatabase(entry.Type); err == nil {
		var dn DistinguishedName
		if dn, err = newDN(suffix, true); err == nil {
			dn.Boundary = uint(bytes.Count(suffix, []byte(`,`))) // TODO: skip escaped commas
			dit = &DirectoryInformationTree{
				db:   base,
				dib:  r,
				dir:  string(entry.DataDir),
				typ:  entry.Type,
				root: contextProfile{dn: dn},
			}

			if err = dit.open(entry); err == nil {
				emitT("[BASE] %s CreateOrOpenDIT: cfg_entry=%q suffix=%q name=%q path=%q",
					label, entry.DN, dit.root.dn.Normal, entry.Name, dit.dir)

				if isBuiltin {
					r.BuiltIns[ssfx] = dit
				} else {
					r.DITs[ssfx] = dit
					r.ord = append(r.ord, ssfx)
				}
			}
		}
	}

	if err != nil {
		emitE("[BASE] %s CreateOrOpenDIT: suffix=%q name=%q "+
			"err=failed to create or open: %v",
			label, entry.Suffix, entry.Name, err)
	}

	return
}

/*
DIT returns an instance of *[DirectoryInformationTree] associated with the input
suffix string argument.

This method is mainly used to access a specific [DirectoryInformationTree] based
on a particular subordinate entry residing within.  Depending on the depth of
the suffix argument, this method may be costly to use in high volume.

If the specific root suffix is already known, simply call it from the underlying
"DITs" field map residing within the receiver instance as opposed to calling this
method.
*/
func (r *DirectoryInformationBase) DIT(suffix LDAPDN) (dit *DirectoryInformationTree) {
	start := timeNow()

	dn, err := newDN(suffix, true)
	if err != nil {
		emitE("[BASE] DIT: invalid_dn=%q err=%v", suffix, err)
		return
	}
	emitT("[BASE] DIT: scanning for %q", dn.Case)

	lsfx := lc(suffix.String())
	if bi, found := r.BuiltIns[lsfx]; found {
		emitT("[BASE] DIT: match=true dur=%dms type=built-in suffix=%q",
			timeSince(start).Milliseconds(), lsfx)
		dit = bi
		return
	}

	for k, v := range r.BuiltIns {
		emitT("[BASE] DIT: scanning built-in %q", k)
		if k != "" {
			if bytes.HasSuffix(dn.Normal, v.root.dn.Normal) {
				emitT("[BASE] DIT: match=true dur=%dms type=built-in suffix=%q",
					timeSince(start).Milliseconds(), v.root.dn.Case)
				dit = v
				return
			}
		}
	}

	var recurse func(*DirectoryInformationTree) *DirectoryInformationTree
	recurse = func(tree *DirectoryInformationTree) (out *DirectoryInformationTree) {
		recurseStart := timeNow()
		// if this tree’s root is not an ancestor of the
		// requested DN, nothing under it can match.
		if !bytes.HasSuffix(dn.Normal, tree.root.dn.Normal) {
			return nil
		}

		// try glued children first: deepest match wins.
		L := len(tree.Glue)
		for idx, glue := range tree.Glue {
			emitT("[BASE] DIT: glue recursion: iter=%d suffix=%q",
				idx, glue.root.dn.Normal)
			if out = recurse(glue); out != nil {
				emitT("[BASE] DIT: glue recursion: iter=%d match=true "+
					"recursion_dur=%dms type=built-in suffix=%q",
					idx, timeSince(recurseStart).Milliseconds(),
					glue.root.dn.Case)
				return out
			}
		}

		emitT("[BASE] DIT: glue recursion: match=false recursion_dur=%dms "+
			"iters=%d fallback=%q", timeSince(recurseStart).Milliseconds(),
			L, tree.root.dn.Normal)
		return tree
	}

	// Iterate through all DITs within the receiver DIB,
	// call recurse on each one of them.
	for i := 0; i < len(r.ord) && dit == nil; i++ {
		dit = recurse(r.DITs[r.ord[i]])
	}

	if dit == nil {
		emitW("[BASE] DIT: match=false dur=%dms suffix=%q",
			timeSince(start).Milliseconds(), dn.Normal)
	}

	return
}

var storedProcedures = make(map[string]StoredProcedure)
