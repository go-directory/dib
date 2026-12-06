package dib

import (
	"sort"

	"github.com/go-directory/dib/internal/bolt"
)

/*
StoredProcedure implements a closure type meant to return a
dynamic value -- using standard bolt interactive procedures --
that is NOT derived from the underlying database in reality.

A major use case for instances of this type is to implement
the "cn=monitor" DIT, which is simply a directory tree that
houses metrics pertaining to the state and health of the
underlying directory service.

But monitoring data is special. It is prone to not only wild
fluctuations, but in certain cases the data may not even exist
as a literal value. Instead, some values are purely formulaic.
As such, it would be a poor design choice to store (and likely
compute) this data using conventional means (even when using
an ephemeral DIT).

Instead, use of a stored procedure allows for a "source" --
such as a "counter" type via pointer reference -- to be
"wrapped" as a procedural call. It is only executed when it
is called -- directly or indirectly -- following receipt of a
directory operation such as a "SearchRequest" or "CompareRequest".

The end result is access to data that is only stored in memory,
but with no special steps required beyond routine "Bucket.Get"
calls. Furthermore, as monitoring data is often meant to be
"session specific", memory-based elements are automatically
flushed at runtime termination, thus no manual purging of any
database is required. At runtime start, the "cn=monitor" DIT
initialization process will insert all procedures at their
appropriate junctions.

See the "Bucket.PutDynamic" method for a means of adding a
new stored procedure.
*/
type StoredProcedure func() []byte

/*
pBucket implements a persistent [Bucket].
*/
type pBucket struct {
	bk *bolt.Bucket
	db Database
}

/*
eBucket implements an ephemeral [Bucket].
*/
type eBucket struct {
	store *eDB
	seq   uint64
	sort  bool
	root  *eBucket
	kv    map[string]any
	bk    map[string]*eBucket
	tx    Tx

	// ordering support
	keys []string
	pos  map[string]int
}

/*
Tx returns the tx of the Bucket.
*/
func (r *eBucket) Tx() Tx {
	var tx = &eTx{}
	if !r.IsZero() {
		tx = r.tx.(*eTx)
		emitT("[BUCKET] %s Tx: new", llabel(r.Type()))
	}

	return tx
}

/*
Tx returns the tx of the Bucket.
*/
func (r *pBucket) Tx() Tx {
	var tx = &pTx{}
	if !r.IsZero() {
		if r.bk != nil {
			tx.tx = r.bk.Tx()
			tx.db = r.db
			emitT("[BUCKET] %s Tx: new", llabel(r.Type()))
		} else {
			emitT("PBKTX WTF")
		}
	} else {
		emitT("PBKTX WTF2")
	}

	return tx
}

/*
ForEach executes a function for each key/value pair in a Bucket.

If the provided function returns an error then the iteration is stopped
and the error is returned to the caller. The provided function must not
modify the Bucket; this will result in undefined behavior.
*/
func (r *eBucket) ForEach(fn func(k, v []byte) error) error {
	if r.IsZero() {
		emitErr(ErrNilTx)
		return ErrNilTx
	}

	var err error
	c := r.Cursor()
	for k, v := c.First(); k != nil && err == nil; k, v = c.Next() {
		_, at, val := DecodeKey(k)
		v1 := len(v) > 0
		v2 := len(val) > 0
		if v1 && !v2 {
			label := llabel(r.Type())
			switch len(v) {
			case 1:
				switch v[0] {
				case 0x1:
					// bucket reference
					emitT("[BUCKET] %s [DBR] ForEach: recursing into bucket %v",
						label, k)
					err = r.Tx().Bucket(v[1:]).ForEach(fn)
					emitT("[BUCKET] %s [DBR] ForEach: exited bucket %v",
						label, k)
					continue
				case 0x2:
					// stored procedure?
					if spreg := r.Tx().DB().(*eDB).sp; spreg != nil {
						emitT("[BUCKET] %s [SP] ForEach: key=%q", label, at)
						var sp StoredProcedure
						var found bool
						if sp, found = spreg[keyString(k)]; found { // try key as-is
							v = sp()
						} else if sp, found = spreg[keyString(at)]; found { // attr fallback
							v = sp()
						}
						emitT("[BUCKET] %s [SP] ForEach: key=%q ok=%t",
							label, at, found)
					}
				}
			}
		} else if v2 {
			v = val
		}
		err = fn(k, v)
	}

	emitErr(err)

	return err
}

