package dib

import (
	"github.com/go-directory/dib/internal/bolt"
)

/*
eCursor implements a Cursor for traversing keys and values in an *[eBucket]
instance.
*/
type eCursor struct {
	store   *eDB
	bk      *eBucket
	keys    []string
	current int
}

/*
Type returns 1, or 0 if uninitialized.
*/
func (r *eCursor) Type() int {
	if r.IsZero() {
		return 0
	}
	return 1
}

/*
Type returns 2, or 0 if uninitialized.
*/
func (r *pCursor) Type() int {
	var typ int
	if !r.IsZero() {
		typ = 2
	}
	return typ
}

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *eCursor) IsZero() bool {
	return len(r.keys) == 0
}

/*
IsZero returns a Boolean value indicative of a nil receiver state.
*/
func (r *pCursor) IsZero() bool {
	return r == nil
}

/*
First returns the first key and value byte slices.
*/
func (r *eCursor) First() ([]byte, []byte) {
	if r.IsZero() {
		return nil, nil
	}

	r.current = 0
	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  []byte
	)

	switch key[0] {
	case 0x0:
		val = r.bk.kv[key].([]byte)
	case 0x2:
		if fn, ok := r.bk.sp[key]; ok {
			val = fn()
		}
	}

	return bkey, val
}

/*
Last returns the last (final) key and value byte slices.
*/
func (r *eCursor) Last() ([]byte, []byte) {
	r.current = len(r.keys) - 1
	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  []byte
	)

	switch key[0] {
	case 0x0:
		val = r.bk.kv[key].([]byte)
	case 0x2:
		if fn, ok := r.bk.sp[key]; ok {
			val = fn()
		}
	}

	return bkey, val
}

func (r *eCursor) Delete() error {
	var err error
	if !r.IsZero() {
		k := r.keys[r.current]
		if r.bk.sp != nil {
			delete(r.bk.sp, k)
		}
		delete(r.bk.kv, k)
	}
	return err
}

/*
Seek returns the specified key and value byte slices.
*/
func (r *eCursor) Seek(key []byte) ([]byte, []byte) {
	k := keyString(key)
	for i, _key := range r.keys {
		if _key >= k {
			r.current = i
			var (
				val []byte
			)
			switch key[0] {
			case 0x0:
				val = r.bk.kv[k].([]byte)
			case 0x2:
				if fn, ok := r.bk.sp[k]; ok {
					val = fn()
				}
			}

			return key, val
		}
	}
	return nil, nil
}

/*
Next returns the next (subsequent) key and value byte slices.
*/
func (r *eCursor) Next() ([]byte, []byte) {
	if r.IsZero() {
		return nil, nil
	}

	r.current++
	if r.current >= len(r.keys) {
		return nil, nil
	}
	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  []byte
	)

	switch key[0] {
	case 0x0:
		val = r.bk.kv[key].([]byte)
	case 0x2:
		if fn, ok := r.bk.sp[key]; ok {
			val = fn()
		}
	}

	return bkey, val
}

/*
Previous returns the previous (antecedent) key and value byte slices.
*/
func (r *eCursor) Prev() ([]byte, []byte) {
	r.current--
	if r.current < 0 {
		return nil, nil
	}

	var (
		key  = r.keys[r.current]
		bkey = []byte(key)
		val  []byte
	)

	switch key[0] {
	case 0x0:
		val = r.bk.kv[key].([]byte)
	case 0x2:
		if fn, ok := r.bk.sp[key]; ok {
			val = fn()
		}
	}

	return bkey, val
}

/*
Bucket returns the underlying instance of [Bucket] within the receiver
instance.
*/
func (r *eCursor) Bucket() Bucket {
	if !r.IsZero() {
		return r.bk
	}

	return &eBucket{}
}

/*
pCursor implements a Cursor for traversing keys and values in a *[pBucket]
instance.
*/
type pCursor struct {
	c *bolt.Cursor
}

/*
First returns the first key and value byte slices.
*/
func (r *pCursor) First() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			k, v = r.c.First()
			switch k[0] {
			case 0x2:
				if fn, ok := r.Bucket().(*pBucket).sp[keyString(k)]; ok {
					v = fn()
				}
			}
		}
	}
	return k, v
}

/*
First returns the last (final) key and value byte slices.
*/
func (r *pCursor) Last() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			k, v = r.c.Last()
			switch k[0] {
			case 0x2:
				if fn, ok := r.Bucket().(*pBucket).sp[keyString(k)]; ok {
					v = fn()
				}
			}
		}
	}
	return k, v
}

func (r *pCursor) Delete() error {
	var err error
	if !r.IsZero() {
		err = r.c.Delete()
		emitErr(err)
	}
	return err
}

/*
Seek returns the specified key and value byte slices.
*/
func (r *pCursor) Seek(key []byte) ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			switch key[0] {
			case 0x0:
				k, v = r.c.Seek(key)
			case 0x2:
				if fn, ok := r.Bucket().(*pBucket).sp[keyString(key)]; ok {
					k, v = key, fn()
				}
			}
		}
	}
	return k, v
}

/*
Next returns the next (subsequent) key and value byte slices.
*/
func (r *pCursor) Next() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			k, v = r.c.Next()
			switch k[0] {
			case 0x2:
				if fn, ok := r.Bucket().(*pBucket).sp[keyString(k)]; ok {
					v = fn()
				}
			}
		}
	}
	return k, v
}

/*
Previous returns the previous (antecedent) key and value byte slices.
*/
func (r *pCursor) Prev() ([]byte, []byte) {
	var k, v []byte
	if !r.IsZero() {
		if r.c != nil {
			k, v = r.c.Prev()
			switch k[0] {
			case 0x2:
				if fn, ok := r.Bucket().(*pBucket).sp[keyString(k)]; ok {
					v = fn()
				}
			}
		}
	}
	return k, v
}

/*
Bucket returns the underlying instance of [Bucket] within the receiver
instance.
*/
func (r *pCursor) Bucket() Bucket {
	if !r.IsZero() {
		if r.c != nil {
			return &pBucket{bk: r.c.Bucket()}
		}
	}

	return &pBucket{}
}