/*
ForEach executes a function for each key/value pair in a Bucket.

If the provided function returns an error then the iteration is stopped
and the error is returned to the caller. The provided function must not
modify the Bucket; this will result in undefined behavior.
*/
func (r *pBucket) ForEach(fn func(k, v []byte) error) (err error) {
	if r.bk != nil {
		var err error
		c := r.Cursor()
		for k, v := c.First(); k != nil && err == nil; k, v = c.Next() {
			_, at, val := DecodeKey(k)
			v1 := len(v) > 0
			v2 := len(val) > 0
			if v1 && !v2 {
				label := llabel(r.Type())
				switch len(v) {
				case 1:
					switch v[0] {
					case 0x1:
						// bucket reference
						emitT("[BUCKET] %s [DBR] ForEach: recursing into bucket %v", label, k)
						err = r.Tx().Bucket(v[1:]).ForEach(fn)
						emitT("[BUCKET] %s [DBR] ForEach: exited bucket %v", label, k)
						continue
					case 0x2:
						// stored procedure?
						if spreg := r.Tx().DB().(*pDB).sp; spreg != nil {
							var sp StoredProcedure
							var found bool
							emitT("[BUCKET] %s [SP] ForEach: key=%q", label, at)
							if sp, found = spreg[keyString(k)]; found { // try key as-is
								v = sp()
							} else if sp, found = spreg[keyString(at)]; found { // attr fallback
								v = sp()
							}
							emitT("[BUCKET] %s [SP] ForEach: key=%q ok=%t",
								label, at, found)
						}
					}
				}
			} else if v2 {
				v = val
			}

			err = fn(k, v)
		}

		emitErr(err)
	}

	return
}

/*
Type returns 1, or 0 if uninitialized.
*/
func (r *eBucket) Type() int {
	var i int
	if !r.IsZero() {
		i = 1
	}
	return i
}

/*
Type returns 2, or 0 if uninitialized.
*/
func (r *pBucket) Type() int {
	var i int
	if !r.IsZero() {
		i = 2
	}
	return i
}

/*
Writable returns whether the Bucket is writable.
*/
func (r *eBucket) Writable() bool {
	var w bool
	if !r.IsZero() {
		w = r.Tx().Writable()
	}

	return w
}

/*
Writable returns whether the Bucket is writable.
*/
func (r *pBucket) Writable() bool {
	var w bool
	if !r.Tx().IsZero() {
		w = r.Tx().Writable()
	}

	return w
}

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *eBucket) IsZero() bool { return r == &eBucket{} }

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *pBucket) IsZero() bool { return r == &pBucket{} }

/*
Cursor returns an instance of [Cursor].
*/
func (r *eBucket) Cursor() Cursor {
	var c *eCursor = &eCursor{}
	if r.IsZero() {
		return c
	}
	// Use existing keys slice; copy for cursor isolation
	label := llabel(r.Type())
	kl := len(r.keys)
	keys := make([]string, kl)
	emitT("[BUCKET] %s Cursor: alloc=[]string, len=%d",
		label, kl)
	copy(keys, r.keys)
	c.store = r.store
	c.keys = keys
	c.bk = r
	emitT("[BUCKET] %s Cursor: new", label)
	return c
}

/*
Cursor returns an instance of [Cursor].
*/
func (r *pBucket) Cursor() Cursor {
	var c *pCursor = &pCursor{}
	if r.bk != nil {
		label := llabel(r.Type())
		c.c = r.bk.Cursor()
		emitT("[BUCKET] %s Cursor: new", label)
	}

	return c
}

/*
Sort performs no useful function. This method is only
meaningful when used upon an ephemeral bucket.
*/
func (r *pBucket) Sort(_ bool) {}

/*
Sort will instruct the receiver instance to present
keys sorted naturally if a value of true is provided.

A value of false, the default, disables natural sorting.
*/
func (r *eBucket) Sort(b bool) { r.sort = b }

/*
PutDynamic assigns the provided dynamic caller to the receiver's
dynamic registry in association with the provided key.

The key should be in the standard <id><attr> format, minus any
value.

The dynFunc instance should be that which returns the needed
value.

"Values" of this form are accessed using the standard "Get" method.
*/
func (r *eBucket) PutDynamic(key []byte, dynFunc StoredProcedure) {
	if len(key) > 0 {
		label := llabel(r.Type())
		k := keyString(key)
		if r.kv == nil {
			r.kv = make(map[string]any)
			emitT("[BUCKET] %s PutDynamic: "+
				"key=%q alloc=map[string]any",
				label, key)
		}
		if _, exists := r.kv[k]; !exists {
			r.insertKey(k)
		}
		r.Tx().DB().(*eDB).sp[keyString(key)] = dynFunc
		emitT("[BUCKET] %s PutDynamic: After alloc: %#v",
			label, r.Tx().DB().(*eDB).sp[keyString(key)])
		r.kv[k] = []byte{0x2} // SP indicator
		emitT("[BUCKET] %s PutDynamic: key=%q", label, key)
	}
}

/*
PutDynamic assigns the provided dynamic caller to the receiver's
dynamic registry in association with the provided key.

The key should be in the standard <id><attr> format, minus any
value.

The dynFunc instance should be that which returns the needed
value.

"Values" of this form are accessed using the standard "Get" method.
*/
func (r *pBucket) PutDynamic(key []byte, dynFunc StoredProcedure) {
	if len(key) > 0 {
		label := llabel(r.Type())
		r.Tx().DB().(*pDB).sp[keyString(key)] = dynFunc
		emitT("[BUCKET] %s PutDynamic: After alloc: %#v",
			label, r.Tx().DB().(*pDB).sp[keyString(key)])
		emitErr(r.Put(key, []byte{0x2}))
		emitT("[BUCKET] %s [SP] PutDynamic: new key=%q", label, key)
	}
}

/*
Exists returns a Boolean value indicative of the provided
key input value being present in the receiver instance.

This method returns true if the underlying value associated
with key is not nil, even if said value is zero.
*/
func (r *pBucket) Exists(key []byte) bool {
	return r.Get(key) != nil
}

/*
Get returns the []byte value associated with key.
*/
func (r *pBucket) Get(key []byte) (val []byte) {
	if !r.IsZero() && r.bk != nil && len(key) > 0 {
		k := keyString(key)
		val = r.bk.Get(key)
		literal := true
		label := llabel(r.Type())
		switch len(val) {
		case 1:
			switch val[0] {
			case 0x2:
				emitT("[BUCKET] %s Get: try SP for key %q", label, k)
				if fn, found := r.Tx().DB().(*pDB).sp[k]; found {
					val = fn()
					literal = false
				}
			}
		}
		emitT("[BUCKET] %s Get: found key=%q val_len=%d literal=%t",
			label, key, len(val), literal)
	}

	return
}

/*
Exists returns a Boolean value indicative of the provided
key input value being present in the receiver instance.

This method returns true if the underlying value associated
with key is not nil, even if said value is zero.
*/
func (r *eBucket) Exists(key []byte) bool {
	return r.Get(key) != nil
}

/*
Get returns the []byte value associated with key.
*/
func (r *eBucket) Get(key []byte) (val []byte) {
	k := keyString(key)
	if value, ok := r.kv[k]; ok {
		x := value.([]byte)
		literal := true
		switch len(x) {
		case 1:
			switch x[0] {
			case 0x2:
				if fn, found := r.Tx().DB().(*eDB).sp[k]; found {
					val = fn()
					literal = false
				}
			}
		default:
			val = x
		}
		emitT("[BUCKET] %s Get: found key=%q val_len=%d literal=%t",
			llabel(r.Type()), key, len(val), literal)
	}

	return
}

/*
Put returns an error following an attempt to associate key with value
within the receiver instance.
*/
func (r *pBucket) Put(key, value []byte) error {
	err := r.bk.Put(key, value)
	emitErr(err)
	emitT("[BUCKET] %s Put: found key=%q val_len=%d",
		llabel(r.Type()), key, len(value))
	return err
}

/*
PutBig returns an error following an attempt to encode the input values
argument as a big endian "blob" and write it to the receiver.

Usage of this method should only apply to very large value sets (where
write performance is critical). Usage of this method should be tracked.
*/
func (r *pBucket) PutBig(key []byte, values [][]byte) error {
	err := r.Put(key, encodeByteSlices(values))
	emitErr(err)
	return err
}

func (r *eBucket) insertKey(key string) {
	if r.pos == nil {
		r.pos = make(map[string]int, len(r.kv))
		emitT("[BUCKET] %s key=%q alloc=map[string]int",
			llabel(r.Type()), key)
	}
	if r.sort {
		// find insertion index using binary search on keys
		i := sort.Search(len(r.keys), func(i int) bool {
			return !natLess(r.keys[i], key) // keys[i] >= key
		})
		r.keys = append(r.keys, "")
		copy(r.keys[i+1:], r.keys[i:])
		r.keys[i] = key
		// update pos map
		for j := i; j < len(r.keys); j++ {
			r.pos[r.keys[j]] = j
		}
	} else {
		r.keys = append(r.keys, key)
		r.pos[key] = len(r.keys) - 1
	}
}

/*
PutMirror returns an error following an attempt in associating a -> b
in the receiver, and b -> a in the opposite [Bucket] o. Neither [Bucket]
will have its sequence advanced, as this is expected of the caller if
desired.

Use of this method is intended for cases in which a particular [Bucket]
needs a reverse-lookup counterpart [Bucket] instance, usually for read
performance reasons.

This method is NOT intended for use with regards to "blob"-based multi
valued key values.
*/
func (r *pBucket) PutMirror(a, b []byte, o Bucket) error {
	var err error
	emitT("[BUCKET] %s PutMirror: key=%q <-> val=%q",
		llabel(r.Type()), a, b)
	if err = r.Put(a, b); err == nil {
		err = o.Put(b, a)
	}
	emitErr(err)

	return err
}

/*
PutKey returns an error following an attempt to add the specified key
to the receiver. A zero length (non nil) []byte instance is automatically
set as the value.

This is useful for maintaining buckets that are purely ordered keys with
no values (or where the values are actually part of the key).
*/
func (r *pBucket) PutKey(key []byte) error {
	err := r.Put(key, []byte{})
	emitErr(err)
	emitT("[BUCKET] %s PutKey: key=%q",
		llabel(r.Type()), key)
	return err
}

/*
GetBig returns slices of []byte instances alongside an error following
an attempt to decode the big endian "blob" associated with key into an
instance of [][]byte.

It is an error to use this method upon any [Bucket] with a key that
was not used in a previous call to the Bucket.PutBig method.

To extract but NOT decode the value, simply use Bucket.Get instead.
*/
func (r *pBucket) GetBig(key []byte) (decoded [][]byte, err error) {
	if get := r.Get(key); get != nil {
		decoded, err = decodeByteSlices(get)
		emitErr(err)
	}

	return
}

/*
Put returns an error following an attempt to associate key with value
within the receiver instance. The same requirements that *bolt.Bucket
instances honor -- such as a positive writability state -- apply here.
*/
func (r *eBucket) Put(key []byte, v []byte) error {
	k := keyString(key)
	label := llabel(r.Type())
	if r.kv == nil {
		r.kv = make(map[string]any)
		emitT("[BUCKET] %s key=%q alloc=map[string]any",
			label, key)
	}
	if _, exists := r.kv[k]; !exists {
		r.insertKey(k)
	}
	r.kv[k] = append([]byte(nil), v...)
	emitT("[BUCKET] %s Put: found key=%q val_len=%d",
		label, key, len(v))
	return nil
}

/*
PutBig returns an error following an attempt to encode the input values
argument as a big endian "blob" and write it to the receiver.

Usage of this method should only apply to very large value sets (where
write performance is critical). Usage of this method should be tracked.
*/
func (r *eBucket) PutBig(key []byte, values [][]byte) error {
	err := r.Put(key, encodeByteSlices(values))
	emitErr(err)
	return err
}

/*
GetBig returns slices of []byte instances alongside an error following
an attempt to decode the big endian "blob" associated with key into an
instance of [][]byte.

It is an error to use this method upon any [Bucket] with a key that
was not used in a previous call to the Bucket.PutBig method.

To extract but NOT decode the value, simply use Bucket.Get instead.
*/
func (r *eBucket) GetBig(key []byte) (decoded [][]byte, err error) {
	if get := r.Get(key); get != nil {
		decoded, err = decodeByteSlices(get)
		emitErr(err)
	}

	return
}

/*
PutMirror returns an error following an attempt in associating a -> b
in the receiver, and b -> a in the opposite [Bucket] o. Neither [Bucket]
will have its sequence advanced, as this is expected of the caller.

Use of this method is intended for cases in which a particular [Bucket]
needs a reverse-lookup counterpart [Bucket] instance, usually for read
performance reasons.

This method is NOT intended for use with regards to "blob"-based multi
valued key values.
*/
func (r *eBucket) PutMirror(a, b []byte, o Bucket) error {
	var err error
	emitT("[BUCKET] %s PutMirror: key=%q <-> val=%q",
		llabel(r.Type()), a, b)

	if err = r.Put(a, b); err == nil {
		err = o.Put(b, a)
	}
	emitErr(err)
	return err
}

/*
PutKey returns an error following an attempt to add the specified key
to the receiver. A zero length (non nil) []byte instance is automatically
set as the value.

This is useful for maintaining buckets that are purely ordered keys with
no values (or where the values are actually part of the key).
*/
func (r *eBucket) PutKey(key []byte) error {
	emitT("[BUCKET] %s PutKey: key=%q",
		llabel(r.Type()), key)

	err := r.Put(key, []byte{})
	emitErr(err)
	return err
}

/*
DeleteBucket deletes a Bucket at the given key. Returns an error if the
Bucket does not exists, or if the key represents a non-Bucket value.
*/
func (r *pBucket) DeleteBucket(key []byte) error {
	var err error = ErrNilTx
	if !r.Tx().IsZero() {
		err = r.bk.DeleteBucket(key)
		emitT("[BUCKET] %s DeleteBucket: key=%q",
			llabel(r.Type()), key)
		emitErr(err)
	}
	return err
}

/*
DeleteBucket deletes a Bucket at the given key. Returns an error if the
Bucket does not exists, or if the key represents a non-Bucket value.
*/
func (r *eBucket) DeleteBucket(key []byte) error {
	k := keyString(key)
	var err error

	if r.tx.IsZero() {
		err = ErrNilTx
	} else if !r.Writable() {
		err = ErrNotWritable
	} else if _, ok := r.bk[k]; !ok {
		err = errBucketName(ErrBucketNotFound, k)
	}

	if err == nil {
		delete(r.bk, k)
		emitT("[BUCKET] %s DeleteBucket: key=%q:",
			llabel(r.Type()), key)
	}
	emitErr(err)
	return err
}

/*
Delete returns an error following an attempt to remove key and its associated
value from within the receiver instance.
*/
func (r *pBucket) Delete(key []byte) error {
	var err error = ErrNilTx
	if !r.Tx().IsZero() {
		label := llabel(r.Type())
		if r.bk != nil {
			if r.Tx().DB().(*pDB).sp != nil {
				delete(r.Tx().DB().(*pDB).sp, keyString(key))
				emitT("[BUCKET] %s [SP] Delete: key=%q",
					label, key)
			}
			err = r.bk.Delete(key)
		}
		emitT("[BUCKET] %s Delete: key=%q", label, key)
	}
	emitErr(err)
	return err
}

/*
Delete returns an error following an attempt to remove key and its associated
value from within the receiver instance.
*/
func (r *eBucket) Delete(k []byte) error {
	key := keyString(k)
	label := llabel(r.Type())
	if r.Tx().DB().(*eDB).sp != nil {
		emitT("[BUCKET] %s [SP] Delete: key=%q", label, key)
		delete(r.Tx().DB().(*eDB).sp, key)
	}

	if _, exists := r.kv[key]; exists {
		delete(r.kv, key)
		r.deleteKey(key)
		emitT("[BUCKET] %s Delete: key=%q", label, key)
	}
	return nil
}

func (r *eBucket) deleteKey(key string) {
	if idx, ok := r.pos[key]; ok {
		// remove from keys slice
		copy(r.keys[idx:], r.keys[idx+1:])
		r.keys = r.keys[:len(r.keys)-1]
		delete(r.pos, key)
		// update pos for shifted keys
		for j := idx; j < len(r.keys); j++ {
			r.pos[r.keys[j]] = j
		}
	}
}

/*
DeleteMirror returns an error following an attempt to delete key a
from the receiver, and key b from the opposite [Bucket] o. Neither
[Bucket] will have its sequence modified, as this is expected of
the caller if desired.

Use of this method is intended for cases in which the respective values
were added using the PutMirror method upon the same [Bucket] instances.

This method is NOT intended for use with regards to "blob"-based multi
valued key values.
*/
func (r *pBucket) DeleteMirror(a, b []byte, o Bucket) error {
	var err error
	if err = r.Delete(a); err == nil {
		err = r.Delete(b)
		emitT("[BUCKET] %s DeleteMirror: key=%q <-> val=%q",
			llabel(r.Type()), a, b)
	}
	emitErr(err)
	return err
}

/*
DeleteMirror returns an error following an attempt to delete key a
from the receiver, and key b from the opposite [Bucket] o. Neither
[Bucket] will have its sequence modified, as this is expected of
the caller if desired.

Use of this method is intended for cases in which the respective values
were added using the PutMirror method upon the same [Bucket] instances.

This method is NOT intended for use with regards to "blob"-based multi
valued key values.
*/
func (r *eBucket) DeleteMirror(a, b []byte, o Bucket) error {
	var err error
	if err = r.Delete(a); err == nil {
		err = r.Delete(b)
		emitT("[BUCKET] %s DeleteMirror: key=%q <-> val=%q",
			llabel(r.Type()), a, b)
	}
	emitErr(err)
	return err
}

/*
Buckets returns slices of []byte instances, each representing
the key of a [Bucket] instance.

Note that this is inefficient by nature and should only be used
as a last resort, or in rare special cases.
*/
func (r *eBucket) Buckets() (b [][]byte) {
	if !r.IsZero() {
		for k := range r.bk {
			b = append(b, []byte(k))
		}
	}

	return
}

/*
Buckets returns slices of []byte instances, each representing
the key of a [Bucket] instance.

Note that this is inefficient by nature and should only be used
as a last resort, or in rare special cases.
*/
func (r *pBucket) Buckets() (b [][]byte) {
	emitErr(r.ForEach(func(name, value []byte) error {
		if r.Get(name) == nil {
			b = append(b, name)
		}
		return nil
	}))

	return
}

/*
Keys returns an instance of [][]byte, where each slice []byte
instance contains a single key found within the receiver instance.

Note that this is inefficient by nature and should only be used
as a last resort, or in rare special cases.
*/
func (r *eBucket) Keys() (k [][]byte) {
	if !r.IsZero() {
		for x, v := range r.kv {
			if v != nil {
				k = append(k, []byte(x))
			}
		}
	}

	return
}

/*
Keys returns an instance of [][]byte, where each slice []byte
instance contains a single key found within the receiver instance.

Note that this is inefficient by nature and should only be used
as a last resort, or in rare special cases.
*/
func (r *pBucket) Keys() (k [][]byte) {
	emitErr(r.ForEach(func(name, value []byte) error {
		if r.Get(name) != nil {
			k = append(k, name)
		}
		return nil
	}))

	return
}

/*
CreateBucket returns an instance of [Bucket] alongside an error following
an attempt to create a new [Bucket] identified by name.
*/
func (r *pBucket) CreateBucket(name []byte) (Bucket, error) {
	b, err := r.bk.CreateBucket(name)
	emitT("[BUCKET] %s CreateBucket: key=%q", llabel(r.Type()), name)
	emitErr(err)
	return &pBucket{bk: b}, err
}

/*
CreateBucket returns an instance of [Bucket] alongside an error following
an attempt to create a new [Bucket] identified by name.
*/
func (r *eBucket) CreateBucket(name []byte) (Bucket, error) {
	if r.tx.IsZero() {
		emitErr(ErrNilTx)
		return &eBucket{}, ErrNilTx
	}
	// Convert byte slice to string
	strName := keyString(name)

	// Check if Bucket already exists
	if _, ok := r.bk[strName]; ok {
		err := errBucketName(ErrBucketExists, strName)
		emitErr(err)
		return nil, err
	}

	label := llabel(r.Type())

	// Create new Bucket
	r.bk[strName] = &eBucket{
		store: r.store,
		root:  r,
		tx:    r.tx,
		bk:    make(map[string]*eBucket),
		kv:    make(map[string]any),
	}
	emitT("[BUCKET] %s CreateBucket: name=%q alloc=map[string]any",
		label, name)
	emitT("[BUCKET] %s CreateBucket: name=%q alloc=map[string]*eBucket",
		label, name)
	emitT("[BUCKET] %s CreateBucket: name=%q", label, name)
	return r.bk[strName], nil
}

/*
CreateBucketIfNotExists returns an instance of [Bucket] alongside an error
following an attempt to retrieve OR create a [Bucket] identified by name.
*/
func (r *eBucket) CreateBucketIfNotExists(name []byte) (Bucket, error) {
	b := &eBucket{}

	if r.tx.IsZero() {
		emitErr(ErrNilTx)
		return b, ErrNilTx
	}

	// Convert byte slice to string
	strName := keyString(name)
	label := llabel(r.Type())

	emitT("[BUCKET] %s Creating or calling bucket %q",
		label, strName)

	var ok bool
	if b, ok = r.bk[strName]; !ok {
		// Create new Bucket
		r.bk[strName] = &eBucket{
			store: r.store,
			root:  r,
			tx:    r.tx,
			bk:    make(map[string]*eBucket),
			kv:    make(map[string]any),
		}
		emitT("[BUCKET] %s CreateBucketIfNotExists: name=%q alloc=map[string]any",
			label, name)
		emitT("[BUCKET] %s CreateBucketIfNotExists: name=%q alloc=map[string]*eBucket",
			label, name)
		b = r.bk[strName]
	}
	emitT("[BUCKET] %s CreateBucketIfNotExists: name=%q", label, name)

	return b, nil
}

/*
CreateBucketIfNotExists returns an instance of [Bucket] alongside an error
following an attempt to retrieve OR create a [Bucket] identified by name.
*/
func (r *pBucket) CreateBucketIfNotExists(name []byte) (Bucket, error) {
	var (
		b   *pBucket = &pBucket{}
		err error
	)

	if !r.Tx().IsZero() {
		var _b *bolt.Bucket
		_b, err = r.bk.CreateBucketIfNotExists(name)
		emitErr(err)
		b = &pBucket{db: r.db, bk: _b}
		emitT("[BUCKET] %s CreateBucketIfNotExists: name=%q",
			llabel(r.Type()), name)
	}

	return b, err
}

/*
Bucket returns an instance of [Bucket] found within the receiver instance,
or a zero [Bucket] if not present.
*/
func (r *pBucket) Bucket(name []byte) Bucket {
	var b *pBucket = &pBucket{}
	if !r.Tx().IsZero() {
		if r.bk != nil {
			b = &pBucket{db: r.db, bk: r.bk.Bucket(name)}
		}
	}
	emitT("[BUCKET] %s Bucket: key=%q", llabel(r.Type()), name)
	return b
}

/*
Bucket returns an instance of [Bucket] found within the receiver instance,
or a zero [Bucket] if not present.
*/
func (r *eBucket) Bucket(name []byte) Bucket {
	var b *eBucket = &eBucket{}
	if !r.IsZero() {
		strName := keyString(name)
		b, _ = r.bk[strName]
		emitT("[BUCKET] %s Bucket: key=%q", llabel(r.Type()), name)
	}
	return b
}

/*
Sequence returns the current integer for the Bucket without incrementing it.
*/
func (r *eBucket) Sequence() uint64 {
	var seq uint64
	if !r.IsZero() {
		seq = r.seq
	}

	return seq
}

/*
Sequence returns the current integer for the Bucket without incrementing it.
*/
func (r *pBucket) Sequence() uint64 {
	var seq uint64
	if !r.Tx().IsZero() {
		if r.bk != nil {
			seq = r.bk.Sequence()
		}
	}

	return seq
}

/*
NextSequence returns an autoincrementing integer for the Bucket.
*/
func (r *pBucket) NextSequence() (uint64, error) {
	var err error = ErrNilTx
	var seq uint64
	if !r.Tx().IsZero() {
		if r.bk != nil {
			seq, err = r.bk.NextSequence()
		}
	}
	emitErr(err)

	return seq, err
}

/*
SubSequence is a niladic and void method which decrements the
underlying sequence.
*/
func (r *pBucket) SubSequence() {
	if !r.Tx().IsZero() {
		if r.bk != nil {
			r.bk.SetSequence(r.bk.Sequence() - 1)
		}
	}
}

/*
NextSequence returns an autoincrementing integer for the Bucket.
*/
func (r *eBucket) NextSequence() (uint64, error) {
	r.seq++
	return r.seq, nil
}

/*
SubSequence is a niladic and void method which decrements the
underlying sequence.
*/
func (r *eBucket) SubSequence() {
	if r.seq > 0 {
		r.seq--
	}
}

/*
SetSequence updates the sequence number for the Bucket.
*/
func (r *pBucket) SetSequence(v uint64) error {
	var err error = ErrNilTx
	if !r.Tx().IsZero() {
		if r.bk != nil {
			err = r.bk.SetSequence(v)
		}
	}

	return err
}

/*
SetSequence updates the sequence number for the Bucket.
*/
func (r *eBucket) SetSequence(v uint64) error {
	var err error = ErrNilTx
	if !r.Tx().IsZero() {
		r.seq = v
		err = nil
	}

	return err
}
